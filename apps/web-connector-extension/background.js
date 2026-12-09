// HyperNexus Web Connector — background service worker.
//
// Owns the kernel connection: registers this browser's web sessions on
// the HyperNexus session bus, polls for requests addressed to them,
// dispatches execution to the platform adapter in the tab, reports
// results back as bus replies, and pushes deduplicated history
// snapshots so CLI/TUI/GUI sessions can read web-chat history through
// the kernel (docs/SESSION_CONNECTOR_DESIGN.md).

const DEFAULTS = {
  kernelUrl: "http://127.0.0.1:7778",
  connectorId: "",
  token: "",
  enabled: true,
};

async function config() {
  const stored = await chrome.storage.local.get(DEFAULTS);
  return { ...DEFAULTS, ...stored };
}

function deriveConnectorId(platform, threadId) {
  const suffix = (threadId || "main").replace(/[^a-zA-Z0-9-]/g, "").slice(0, 24);
  return `web-${platform}-${suffix}`;
}

// Tabs report their platform + thread on load and on navigation. The
// worker keeps a routing table tabId -> {connectorId, platform, threadId}.
const tabSessions = new Map();

async function kernel(path, { method = "GET", body } = {}) {
  const cfg = await config();
  const headers = { "Content-Type": "application/json" };
  if (cfg.token) headers["Authorization"] = `Bearer ${cfg.token}`;
  const res = await fetch(`${cfg.kernelUrl}${path}`, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
    signal: AbortSignal.timeout(20000),
  });
  const payload = await res.json().catch(() => null);
  if (!res.ok) throw new Error(payload?.error || `kernel ${res.status}`);
  return payload;
}

async function registerSession(tabId) {
  const session = tabSessions.get(tabId);
  if (!session) return;
  const cfg = await config();
  if (!cfg.enabled) return;
  session.connectorId = cfg.connectorId || deriveConnectorId(session.platform, session.threadId);
  try {
    await kernel("/api/connector/register", {
      method: "POST",
      body: {
        connectorId: session.connectorId,
        platform: session.platform,
        label: session.title || session.platform,
        thread: session.threadId || session.connectorId,
      },
    });
    session.registeredAt = Date.now();
    ensureStream(tabId);
    await pushHistory(tabId).catch(() => {});
  } catch (err) {
    console.warn("[hn-connector] register failed", err);
  }
}

async function pushHistory(tabId) {
  const session = tabSessions.get(tabId);
  if (!session?.connectorId) return;
  const messages = await chrome.tabs.sendMessage(tabId, { type: "hn-read-history" }).catch(() => null);
  if (!Array.isArray(messages) || messages.length === 0) return;
  await kernel("/api/connector/history", {
    method: "POST",
    body: { connectorId: session.connectorId, messages },
  });
}

// Streaming: one SSE connection per registered session pushes requests
// as they arrive (kernel checks every 2s server-side). The 30s alarm
// poll below remains as a fallback for when the stream drops or the
// service worker was restarted; kernel acks make double-delivery a
// no-op. Streams are best-effort — MV3 workers can be suspended.
const streamControllers = new Map();

async function streamSession(tabId) {
  const session = tabSessions.get(tabId);
  if (!session?.connectorId || streamControllers.has(tabId)) return;
  const cfg = await config();
  if (!cfg.enabled) return;
  const controller = new AbortController();
  streamControllers.set(tabId, controller);
  try {
    const headers = {};
    if (cfg.token) headers["Authorization"] = `Bearer ${cfg.token}`;
    const res = await fetch(
      `${cfg.kernelUrl}/api/connector/stream?connectorId=${encodeURIComponent(session.connectorId)}`,
      { headers, signal: controller.signal }
    );
    if (!res.ok || !res.body) throw new Error(`stream ${res.status}`);
    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let buffer = "";
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true });
      let boundary;
      while ((boundary = buffer.indexOf("\n\n")) >= 0) {
        const block = buffer.slice(0, boundary);
        buffer = buffer.slice(boundary + 2);
        if (!block.includes("event: request")) continue;
        const dataLine = block.split("\n").find((l) => l.startsWith("data: "));
        if (!dataLine) continue;
        try {
          const msg = JSON.parse(dataLine.slice(6));
          await executeRequest(tabId, session, msg);
        } catch (err) {
          console.warn("[hn-connector] stream request failed", err);
        }
      }
    }
  } catch (err) {
    if (err?.name !== "AbortError") console.warn("[hn-connector] stream dropped, poll fallback active", err);
  } finally {
    streamControllers.delete(tabId);
  }
}

function ensureStream(tabId) {
  void streamSession(tabId);
}

async function pollOnce() {
  const cfg = await config();
  if (!cfg.enabled) return;
  for (const [tabId, session] of tabSessions.entries()) {
    if (!session.connectorId) continue;
    try {
      // Heartbeat doubles as liveness for the connector session list.
      await kernel("/api/connector/heartbeat", {
        method: "POST",
        body: { connectorId: session.connectorId, platform: session.platform, thread: session.threadId || session.connectorId },
      });
      const data = await kernel(`/api/connector/poll?connectorId=${encodeURIComponent(session.connectorId)}`);
      for (const request of data?.requests ?? []) {
        await executeRequest(tabId, session, request);
      }
    } catch (err) {
      console.warn("[hn-connector] poll failed", err);
    }
  }
}

async function executeRequest(tabId, session, request) {
  const report = async (status, text) => {
    await kernel("/api/connector/report", {
      method: "POST",
      body: { connectorId: session.connectorId, requestId: request.msg, status, text },
    }).catch((err) => console.warn("[hn-connector] report failed", err));
  };
  try {
    const result = await chrome.tabs.sendMessage(tabId, {
      type: "hn-execute-request",
      request: { id: request.msg, from: request.from, text: request.text },
    });
    if (result?.ok) {
      await report("DONE", result.text || "Request submitted to the web session; watch its bus thread for the reply.");
      // Give the web agent time to answer, then snapshot the history so
      // the requester can read the response even without watching live.
      setTimeout(() => { pushHistory(tabId).catch(() => {}); }, 30000);
    } else {
      await report("BLOCKED", `Web adapter could not submit the request: ${result?.error || "unknown adapter error"}`);
    }
  } catch (err) {
    await report("BLOCKED", `Web adapter unreachable: ${err?.message || err}`);
  }
}

chrome.runtime.onMessage.addListener((message, sender, sendResponse) => {
  if (message?.type === "hn-session-detected" && sender.tab?.id != null) {
    const isNew = !tabSessions.has(sender.tab.id);
    tabSessions.set(sender.tab.id, {
      platform: message.platform,
      threadId: message.threadId,
      title: sender.tab.title || "",
    });
    if (isNew) void registerSession(sender.tab.id);
    sendResponse({ ok: true });
    return false;
  }
  if (message?.type === "hn-get-status") {
    void (async () => {
      const cfg = await config();
      sendResponse({
        enabled: cfg.enabled,
        kernelUrl: cfg.kernelUrl,
        connectorId: cfg.connectorId,
        sessions: [...tabSessions.values()].map((s) => ({ platform: s.platform, connectorId: s.connectorId, threadId: s.threadId })),
      });
    })();
    return true;
  }
  if (message?.type === "hn-register-now") {
    void (async () => {
      for (const tabId of tabSessions.keys()) await registerSession(tabId);
      sendResponse({ ok: true });
    })();
    return true;
  }
  return false;
});

chrome.tabs.onRemoved.addListener((tabId) => {
  streamControllers.get(tabId)?.abort();
  streamControllers.delete(tabId);
  tabSessions.delete(tabId);
});

// Poll every 30s (alarms floor) while any web session tab is open.
chrome.alarms.create("hn-poll", { periodInMinutes: 0.5 });
chrome.alarms.onAlarm.addListener((alarm) => {
  if (alarm.name === "hn-poll") void pollOnce();
});
chrome.runtime.onStartup.addListener(() => void pollOnce());
chrome.runtime.onInstalled.addListener(() => void pollOnce());
