#!/usr/bin/env node
/**
 * e2e-tool-surface-check.cjs — verifies the MCP tool-surface tab group on the
 * unified dashboard page (mcp-registry section) mounts EVERY tab's view.
 *
 * WHY: the four mcp/* views were orphaned by the middleware route rewrite
 * (TODO P2); ToolSurfaceTabs composes them onto the unified page. This check
 * is the zero-ambiguity regression gate: each tab button must exist, be
 * clickable, and actually mount its view (no dead tabs, no silent no-ops).
 *
 * SOUNDNESS NOTE (2026-02-08): the first version of this check passed on
 * false positives - its "mounted" regexes matched the tab LABELS in the page
 * text instead of mounted view content. The checks below assert structure
 * (role=tablist with 4 [role=tab] buttons), assert the click landed
 * (aria-selected flips), and assert the tabpanel CONTENT CHANGED after each
 * click - a label string can't satisfy those.
 *
 * READ-ONLY: only clicks tabs and reads the DOM. No mutations, no artifacts.
 *
 * Usage: node scripts/e2e-tool-surface-check.cjs [baseUrl] [cdpPort]
 *   baseUrl default http://127.0.0.1:7779, cdpPort default 9222
 */

const baseUrl = process.argv[2] || "http://127.0.0.1:7779";
const CDP = `http://127.0.0.1:${process.argv[3] || 9222}`;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function main() {
  const t = await (
    await fetch(`${CDP}/json/new?about:blank`, { method: "PUT" })
  ).json();
  if (!t?.webSocketDebuggerUrl) {
    console.log(`FAIL: could not open audit tab on ${CDP}`);
    process.exit(1);
  }
  const ws = new WebSocket(t.webSocketDebuggerUrl);
  const close = () => {
    fetch(`${CDP}/json/close/${t.id}`).catch(() => {});
    try { ws.close(); } catch {}
  };
  process.on("uncaughtException", (e) => {
    console.log(`CHECK-CRASH: ${e?.message || e}`);
    close();
    process.exit(1);
  });

  const results = [];
  let nextId = 10;
  const evalX = (expr) =>
    new Promise((res) => {
      const myId = ++nextId;
      const handler = (ev) => {
        const m = JSON.parse(ev.data);
        if (m.id === myId) {
          ws.removeEventListener("message", handler);
          res(m.result?.result?.value ?? "EVAL-FAIL");
        }
      };
      ws.addEventListener("message", handler);
      ws.send(
        JSON.stringify({
          id: myId,
          method: "Runtime.evaluate",
          params: { expression: expr, returnByValue: true },
        }),
      );
    });

  const timeout = setTimeout(() => {
    console.log(`TIMEOUT — partial: ${results.join(" | ")}`);
    close();
    process.exit(1);
  }, 90000);

  ws.onopen = () => {
    ws.send(JSON.stringify({ id: 1, method: "Runtime.enable" }));
    ws.send(JSON.stringify({ id: 3, method: "Page.enable" }));
    setTimeout(
      () =>
        ws.send(
          JSON.stringify({
            id: 4,
            method: "Page.navigate",
            params: { url: `${baseUrl}/dashboard?tab=page-b` },
          }),
        ),
      300,
    );
  };

  ws.onmessage = async (ev) => {
    const m = JSON.parse(ev.data);
    if (m.method !== "Page.loadEventFired") return;
    ws.removeEventListener("message", ws.onmessage);
    await sleep(14000);

    // 1. Structure: a [role=tablist] holding exactly 4 [role=tab] buttons
    //    (Catalog, AI Tools, Always-On, Inspector). This cannot be satisfied
    //    by stray page text - it requires the real elements.
    results.push(
      `structure:${await evalX(`(function(){
        var tl = document.querySelector('[role="tablist"]');
        if (!tl) return 'NO-TABLIST';
        var tabs = tl.querySelectorAll('[role="tab"]');
        var labels = Array.from(tabs).map(function(x){return (x.textContent||'').trim();});
        return tabs.length + ':' + labels.join(',');
      })()`)}`,
    );

    // 2. Default tab (Catalog) mounted: its unique search input exists AND is
    //    inside the tabpanel (not some other panel's copy).
    results.push(
      `catalog:${await evalX(`(function(){
        var panel = document.querySelector('[role="tabpanel"]');
        return !!(panel && panel.querySelector('input[placeholder*="Search tools"]'));
      })()`)}`,
    );

    // Helper: click tab N, then assert (a) aria-selected flipped to it and
    // (b) the tabpanel's content fingerprint changed (the view mounted).
    const clickAndAssert = async (index, name) => {
      const before = await evalX(`(function(){
        var p = document.querySelector('[role="tabpanel"]');
        return p ? (p.innerText||'').length + '|' + (p.innerText||'').slice(0,60) : 'NO-PANEL';
      })()`);
      const clicked = await evalX(`(function(){
        var tabs = document.querySelectorAll('[role="tablist"] [role="tab"]');
        var b = tabs[${index}];
        if (!b) return 'NO-TAB';
        b.click();
        return 'CLICKED';
      })()`);
      await sleep(3000);
      const state = await evalX(`(function(){
        var tabs = document.querySelectorAll('[role="tablist"] [role="tab"]');
        var b = tabs[${index}];
        var sel = b ? b.getAttribute('aria-selected') : 'none';
        var p = document.querySelector('[role="tabpanel"]');
        var after = p ? (p.innerText||'').length + '|' + (p.innerText||'').slice(0,60) : 'NO-PANEL';
        return sel + '||' + after;
      })()`);
      const [sel, after] = state.split("||");
      const changed = before !== after;
      results.push(
        `${name}:${clicked} sel:${sel} changed:${changed}`,
      );
      return clicked === "CLICKED" && sel === "true" && changed;
    };

    const okAI = await clickAndAssert(1, "ai");
    const okInsp = await clickAndAssert(3, "inspector");
    const okAO = await clickAndAssert(2, "alwaysOn");

    clearTimeout(timeout);
    const line = results.join(" | ");
    const structureOk = /structure:4:/.test(line);
    const catalogOk = /catalog:true/.test(line);
    const pass = structureOk && catalogOk && okAI && okInsp && okAO;
    console.log(`${pass ? "PASS" : "FAIL"}: ${line}`);
    close();
    process.exit(pass ? 0 : 1);
  };
}

main();
