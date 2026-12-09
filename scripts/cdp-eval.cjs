#!/usr/bin/env node
// cdp-eval.cjs — evaluate a JS expression in an existing Edge CDP tab (read-only by convention).
// Usage: node scripts/cdp-eval.cjs <url-substring> <expression>
const [, , urlPart, expr] = process.argv;
(async () => {
  const list = await (await fetch(`http://127.0.0.1:${process.env.CDP_PORT || 9222}/json/list`)).json();
  const t = list.find((x) => x.type === "page" && (x.url || "").includes(urlPart));
  if (!t) return console.log("NO-TARGET for", urlPart);
  const ws = new WebSocket(t.webSocketDebuggerUrl);
  await new Promise((r) => (ws.onopen = r));
  ws.send(JSON.stringify({ id: 1, method: "Runtime.evaluate", params: { expression: expr, returnByValue: true } }));
  ws.onmessage = (m) => {
    const d = JSON.parse(m.data);
    if (d.id === 1) { console.log(JSON.stringify(d.result?.result?.value ?? d.result ?? d.error).slice(0, 700)); ws.close(); }
  };
  setTimeout(() => process.exit(0), 8000);
})();
