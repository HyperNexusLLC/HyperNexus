#!/usr/bin/env node
/**
 * cdp-muse-dispatch.cjs — dispatch a QA-audit task to the Muse.ai "HyperNexus"
 * side chat through the EXISTING Edge CDP session (port 9222). agent-browser
 * cannot be used here: it launches its own browser and cannot reach the user's
 * logged-in Muse session.
 *
 * Discipline: click ONLY the sidebar entry whose text is exactly "HyperNexus"
 * (unrelated personal threads must never be touched), then post the prompt and
 * verify it landed. Read-mostly automation; the only side effect is the one
 * message the standing directive authorizes.
 */
const CDP = `http://127.0.0.1:${process.env.CDP_PORT || 9222}`;

const PROMPT = `[QA-AUDIT-TEST task from Robert's HyperNexus agent] Independent end-to-end QA sweep of the HyperNexus PRODUCTION surface with YOUR internal browser:
1) Open https://hypernexus.site and crawl EVERY page reachable from nav, footer, and sub-menus (pricing, checkout, docs, blog, compare, login/signup, etc.). Do not stop at the landing page.
2) Report each route/view visited and its render status.
3) Capture VERBATIM console errors, warnings, and uncaught JS exceptions.
4) Report failed network/API requests (4xx/5xx, CORS, timeouts, auth/cookie blocks) as seen from an external cloud browser.
5) Exercise interactive tools/forms (trial signup flow up to but NOT including payment submission; search; toggles) and probe https://cloud.hypernexus.site/ (note: /dashboard now returns 401 — report the auth-wall behavior you observe).
6) Return a structured report: (a) routes + status, (b) verbatim console errors, (c) network failures, (d) functional/UX bugs or unresponsive controls.
Label every test input [QA-AUDIT-TEST]. Do NOT submit payments or trigger destructive actions.`;

function rpc(ws, method, params) {
  return new Promise((resolve) => {
    const id = Math.floor(Math.random() * 1e9);
    const onMsg = (m) => {
      const d = JSON.parse(m.data);
      if (d.id === id) { ws.removeEventListener("message", onMsg); resolve(d); }
    };
    ws.addEventListener("message", onMsg);
    ws.send(JSON.stringify({ id, method, params }));
    setTimeout(() => resolve({ error: { message: "timeout" } }), 10000);
  });
}
const evalJS = (ws, expression) => rpc(ws, "Runtime.evaluate", { expression, returnByValue: true, awaitPromise: true });
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

(async () => {
  const list = await (await fetch(`${CDP}/json/list`)).json();
  const tab = list.find((t) => t.type === "page" && (t.url || "").includes("muse.ai"));
  if (!tab) { console.log("DISPATCH-FAIL: no muse.ai tab"); process.exit(1); }
  const ws = new WebSocket(tab.webSocketDebuggerUrl);
  await new Promise((r) => (ws.onopen = r));
  console.log("attached:", tab.title, "|", tab.url.slice(0, 60));

  // 1) Click the "HyperNexus" sidebar entry (exact text match, leaf element).
  const clicked = await evalJS(ws, `(() => {
    const cands = [...document.querySelectorAll('a,button,div,li,span')]
      .filter(e => e.childElementCount <= 1 && e.textContent.trim() === 'HyperNexus');
    if (!cands.length) return 'NO-SIDEBAR-ENTRY';
    const el = cands[cands.length - 1]; // deepest (the text span)
    el.click();
    return 'CLICKED ' + el.tagName;
  })()`);
  console.log("sidebar:", JSON.stringify(clicked.result?.result?.value ?? clicked.error));
  await sleep(2500);

  // 2) Fill the composer with the native setter + input event (React-safe).
  const filled = await evalJS(ws, `(() => {
    const ta = document.querySelector('textarea[placeholder="Message"], textarea');
    if (!ta) return 'NO-COMPOSER';
    const setter = Object.getOwnPropertyDescriptor(window.HTMLTextAreaElement.prototype, 'value').set;
    setter.call(ta, ${JSON.stringify(PROMPT)});
    ta.dispatchEvent(new Event('input', { bubbles: true }));
    ta.dispatchEvent(new Event('change', { bubbles: true }));
    return 'FILLED ' + ta.value.length + ' chars';
  })()`);
  console.log("composer:", JSON.stringify(filled.result?.result?.value ?? filled.error));
  await sleep(1200);

  // 3) Send: prefer a real Send button (often appears only once text exists), else Enter.
  const sent = await evalJS(ws, `(() => {
    const btn = [...document.querySelectorAll('button')]
      .find(b => /send/i.test((b.getAttribute('aria-label') || '') + ' ' + b.textContent.trim()));
    if (btn && !btn.disabled) { btn.click(); return 'SENT via button: ' + (btn.getAttribute('aria-label') || btn.textContent.trim()); }
    const ta = document.querySelector('textarea[placeholder="Message"], textarea');
    if (!ta) return 'NO-COMPOSER-2';
    ta.focus();
    ta.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', code: 'Enter', bubbles: true }));
    ta.dispatchEvent(new KeyboardEvent('keypress', { key: 'Enter', code: 'Enter', bubbles: true }));
    ta.dispatchEvent(new KeyboardEvent('keyup', { key: 'Enter', code: 'Enter', bubbles: true }));
    return 'SENT via Enter';
  })()`);
  console.log("send:", JSON.stringify(sent.result?.result?.value ?? sent.error));
  await sleep(2500);

  // 4) Verify the message actually posted (chat tail contains the marker).
  const verified = await evalJS(ws, `(() => {
    const t = (document.body.innerText || '');
    return t.includes('[QA-AUDIT-TEST task') ? 'POSTED-VERIFIED' : 'NOT-FOUND-IN-CHAT';
  })()`);
  console.log("verify:", JSON.stringify(verified.result?.result?.value ?? verified.error));
  ws.close();
})();
