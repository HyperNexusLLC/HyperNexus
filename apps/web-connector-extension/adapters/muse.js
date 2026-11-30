// HyperNexus Web Connector — muse.ai platform adapter (content script).
//
// Implements the adapter interface the background worker expects:
//   hn-read-history  -> [{role, text, ts}] visible thread messages
//   hn-execute-request {request:{id, from, text}} -> {ok, text?|error}
//
// The send mechanics (focus composer, use the native value setter so
// React sees the change, dispatch input, click the real Send button)
// are the exact ones proven by the CDP coordination lanes; here they
// run in-page, so no debug port or browser control is involved.

(() => {
  const PLATFORM = "muse.ai";

  function threadIdFromUrl() {
    const match = location.pathname.match(/thread\/([a-zA-Z0-9-]+)/);
    return match ? match[1] : "main";
  }

  function announce() {
    chrome.runtime.sendMessage({
      type: "hn-session-detected",
      platform: PLATFORM,
      threadId: threadIdFromUrl(),
    }).catch(() => {});
  }

  function composer() {
    return document.querySelector("textarea");
  }

  function sendButton() {
    return [...document.querySelectorAll("button")].find(
      (b) => (b.getAttribute("aria-label") || b.innerText || "").trim() === "Send"
    );
  }

  function readHistory() {
    // Visible assistant/user turns: collect block-level text under the
    // main thread region, deduplicated, capped. The kernel dedupes by
    // content hash across snapshots, so overlap is harmless.
    const seen = new Set();
    const messages = [];
    const nodes = document.querySelectorAll("main p, main li, [data-testid] p");
    for (const node of nodes) {
      const text = (node.innerText || "").trim();
      if (text.length < 2 || seen.has(text)) continue;
      seen.add(text);
      messages.push({ role: "unknown", text, ts: Date.now() });
      if (messages.length >= 200) break;
    }
    return messages;
  }

  async function executeRequest(request) {
    const box = composer();
    if (!box) return { ok: false, error: "no composer found (thread still loading?)" };
    const rect = box.getBoundingClientRect();
    if (rect.width === 0 || rect.height === 0) {
      return { ok: false, error: "composer hidden (thread backend still loading)" };
    }
    const text = `[via HyperNexus bus from ${request.from}] ${request.text}`;
    box.focus();
    const setter = Object.getOwnPropertyDescriptor(window.HTMLTextAreaElement.prototype, "value")?.set;
    if (setter) setter.call(box, text);
    else box.value = text;
    box.dispatchEvent(new Event("input", { bubbles: true }));
    // Let React state settle, then click the real Send button.
    await new Promise((r) => setTimeout(r, 600));
    const button = sendButton();
    if (!button) return { ok: false, error: "Send button not found after typing" };
    button.click();
    await new Promise((r) => setTimeout(r, 800));
    if ((box.value || "").length > 0) {
      return { ok: false, error: "composer did not clear after Send (message may not have submitted)" };
    }
    return { ok: true, text: `Submitted to muse.ai thread ${threadIdFromUrl()}` };
  }

  chrome.runtime.onMessage.addListener((message, _sender, sendResponse) => {
    if (message?.type === "hn-read-history") {
      sendResponse(readHistory());
      return false;
    }
    if (message?.type === "hn-execute-request") {
      void executeRequest(message.request).then(sendResponse);
      return true;
    }
    return false;
  });

  announce();
  // SPA navigation changes the thread without a page load.
  let lastThread = threadIdFromUrl();
  setInterval(() => {
    const current = threadIdFromUrl();
    if (current !== lastThread) {
      lastThread = current;
      announce();
    }
  }, 5000);
  // New messages arriving in the thread: refresh the kernel snapshot.
  let snapshotTimer;
  const observer = new MutationObserver(() => {
    clearTimeout(snapshotTimer);
    snapshotTimer = setTimeout(() => {
      chrome.runtime.sendMessage({ type: "hn-session-detected", platform: PLATFORM, threadId: threadIdFromUrl() }).catch(() => {});
    }, 15000);
  });
  observer.observe(document.body, { childList: true, subtree: true });
})();
