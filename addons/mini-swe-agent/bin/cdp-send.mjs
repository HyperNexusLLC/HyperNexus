// Type a message into muse.ai's chat input + submit it. node bin/cdp-send.mjs "<msg>|@file"
import { execSync } from "child_process";
import { readFileSync } from "node:fs";
const rawArg = process.argv.slice(2).join(" ");
const msg = rawArg.startsWith("@") ? readFileSync(rawArg.slice(1), "utf8").trim() : rawArg;
const MUSE_THREAD_URL = process.env.MUSE_THREAD_URL || "https://muse.ai/thread/8f3e8782-3a1b-4afe-8520-2c81819e195b";
let tabs = JSON.parse(execSync("curl.exe -s -m 10 http://127.0.0.1:9222/json").toString());
let tab = tabs.find((t) => t.type === "page" && t.url.includes(MUSE_THREAD_URL));
if (!tab) {
  execSync(`curl.exe -s -m 15 -X PUT "http://127.0.0.1:9222/json/new?${MUSE_THREAD_URL}"`);
  await new Promise((r) => setTimeout(r, 4000));
  tabs = JSON.parse(execSync("curl.exe -s -m 10 http://127.0.0.1:9222/json").toString());
  tab = tabs.find((t) => t.type === "page" && t.url.includes(MUSE_THREAD_URL));
}
if (!tab) { console.error(`muse thread tab not found: ${MUSE_THREAD_URL}`); process.exit(1); }
const ws = new WebSocket(tab.webSocketDebuggerUrl);
// Synchronous expression (NO setTimeout / awaitPromise): background tabs throttle
// setTimeout, which would hang the evaluate. Set value -> input -> Enter.
const js = `
(function () {
  const ta = document.querySelector('textarea');
  if (!ta) return 'NO_TEXTAREA';
  const setter = Object.getOwnPropertyDescriptor(window.HTMLTextAreaElement.prototype, 'value').set;
  setter.call(ta, ${JSON.stringify(msg)});
  ta.dispatchEvent(new Event('input', { bubbles: true }));
  ta.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', code: 'Enter', keyCode: 13, bubbles: true }));
  ta.dispatchEvent(new KeyboardEvent('keypress', { key: 'Enter', code: 'Enter', keyCode: 13, bubbles: true }));
  ta.dispatchEvent(new KeyboardEvent('keyup', { key: 'Enter', code: 'Enter', keyCode: 13, bubbles: true }));
  return 'SUBMITTED';
})()
`;
ws.onopen = () => ws.send(JSON.stringify({ id: 1, method: "Runtime.evaluate", params: { expression: js, returnByValue: true } }));
ws.onmessage = (ev) => {
  const d = JSON.parse(ev.data);
  if (d.id === 1) { console.log("send result:", d.result?.result?.value ?? d.result?.exceptionDetails?.text); ws.close(); process.exit(0); }
};
setTimeout(() => { console.error("timeout"); process.exit(1); }, 60000);
