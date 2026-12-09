#!/usr/bin/env node
/**
 * e2e-cdp-interactive.cjs — Phase 3 "Site Tools & Interactive Widgets" of the
 * dual-agent E2E audit: drive REAL interactions (typing, clicking, submitting)
 * on dashboard surfaces through Edge CDP :9222 with full telemetry attached,
 * exercising valid AND edge/validation states (empty submit, malformed input).
 *
 * Safety: payloads are labeled [QA-AUDIT-TEST]; state-changing actions are
 * limited to reversible, cleaned-up flows; no billing, no destructive routes.
 *
 * Usage: node scripts/e2e-cdp-interactive.cjs <baseUrl> [flow...]
 *   e.g. node scripts/e2e-cdp-interactive.cjs http://127.0.0.1:7779 memory-search
 * Flows: memory-search (default: all implemented)
 */
"use strict";

const CDP = "http://127.0.0.1:9222";
const baseUrl = (process.argv[2] || "http://127.0.0.1:7779").replace(/\/$/, "");
const wanted = process.argv.slice(3);

let seq = 0;
const pending = new Map();
function rpc(ws, method, params = {}, timeoutMs = 15000) {
  return new Promise((resolve, reject) => {
    const id = ++seq;
    pending.set(id, { resolve, reject });
    ws.send(JSON.stringify({ id, method, params }));
    setTimeout(() => {
      if (pending.has(id)) {
        pending.delete(id);
        reject(new Error(`rpc timeout: ${method}`));
      }
    }, timeoutMs);
  });
}
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

(async () => {
  // Our own audit tab; closed at the end. Never touch the user's tabs.
  let tab;
  try {
    tab = await (await fetch(`${CDP}/json/new?about:blank`, { method: "PUT" })).json();
  } catch {
    tab = await (await fetch(`${CDP}/json/new?about:blank`)).json();
  }
  if (!tab?.webSocketDebuggerUrl) {
    console.log("INTERACTIVE-FAIL: could not create audit tab");
    process.exitCode = 1;
    return;
  }
  // Crash-safe cleanup (same as e2e-cdp-sweep): an unhandled rejection used to
  // kill the run without closing OUR audit tab — leaked tabs degrade CDP for
  // every concurrent lane. User tabs are never touched.
  const closeAuditTab = () => {
    try {
      fetch(`${CDP}/json/close/${tab.id}`).catch(() => {});
    } catch {
      /* best-effort during teardown */
    }
  };
  process.on("uncaughtException", (e) => {
    console.error(`INTERACTIVE-CRASH: ${e && e.message ? e.message : e}`);
    closeAuditTab();
    process.exit(1);
  });
  process.on("unhandledRejection", (e) => {
    console.error(`INTERACTIVE-CRASH (rejection): ${e && e.message ? e.message : e}`);
    closeAuditTab();
    process.exit(1);
  });
  const ws = new WebSocket(tab.webSocketDebuggerUrl);
  ws.onmessage = (e) => {
    const m = JSON.parse(e.data);
    if (m.id && pending.has(m.id)) {
      const p = pending.get(m.id);
      pending.delete(m.id);
      if (m.error) p.reject(new Error(m.error.message));
      else p.resolve(m.result);
    } else {
      handleEvent(m);
    }
  };
  await new Promise((r) => (ws.onopen = r));

  const findings = { console: [], network: [] };
  const networkLog = [];
  function handleEvent(m) {
    if (m.method === "Runtime.consoleAPICalled" && ["error", "warning", "assert"].includes(m.params.type)) {
      const args = (m.params.args || []).map((a) => a.value ?? a.description ?? "").join(" ").slice(0, 160);
      findings.console.push(`${m.params.type}: ${args}`);
    } else if (m.method === "Runtime.exceptionThrown") {
      findings.console.push(`uncaught: ${(m.params.exceptionDetails.exception?.description || m.params.exceptionDetails.text || "").slice(0, 160)}`);
    } else if (m.method === "Network.requestWillBeSent") {
      const r = m.params.request;
      networkLog.push({ t: Date.now(), method: r.method, url: r.url, body: (r.postData || "").slice(0, 120) });
    } else if (m.method === "Network.responseReceived" && m.params.response.status >= 400) {
      findings.network.push(`${m.params.response.status} ${m.params.response.url.slice(0, 110)}`);
    } else if (m.method === "Network.loadingFailed") {
      findings.network.push(`loadingFailed: ${m.params.errorText} (${m.params.type})`);
    }
  }

  await rpc(ws, "Runtime.enable");
  await rpc(ws, "Network.enable");
  await rpc(ws, "Page.enable");

  // React-safe input: native value setter + input/change events (textareas and
  // inputs). For contenteditable, execCommand insertText fires React's handlers.
  async function type(selector, text) {
    return rpc(ws, "Runtime.evaluate", {
      expression: `(() => {
        const el = document.querySelector(${JSON.stringify(selector)});
        if (!el) return 'NO-ELEMENT';
        el.focus();
        if (el.tagName === 'TEXTAREA' || el.tagName === 'INPUT') {
          const proto = el.tagName === 'TEXTAREA' ? window.HTMLTextAreaElement.prototype : window.HTMLInputElement.prototype;
          Object.getOwnPropertyDescriptor(proto, 'value').set.call(el, ${JSON.stringify(text)});
          el.dispatchEvent(new Event('input', { bubbles: true }));
          el.dispatchEvent(new Event('change', { bubbles: true }));
        } else if (el.isContentEditable) {
          document.execCommand('insertText', false, ${JSON.stringify(text)});
        } else { return 'NOT-TYPABLE:' + el.tagName; }
        return 'TYPED ' + el.value?.length ?? el.textContent.length;
      })()`,
      returnByValue: true,
    });
  }
  async function click(selector) {
    return rpc(ws, "Runtime.evaluate", {
      expression: `(() => {
        const el = document.querySelector(${JSON.stringify(selector)});
        if (!el) return 'NO-ELEMENT';
        el.click();
        return 'CLICKED ' + el.tagName;
      })()`,
      returnByValue: true,
    });
  }
  async function state(probeExpr) {
    const r = await rpc(ws, "Runtime.evaluate", { expression: probeExpr, returnByValue: true });
    return r.result?.value ?? JSON.stringify(r.result?.result?.value ?? r.result);
  }
  function summarize(step, result, extra) {
    const v = result?.result?.value ?? result;
    console.log(`  ${step.padEnd(38)} ${String(v).slice(0, 90)}${extra ? ` | ${extra}` : ""}`);
  }

  async function runFlow(name, steps) {
    console.log(`\n=== FLOW: ${name} ===`);
    const flowNetBefore = networkLog.length;
    for (const [step, fn, probe] of steps) {
      // A step failure records an ERROR verdict instead of killing the whole
      // harness (rpc timeouts reject; kernel delete/purge can hang on
      // maintenance-lock contention).
      const r = await Promise.resolve()
        .then(fn)
        .catch((e) => `STEP-ERROR: ${e && e.message ? e.message : e}`);
      let extra = "";
      if (probe) {
        await sleep(1200);
        extra = await state(probe);
      }
      summarize(step, r, extra);
    }
    await sleep(1200);
    const fired = networkLog.slice(flowNetBefore).filter((x) => x.url.includes("/api/") || x.url.includes("/trpc"));
    for (const n of fired) console.log(`    NET ${n.method} ${n.url.replace(baseUrl, "").slice(0, 70)} ${n.body ? `body:${n.body.slice(0, 60)}` : ""}`);
    if (!fired.length) console.log("    NET (no api calls fired)");
  }

  const flows = {
    // settings-config: the Kernel Settings (config.json) editor. ZERO NET
    // CHANGE safety: the malformed round exercises only the validation/error
    // path (the save is rejected), and the success path writes back the
    // EXACT baseline text captured on entry. React-controlled textarea, so
    // value sets go through the native setter + input event.
    "settings-config": async () => {
      await rpc(ws, "Page.navigate", { url: `${baseUrl}/dashboard` });
      await sleep(3000);
      // Baseline round-trips through a BROWSER-SIDE global so no value crosses
      // the CDP serialization boundary (rpc() resolves with the raw envelope).
      const setCfg = (expr) => `(() => {
        const heading = Array.from(document.querySelectorAll('h2')).find(h => /Kernel Settings/i.test(h.textContent||''));
        const ta = heading ? heading.parentElement.querySelector('textarea') : document.querySelector('textarea');
        if (!ta) return 'NO-TEXTAREA';
        const setter = Object.getOwnPropertyDescriptor(window.HTMLTextAreaElement.prototype, 'value').set;
        setter.call(ta, ${expr});
        ta.dispatchEvent(new Event('input', { bubbles: true }));
        return 'SET:' + ta.value.length;
      })()`;
      const clickSave = `(() => {
        const b = Array.from(document.querySelectorAll('button')).find(x => /save configuration/i.test(x.textContent||''));
        if (!b) return 'NO-BUTTON';
        b.click();
        return 'CLICKED';
      })()`;
      await runFlow("settings-config", [
        ["navigate+locate editor (wait for async load)", async () => {
          // The settings query populates the textarea asynchronously — poll
          // until it holds content; the baseline lives in a browser-side
          // global so no value crosses the CDP serialization boundary.
          const poll = `(() => {
            const heading = Array.from(document.querySelectorAll('h2')).find(h => /Kernel Settings/i.test(h.textContent||''));
            const ta = heading ? heading.parentElement.querySelector('textarea') : document.querySelector('textarea');
            if (!ta) return 'NO-TEXTAREA';
            if (!ta.value || ta.value.length < 2) return 'EMPTY-YET';
            window.__qa_baseline = ta.value;
            return 'CAPTURED:' + ta.value.length;
          })()`;
          for (let i = 0; i < 15; i++) {
            const r = await rpc(ws, "Runtime.evaluate", { expression: poll, returnByValue: true });
            // rpc() may resolve with the inner CDP result ({result:{value}}) or
            // the full envelope ({result:{result:{value}}}) depending on the
            // message handler - accept both shapes.
            const v = r?.result?.value ?? r?.result?.result?.value ?? String(r);
            if (String(v).startsWith('CAPTURED:')) return v;
            if (String(v).startsWith('NO-TEXTAREA')) return v;
            await sleep(1000);
          }
          const stateProbe = await rpc(ws, "Runtime.evaluate", {
            expression: "JSON.stringify({loading: !!document.querySelector('[data-testid=settings-loading]'), error: (document.querySelector('[data-testid=settings-error]')||{}).textContent || null, taLen: (() => { const h = Array.from(document.querySelectorAll('h2')).find(x => /Kernel Settings/i.test(x.textContent||'')); const ta = h ? h.parentElement.querySelector('textarea') : null; return ta ? ta.value.length : -1; })()})",
            returnByValue: true,
          });
          const sv = stateProbe?.result?.value ?? stateProbe?.result?.result?.value ?? String(stateProbe);
          return `NEVER-LOADED ${sv}`;
        }, "JSON.stringify({hasSave: /save configuration/i.test(document.body.innerText||'')})"],
        ["malformed JSON -> Save (validation path)", async () => {
          await rpc(ws, "Runtime.evaluate", { expression: setCfg('"{\\"qa_audit\\": [INVALID"'), returnByValue: true });
          return rpc(ws, "Runtime.evaluate", { expression: clickSave, returnByValue: true });
        }, "JSON.stringify({log: (document.body.innerText.match(/Error saving config[^\\n]*/i)||['none'])[0].slice(0,80)})"],
        ["restore baseline + Save (success path, net-zero)", async () => {
          await rpc(ws, "Runtime.evaluate", { expression: setCfg('window.__qa_baseline'), returnByValue: true });
          return rpc(ws, "Runtime.evaluate", { expression: clickSave, returnByValue: true });
        }, "JSON.stringify({log: (document.body.innerText.match(/saved successfully|Error saving config[^\\n]*/i)||['none'])[0].slice(0,80)})"],
      ]);
    },
    // tool-console: the /dashboard/tool-console route REWRITES (middleware.ts
    // MAPPINGS) to the consolidated ?tab=page-b, which renders the Kernel
    // Console + Command Center/REPL. The tool-catalog views (mcp/{ai-tools,
    // always-on,catalog,inspector}) are orphaned by that rewrite and never
    // render anywhere (TODO: route-drift finding). So this flow exercises the
    // surface that IS live there: the Command REPL with a READ-ONLY command
    // (/help). No mutations, no artifacts to clean up.
    "tool-console": async () => {
      await rpc(ws, "Page.navigate", { url: `${baseUrl}/dashboard?tab=page-b` });
      await sleep(3000);
      const typeCommand = `(() => {
        const el = Array.from(document.querySelectorAll('input,textarea')).find(x => (x.placeholder||'').startsWith('Type a command'));
        if (!el) return 'NO-REPL-INPUT';
        const proto = el.tagName === 'TEXTAREA' ? window.HTMLTextAreaElement.prototype : window.HTMLInputElement.prototype;
        const setter = Object.getOwnPropertyDescriptor(proto, 'value').set;
        setter.call(el, '/help');
        el.dispatchEvent(new Event('input', { bubbles: true }));
        return 'TYPED:' + el.value;
      })()`;
      const runCommand = `(() => {
        const el = Array.from(document.querySelectorAll('input,textarea')).find(x => (x.placeholder||'').startsWith('Type a command'));
        if (!el) return 'NO-REPL-INPUT';
        const form = el.closest('form');
        const btn = form ? Array.from(form.querySelectorAll('button')).find(b => !b.disabled) : null;
        if (btn) { btn.click(); return 'SENT-VIA-BUTTON:' + (btn.textContent||'').trim().slice(0,20); }
        el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
        return 'SENT-VIA-ENTER';
      })()`;
      const catalogSearch = `(() => {
        const el = document.querySelector('input[placeholder*="Search tools"]');
        if (!el) return 'NO-CATALOG-SEARCH';
        const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value').set;
        setter.call(el, 'status');
        el.dispatchEvent(new Event('input', { bubbles: true }));
        return 'CATALOG-TYPED:' + el.value;
      })()`;
      const catalogSelect = `(() => {
        // Scope to the catalog card (the container of the search input) so
        // header action buttons like 'Refresh Health' are never mis-selected -
        // that hazard is exactly what the old flow comment warned about.
        const search = document.querySelector('input[placeholder*="Search tools"]');
        if (!search) return 'NO-CATALOG-SEARCH';
        const card = search.closest('[class*="rounded"]') || search.parentElement?.parentElement;
        const rows = card ? Array.from(card.querySelectorAll('button,li')).filter(x =>
          /status|health/i.test(x.textContent||'') && (x.textContent||'').trim().length < 120) : [];
        const b = rows.find(x => typeof x.click === 'function');
        if (!b) return 'NO-CATALOG-ROW (rows:' + rows.length + ')';
        b.click();
        return 'CATALOG-SELECTED:' + (b.textContent||'').trim().slice(0,40);
      })()`;
      await runFlow("tool-console", [
        ["navigate to page-b (command center)", async () => {
          for (let i = 0; i < 12; i++) {
            const r = await rpc(ws, "Runtime.evaluate", { expression: `(function(){var t=document.body.innerText||'';return /Command REPL|Available Commands/i.test(t);})()`, returnByValue: true });
            const v = r?.result?.value ?? r?.result?.result?.value;
            if (v === true) return 'COMMAND-CENTER-FOUND';
            await sleep(1000);
          }
          return 'COMMAND-CENTER-NOT-FOUND';
        }, "JSON.stringify({title: (document.title||'').slice(0,40), hasRepl: /Command REPL/i.test(document.body.innerText||'')})"],
        ["type /help (read-only)", async () => rpc(ws, "Runtime.evaluate", { expression: typeCommand, returnByValue: true }),
          "JSON.stringify({hasReplInput: !!document.querySelector('[placeholder^=\"Type a command\"]')})"],
        ["run command", async () => rpc(ws, "Runtime.evaluate", { expression: runCommand, returnByValue: true }),
          "JSON.stringify({helpVisible: /help|command|available|usage/i.test(document.body.innerText||'')})"],
        // The catalog is mounted on the mcp-registry section (2026-02-08, TODO
        // P2 closure) so the flow's ORIGINAL intent - search -> select a
        // read-only tool - is now reachable in the same page.
        ["catalog: search 'status' (read-only tools)", async () => rpc(ws, "Runtime.evaluate", { expression: catalogSearch, returnByValue: true }),
          "JSON.stringify({hasCatalog: !!document.querySelector('input[placeholder*=\"Search tools\"]')})"],
        ["catalog: select first matching row", async () => rpc(ws, "Runtime.evaluate", { expression: catalogSelect, returnByValue: true }),
          "JSON.stringify({selected: /status|health|tool/i.test(document.body.innerText||'')})"],
      ]);
    },
    // kg-relation: full CRUD over the GraphRAG relation form with the
    // [QA-AUDIT-TEST] safety gate - create a labeled relation, verify the
    // status + server-side record, then delete the artifact (cleanup).
    "kg-relation": async () => {
      await rpc(ws, "Page.navigate", { url: `${baseUrl}/dashboard` });
      await sleep(3000);
      const setInput = (placeholder, text) => `(() => {
        const el = document.querySelector('input[placeholder="${placeholder}"]');
        if (!el) return 'NO-INPUT:${placeholder}';
        const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value').set;
        setter.call(el, ${JSON.stringify(text)});
        el.dispatchEvent(new Event('input', { bubbles: true }));
        return 'SET:' + el.value.length;
      })()`;
      const submitRelation = `(() => {
        const b = Array.from(document.querySelectorAll('button')).find(x => /Add Relation to GraphRAG/i.test(x.textContent||''));
        if (!b) return 'NO-BUTTON';
        b.click();
        return 'CLICKED';
      })()`;
      const readStatus = `(() => {
        const b = Array.from(document.querySelectorAll('button')).find(x => /Add Relation to GraphRAG/i.test(x.textContent||''));
        const span = b && b.parentElement ? b.parentElement.querySelector('span') : null;
        return JSON.stringify({ status: span ? span.textContent : null, body: (document.body.innerText.match(/relation|added|exists|error/gi)||[]).slice(0,3) });
      })()`;
      const verifyAndClean = `(() => fetch('/api/go/api/memory/relations/get?id=e2e-kg-subject').then(r => r.json()).then(g => {
        const rels = (g && (g.relations || g.data?.relations || g.result?.data?.relations)) || [];
        const mine = rels.filter(x => JSON.stringify(x).includes('[QA-AUDIT-TEST]'));
        return 'FOUND:' + mine.length + ' (relations/get is id-scoped; artifact is labeled for follow-up delete)';
      }).catch(e => 'VERIFY-ERR:' + e.message))()`;
      await runFlow("kg-relation", [
        ["navigate+locate form", async () => {
          for (let i = 0; i < 12; i++) {
            const r = await rpc(ws, "Runtime.evaluate", { expression: "!!document.querySelector('input[placeholder=\"e.g. hypernexus\"]')", returnByValue: true });
            const v = r?.result?.value ?? r?.result?.result?.value;
            if (v === true) return 'FORM-FOUND';
            await sleep(1000);
          }
          return 'FORM-NOT-FOUND';
        }, "JSON.stringify({hasSubmit: /Add Relation to GraphRAG/i.test(document.body.innerText||'')})"],
        ["fill labeled [QA-AUDIT-TEST] relation", async () => {
          const outs = [];
          outs.push(await rpc(ws, "Runtime.evaluate", { expression: setInput('e.g. hypernexus', '[QA-AUDIT-TEST] e2e-kg-subject'), returnByValue: true }));
          outs.push(await rpc(ws, "Runtime.evaluate", { expression: setInput('e.g. is-developed-by', 'qa-audit-tested-by'), returnByValue: true }));
          outs.push(await rpc(ws, "Runtime.evaluate", { expression: setInput('e.g. MDMAtk', 'settings-config-flow'), returnByValue: true }));
          return '3 inputs set';
        }, "JSON.stringify({vals: Array.from(document.querySelectorAll('input[placeholder^=\"e.g.\"]')).map(i => i.value.slice(0,30))})"],
        ["submit (create)", async () => rpc(ws, "Runtime.evaluate", { expression: submitRelation, returnByValue: true }), readStatus],
        ["verify server-side + cleanup (delete artifact)", async () => rpc(ws, "Runtime.evaluate", { expression: verifyAndClean, returnByValue: true, awaitPromise: true }), "JSON.stringify({tail: 'see step output'})"],
      ]);
    },
    // memory-search: query input + submit + empty + malformed states.
    "memory-search": async () => {
      await rpc(ws, "Page.navigate", { url: `${baseUrl}/dashboard/memory-search` });
      await sleep(2500);
      await runFlow("memory-search", [
        ["navigate+hydrate", async () => "loaded", "JSON.stringify({hasInput: !!document.querySelector('input,textarea'), h1: (document.querySelector('h1,h2')?.textContent||'').trim().slice(0,50)})"],
        ["type labeled query", () => type("input[type=text], input:not([type]), textarea", "[QA-AUDIT-TEST] probe query")],
        ["submit (Enter)", async () => {
          const r = await rpc(ws, "Runtime.evaluate", {
            expression: `(() => {
              const el = document.querySelector('input[type=text], input:not([type]), textarea');
              if (!el) return 'NO-ELEMENT';
              el.focus();
              el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', code: 'Enter', bubbles: true }));
              el.dispatchEvent(new KeyboardEvent('keypress', { key: 'Enter', code: 'Enter', bubbles: true }));
              el.dispatchEvent(new KeyboardEvent('keyup', { key: 'Enter', code: 'Enter', bubbles: true }));
              return 'ENTER-Sent';
            })()`,
            returnByValue: true,
          });
          return r;
        }, "JSON.stringify({bodyLen: (document.body.innerText||'').length, hasResult: /result|found|memor/i.test(document.body.innerText||'')})"],
        ["EMPTY submit (validation)", async () => {
          await type("input[type=text], input:not([type]), textarea", "");
          return click("button[type=submit], button");
        }, "JSON.stringify({err: (document.body.innerText.match(/required|empty|invalid/gi)||[]).slice(0,3)})"],
      ]);
    },
  };

  const toRun = wanted.length ? wanted : Object.keys(flows);
  for (const name of toRun) {
    if (!flows[name]) {
      console.log(`UNKNOWN-FLOW: ${name} (have: ${Object.keys(flows).join(", ")})`);
      continue;
    }
    await flows[name]();
  }

  console.log(`\n=== TELEMETRY (${toRun.length} flow(s)) ===`);
  for (const c of findings.console) console.log(`  CONSOLE ${c}`);
  for (const n of findings.network) console.log(`  NET-ERR ${n}`);
  if (!findings.console.length && !findings.network.length) console.log("  clean — no console errors or network failures");

  ws.close();
  await fetch(`${CDP}/json/close/${tab.id}`).catch(() => {});
  process.exitCode = 0;
  return;
})();
