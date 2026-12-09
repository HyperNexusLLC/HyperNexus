// HyperNexus Web Connector — Grok platform adapter (content script).
// Same adapter interface as adapters/muse.js (see design doc).
// Grok's DOM changes frequently; selectors are deliberately defensive
// and every failure reports BLOCKED with the reason instead of guessing.

(() => {
  const PLATFORM = "grok";

  function threadIdFromUrl() {
    const match = location.pathname.match(/\/(?:c|chat)\/([a-zA-Z0-9-]+)/);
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
    return document.querySelector("textarea") ||
      document.querySelector('div[contenteditable="true"]');
  }

  function sendButton() {
    return [...document.querySelectorAll("button")].find(
      (b) => /send|submit/i.test(b.getAttribute("aria-label") || b.innerText || "") && !b.disabled
    );
  }

  function readHistory() {
    const seen = new Set();
    const messages = [];
    const nodes = document.querySelectorAll("main p, main li");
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
    if (!box) return { ok: false, error: "no composer found (chat still loading?)" };
    box.focus();
    const text = `[via HyperNexus bus from ${request.from}] ${request.text}`;
    if (box.tagName === "TEXTAREA") {
      const setter = Object.getOwnPropertyDescriptor(window.HTMLTextAreaElement.prototype, "value")?.set;
      if (setter) setter.call(box, text);
      else box.value = text;
      box.dispatchEvent(new Event("input", { bubbles: true }));
    } else {
      document.execCommand("selectAll", false, undefined);
      document.execCommand("insertText", false, text);
    }
    await new Promise((r) => setTimeout(r, 700));
    const button = sendButton();
    if (!button) return { ok: false, error: "Send button not found after typing" };
    button.click();
    await new Promise((r) => setTimeout(r, 900));
    const remaining = ((box.value ?? box.innerText) || "").trim();
    if (remaining.includes("via HyperNexus bus")) {
      return { ok: false, error: "message still in composer after Send" };
    }
    return { ok: true, text: `Submitted to Grok conversation ${threadIdFromUrl()}` };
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
