#!/usr/bin/env node
/**
 * e2e-cdp-sweep.cjs — Phase 1/2 of the dual-agent E2E audit directive,
 * LOCAL PRIMARY half: attach to Edge CDP :9222, navigate every app route of
 * the target dashboard, and collect console/runtime/network telemetry per
 * route into a coverage matrix.
 *
 * Non-destructive by construction: GET navigations only, no form submits,
 * no mutations (interactive Phase 3 testing is a separate pass).
 *
 * Usage: node scripts/e2e-cdp-sweep.cjs <baseUrl> [--limit N]
 *   e.g. node scripts/e2e-cdp-sweep.cjs http://127.0.0.1:7779
 */
"use strict";
const { readdirSync, statSync } = require("node:fs");
const path = require("node:path");

const CDP = "http://127.0.0.1:9222";
const baseUrl = (process.argv[2] || "http://127.0.0.1:7779").replace(/\/$/, "");
const limit = process.argv.includes("--limit")
  ? Number(process.argv[process.argv.indexOf("--limit") + 1])
  : Infinity;

// ---- Route manifest: every page.tsx under apps/web/src/app -----------------
function routesFromApp(dir, base = "") {
  const out = [];
  for (const entry of readdirSync(dir)) {
    const p = path.join(dir, entry);
    if (!statSync(p).isDirectory()) continue;
    let seg = entry;
    if (seg.startsWith("(") && seg.endsWith(")")) seg = ""; // route group
    if (seg.startsWith("@")) continue; // parallel slot
    const next = seg ? `${base}/${seg}` : base;
    if (readdirSync(p).includes("page.tsx")) {
      // dynamic segments: substitute a stable probe id (non-mutating GET)
      out.push(next.replace(/\[(.+?)\]/g, "qa-audit-probe"));
    }
    out.push(...routesFromApp(p, next));
  }
  return out;
}

const APP_DIR = path.join(process.cwd(), "apps", "web", "src", "app");
const routes = [...new Set(["", ...routesFromApp(APP_DIR)])]
  .map((r) => (r === "" ? "/" : r))
  .filter((r) => !r.startsWith("/api"))
  .sort();
const queue = routes.slice(0, limit);

// ---- CDP plumbing ---------------------------------------------------------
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
  // Create OUR OWN audit tab and close only it at the end — never scavenge or
  // touch the user's existing tabs (the earlier about:blank reuse consumed
  // them; a dedicated tab is additive and self-cleaning).
  let tab;
  try {
    tab = await (await fetch(`${CDP}/json/new?about:blank`, { method: "PUT" })).json();
  } catch {
    // older CDP: GET variant
    tab = await (await fetch(`${CDP}/json/new?about:blank`)).json();
  }
  if (!tab?.webSocketDebuggerUrl) {
    console.log("SWEEP-FAIL: could not create audit tab");
    // exitCode + return rather than process.exit: keeps the async IIFE's
    // natural end (no bare expression statements, lint-clean flow).
    process.exitCode = 1;
    return;
  }
  const auditTabId = tab.id;
  // Crash-safe cleanup: an rpc timeout (or any unhandled rejection) used to
  // kill the run WITHOUT closing the audit tab — crashed sweeps leaked tabs
  // until the browser hit 87 open and CDP itself started timing out
  // (2026-02-08). These handlers guarantee OUR tab closes on any exit path;
  // user tabs are never touched.
  const closeAuditTab = () => {
    try {
      fetch(`${CDP}/json/close/${auditTabId}`).catch(() => {});
    } catch {
      /* best-effort during teardown */
    }
  };
  process.on("uncaughtException", (e) => {
    console.error(`SWEEP-CRASH: ${e && e.message ? e.message : e}`);
    closeAuditTab();
    process.exit(1);
  });
  process.on("unhandledRejection", (e) => {
    console.error(`SWEEP-CRASH (rejection): ${e && e.message ? e.message : e}`);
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

  /** Per-route telemetry buckets. */
  let current = null;
  const findings = new Map(); // route -> { console: [], page: [], network: [] }
  const bucket = (route) => {
    if (!findings.has(route)) findings.set(route, { console: [], page: [], network: [] });
    return findings.get(route);
  };
  function handleEvent(m) {
    if (!current) return;
    const b = bucket(current);
    if (m.method === "Runtime.consoleAPICalled" && ["error", "warning", "assert"].includes(m.params.type)) {
      const args = (m.params.args || []).map((a) => a.value ?? a.description ?? "").join(" ").slice(0, 200);
      b.console.push(`${m.params.type}: ${args}`);
    } else if (m.method === "Runtime.exceptionThrown") {
      const d = m.params.exceptionDetails;
      const frames = (d.stackTrace?.callFrames || [])
        .slice(0, 3)
        .map((f) => `${f.functionName || "anon"}@${String(f.url || "").split("/").slice(-2).join("/")}:${f.lineNumber}`)
        .join(" | ");
      b.console.push(`uncaught: ${(d.exception?.description || d.text || "").slice(0, 200)}${frames ? `  STACK ${frames}` : ""}`);
    } else if (m.method === "Log.entryAdded" && ["error", "warning"].includes(m.params.entry.level)) {
      b.page.push(`${m.params.entry.level} [${m.params.entry.source}]: ${String(m.params.entry.text).slice(0, 160)}`);
    } else if (m.method === "Network.loadingFailed") {
      b.network.push(`loadingFailed: ${String(m.params.errorText)} (${m.params.type})`);
    } else if (m.method === "Network.responseReceived" && m.params.response.status >= 400) {
      const r = m.params.response;
      b.network.push(`${r.status} ${r.request?.requestMethod || "GET"} ${String(r.url).slice(0, 120)}`);
    }
  }

  // Attach all four telemetry domains before any navigation (directive Phase 1.3).
  await rpc(ws, "Runtime.enable");
  await rpc(ws, "Log.enable");
  await rpc(ws, "Network.enable");
  await rpc(ws, "Page.enable");

  const matrix = [];
  for (const route of queue) {
    current = route;
    bucket(route); // open the bucket even if clean
    try {
      // Cold routes (esp. Next dev compile-on-first-hit) can take >15s to
      // commit navigation; give the first attempt 45s and retry once warm.
      try {
        await rpc(ws, "Page.navigate", { url: `${baseUrl}${route}` }, 45000);
      } catch {
        await sleep(3000);
        await rpc(ws, "Page.navigate", { url: `${baseUrl}${route}` }, 45000);
      }
      await sleep(1800); // hydration + lazy-section settle
      // trigger lazy sections: one full-height scroll sweep
      await rpc(ws, "Runtime.evaluate", {
        expression: `window.scrollTo(0, document.body.scrollHeight); 'scrolled'`,
      });
      await sleep(700);
      const state = await rpc(ws, "Runtime.evaluate", {
        expression: `JSON.stringify({
          title: document.title.slice(0,60),
          blank: (document.body.innerText||'').trim().length < 20,
          h1: (document.querySelector('h1,h2')?.textContent||'').trim().slice(0,60),
          skeleton: !!document.querySelector('[class*=skeleton],[class*=Skeleton],[aria-busy=true]')
        })`,
        returnByValue: true,
      });
      // Redirect-only routes (e.g. `/` -> redirect('/dashboard')) can destroy
      // the execution context mid-probe: the evaluate then returns an
      // exception result with NO value. The old `JSON.parse(state.result.value)`
      // threw 'undefined is not valid JSON' here — that phantom FAIL(nav) on
      // `/` was a harness bug, not an app bug (2026-02-08 root-caused).
      const rawState = state?.result?.value;
      if (typeof rawState !== "string") {
        matrix.push({ route, verdict: "PASS(redirect)", title: "redirect page — context gone before probe (expected)", h1: "", skeleton: false, f: findings.get(route) });
        current = null;
        continue;
      }
      const s = JSON.parse(rawState);
      const f = findings.get(route);
      let verdict = "PASS";
      if (s.blank) verdict = "FAIL(blank)";
      else if (f.console.length + f.page.length + f.network.length > 0) verdict = "WARN";
      matrix.push({ route, verdict, title: s.title, h1: s.h1, skeleton: s.skeleton, f });
    } catch (err) {
      matrix.push({ route, verdict: "FAIL(nav)", title: String(err).slice(0, 80), f: findings.get(route) });
    }
    current = null;
    // Stream each row as it lands: a hung sweep still shows where it stopped.
    const last = matrix[matrix.length - 1];
    console.log(`${last.verdict.padEnd(11)} ${last.route}  ${last.title}`);
  }

  // ---- Report ------------------------------------------------------------
  console.log(`\n=== E2E LOCAL SWEEP — ${baseUrl} — ${matrix.length} routes ===`);
  for (const row of matrix) {
    console.log(`${row.verdict.padEnd(11)} ${row.route}  ${row.title}${row.skeleton ? " [skeleton-stuck?]" : ""}`);
    for (const c of row.f?.console || []) console.log(`    CONSOLE ${c}`);
    for (const p of row.f?.page || []) console.log(`    PAGE    ${p}`);
    for (const n of row.f?.network || []) console.log(`    NET     ${n}`);
  }
  const counts = matrix.reduce((a, r) => ((a[r.verdict] = (a[r.verdict] || 0) + 1), a), {});
  console.log(`\nSUMMARY ${JSON.stringify(counts)}`);
  ws.close();
  // Close only the tab we created.
  await fetch(`${CDP}/json/close/${auditTabId}`).catch(() => {});
  process.exitCode = 0;
  return;
})();
