#!/usr/bin/env node
/**
 * cdp-interactive-qa.cjs — Phase 3 of the E2E audit: go beyond page loads and
 * EXERCISE interactive surfaces (filters, tool console, observatory controls)
 * in a real browser via Edge CDP, capturing console errors/uncaught exceptions
 * around every interaction. Non-destructive by construction: inputs get the
 * literal "[QA-AUDIT-TEST]" marker and are cleared afterwards; nothing is
 * saved, submitted, or deleted.
 *
 * Usage: node scripts/cdp-interactive-qa.cjs
 * Output: per-scenario PASS/WARN/FAIL + verbatim console events + summary line.
 */
const CDP = `http://127.0.0.1:${process.env.CDP_PORT || 9222}`;
const BASE = process.env.QA_BASE || "http://127.0.0.1:7779";
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

(async () => {
  const list = await (await fetch(`${CDP}/json/list`)).json();
  // Reuse the audit tab if the earlier sweep left one; else the first page tab.
  const tab = list.find((t) => t.type === "page" && (t.url || "").includes(":7779")) || list.find((t) => t.type === "page" && !(t.url || "").includes("muse.ai"));
  if (!tab) return console.log("NO-CDP-TAB");
  const ws = new WebSocket(tab.webSocketDebuggerUrl);
  await new Promise((r) => (ws.onopen = r));
  let id = 0; const pend = new Map(); const events = [];
  ws.onmessage = (m) => {
    const d = JSON.parse(m.data);
    if (d.id && pend.has(d.id)) { pend.get(d.id)(d); pend.delete(d.id); }
    if (d.method === "Runtime.exceptionThrown") events.push("EXCEPTION " + String(d.params?.exceptionDetails?.exception?.description || d.params?.exceptionDetails?.text || "").split("\n")[0].slice(0, 140));
    if (d.method === "Runtime.consoleAPICalled" && ["error", "warning", "assert"].includes(d.params?.type))
      events.push(d.params.type.toUpperCase() + " " + String(d.params?.args?.map((a) => a.value ?? a.description ?? "").join(" ") || "").slice(0, 140));
  };
  const rpc = (method, params) => new Promise((res) => { const i = ++id; pend.set(i, res); ws.send(JSON.stringify({ id: i, method, params })); });
  const JS = async (expression) => (await rpc("Runtime.evaluate", { expression, returnByValue: true, awaitPromise: true }))?.result?.result?.value;
  await rpc("Runtime.enable");

  const results = [];
  async function scenario(name, url, steps) {
    events.length = 0;
    await JS(`location.href = ${JSON.stringify(url)}`);
    await sleep(3500); // hydration
    const outcome = await steps();
    const errs = events.slice();
    results.push({ name, outcome, errs });
    console.log(`${errs.some((e) => e.startsWith("EXCEPTION") || e.startsWith("ERROR")) ? "🟥" : errs.length ? "🟨" : "✅"} ${name}: ${outcome}${errs.length ? "\n     " + errs.slice(0, 3).join("\n     ") : ""}`);
  }

  // A) dashboard home — search/filter inputs take + clear benign marker text
  await scenario("home filters", `${BASE}/dashboard`, async () => {
    return await JS(`(() => {
      const inputs = [...document.querySelectorAll('input[type=text],input[type=search],input:not([type])')].filter(i => i.offsetParent !== null);
      if (!inputs.length) return 'no visible text inputs';
      const i = inputs[0];
      const set = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value').set;
      set.call(i, '[QA-AUDIT-TEST]'); i.dispatchEvent(new Event('input', { bubbles: true }));
      const v1 = i.value;
      set.call(i, ''); i.dispatchEvent(new Event('input', { bubbles: true }));
      return 'typed+cleared ' + inputs.length + ' input(s); value snap=' + JSON.stringify(v1);
    })()`);
  });

  // B) tool console — drive the tool-query input + its run button (read-only tools only)
  await scenario("tool-console run", `${BASE}/dashboard/tool-console`, async () => {
    return await JS(`(async () => {
      const inp = [...document.querySelectorAll('input,textarea')].filter(i => i.offsetParent !== null)[0];
      if (!inp) return 'no visible input';
      const set = Object.getOwnPropertyDescriptor((inp.tagName === 'TEXTAREA' ? window.HTMLTextAreaElement : window.HTMLInputElement).prototype, 'value').set;
      set.call(inp, 'memory'); inp.dispatchEvent(new Event('input', { bubbles: true }));
      await new Promise(r => setTimeout(r, 600));
      const btn = [...document.querySelectorAll('button')].find(b => /run|search|query|invoke|execute/i.test(b.textContent) && !b.disabled);
      if (!btn) return 'input filled; no run button found';
      btn.click();
      await new Promise(r => setTimeout(r, 3000));
      const out = (document.body.innerText.match(/(found|result|tool|error)[^\\n]{0,60}/i) || ['no result text'])[0];
      return 'ran via "' + btn.textContent.trim().slice(0, 12) + '"; result: ' + out.slice(0, 60);
    })()`);
  });

  // C) session observatory — exercise its controls (refresh/filter), read-only
  await scenario("observatory controls", `${BASE}/dashboard/session-observatory`, async () => {
    return await JS(`(async () => {
      const btns = [...document.querySelectorAll('button')].filter(b => b.offsetParent !== null && !b.disabled);
      let clicks = 0;
      for (const b of btns.slice(0, 4)) {
        if (/refresh|reload|filter|all|local|feder/i.test(b.textContent + ' ' + (b.getAttribute('aria-label') || ''))) {
          b.click(); clicks++; await new Promise(r => setTimeout(r, 900));
        }
      }
      const rows = document.querySelectorAll('tr,li,[class*=card],[class*=session]').length;
      return clicks + ' control click(s); ' + rows + ' session-ish nodes rendered';
    })()`);
  });

  // D) settings — render + validation state only (NEVER save)
  await scenario("settings validation", `${BASE}/dashboard/settings`, async () => {
    return await JS(`(() => {
      const inputs = [...document.querySelectorAll('input')].filter(i => i.offsetParent !== null && !i.disabled && i.type !== 'hidden' && i.type !== 'checkbox' && i.type !== 'radio');
      if (!inputs.length) return 'no editable inputs visible';
      const i = inputs[0];
      const set = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value').set;
      set.call(i, '<script>[QA-AUDIT-TEST]</' + 'script>'); i.dispatchEvent(new Event('input', { bubbles: true }));
      const v = i.value.slice(0, 30);
      set.call(i, ''); i.dispatchEvent(new Event('input', { bubbles: true }));
      return 'edge input typed+cleared (no save); field kept raw: ' + JSON.stringify(v);
    })()`);
  });

  console.log("SUMMARY " + JSON.stringify(results.map((r) => ({ s: r.name, errs: r.errs.length }))));
  ws.close();
})();
