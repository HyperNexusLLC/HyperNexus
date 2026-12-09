// HyperNexus Web Connector — ChatGPT platform adapter (content script).
// Same adapter interface as adapters/muse.js (see design doc).
// Mechanics verified against the live ChatGPT UI during the CDP
// coordination lanes: the composer is a ProseMirror contenteditable,
// submission is the aria-label "Send" button, and the message is only
// considered sent when it leaves the composer into the scrollback.

(() => {
  const PLATFORM = "chatgpt";

  function threadIdFromUrl() {
    const match = location.pathname.match(/\/c\/([a-zA-Z0-9-]+)/);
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
    return document.querySelector("#prompt-textarea") ||
      document.querySelector('div[contenteditable="true"]');
  }

  function sendButton() {
    return [...document.querySelectorAll("button")].find(
      (b) => (b.getAttribute("aria-label") || "") === "Send" && !b.disabled
    );
  }

  function readHistory() {
    const seen = new Set();
    const messages = [];
    const nodes = document.querySelectorAll("[data-message-author-role], main p, main li");
    for (const node of nodes) {
      const text = (node.innerText || "").trim();
      if (text.length < 2 || seen.has(text)) continue;
      seen.add(text);
      const role = node.getAttribute?.("data-message-author-role") || "unknown";
      messages.push({ role, text, ts: Date.now() });
      if (messages.length >= 200) break;
    }
    return messages;
  }

  async function executeRequest(request) {
    const box = composer();
    if (!box) return { ok: false, error: "no composer found (chat still loading?)" };
    const rect = box.getBoundingClientRect();
    if (rect.width === 0 || rect.height === 0) {
      return { ok: false, error: "composer hidden (floating chat minimized?)" };
    }
    box.focus();
    // ProseMirror: real input events are required; simulated typing via
    // execCommand insertText is the reliable in-page path.
    const text = `[via HyperNexus bus from ${request.from}] ${request.text}`;
    document.execCommand("selectAll", false, undefined);
    document.execCommand("insertText", false, text);
    await new Promise((r) => setTimeout(r, 700));
    const button = sendButton();
    if (!button) return { ok: false, error: "Send button not found after typing" };
    button.click();
    await new Promise((r) => setTimeout(r, 900));
    const remaining = (composer()?.innerText || "").trim();
    if (remaining.includes("via HyperNexus bus")) {
      return { ok: false, error: "message still in composer after Send (likely still generating)" };
    }
    return { ok: true, text: `Submitted to ChatGPT conversation ${threadIdFromUrl()}` };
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
  let lastThread = threadIdFromUrl();
  setInterval(() => {
    const current = threadIdFromUrl();
    if (current !== lastThread) {
      lastThread = current;
      announce();
    }
  }, 5000);
})();
