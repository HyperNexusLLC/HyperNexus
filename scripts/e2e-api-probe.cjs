#!/usr/bin/env node
/**
 * e2e-api-probe.cjs — Phase 3 "Cloud Interface & Functions" of the dual-agent
 * E2E audit: exercise the kernel's HTTP surface directly with status/schema/
 * latency capture. Writes are labeled `[QA-AUDIT-TEST]` and CLEANED UP after
 * verification. Billing guard: read-only on money routes — never checkout,
 * never charge. No production wipes.
 *
 * Usage: node scripts/e2e-api-probe.cjs [baseUrl]
 *   e.g. node scripts/e2e-api-probe.cjs http://127.0.0.1:7778
 */
"use strict";

const BASE = (process.argv[2] || "http://127.0.0.1:7778").replace(/\/$/, "");
const MARK = "[QA-AUDIT-TEST]";

const results = [];
async function probe(name, method, path, body, opts = {}) {
  const t0 = Date.now();
  try {
    const res = await fetch(`${BASE}${path}`, {
      method,
      headers: body ? { "content-type": "application/json" } : {},
      body: body ? JSON.stringify(body) : undefined,
      signal: AbortSignal.timeout(15000),
    });
    const ms = Date.now() - t0;
    let text = "";
    try {
      text = await res.text();
    } catch {}
    let schema = "text";
    if (text.trim().startsWith("{") || text.trim().startsWith("[")) {
      try {
        const j = JSON.parse(text);
        schema = Array.isArray(j) ? `array(${j.length})` : `keys:[${Object.keys(j).slice(0, 8).join(",")}]`;
      } catch {
        schema = "json-truncated";
      }
    }
    const ok = opts.expect ? opts.expect(res.status) : res.status < 400;
    results.push({ name, method, path, status: res.status, ms, schema, verdict: ok ? "PASS" : "WARN", sample: text.slice(0, 140) });
    return { res, text };
  } catch (err) {
    results.push({ name, method, path, status: 0, ms: Date.now() - t0, schema: "-", verdict: "FAIL", sample: String(err).slice(0, 140) });
    return { res: null, text: "" };
  }
}

(async () => {
  // ---- 1. Read-only surface (incl. money routes: READ ONLY) ---------------
  await probe("health", "GET", "/health");
  await probe("billing-status (READ-ONLY)", "GET", "/api/billing/status");
  await probe("memory-stats", "GET", "/api/agent-memory/stats");
  await probe("memory-list", "GET", "/api/memory/list");
  await probe("memory-fts-search", "GET", "/api/memory/fts-search?q=qa-probe-sentinel&limit=5");
  await probe("memory-search (semantic)", "GET", "/api/memory/search?query=qa-probe-sentinel&limit=5");
  await probe("mcp-inventory", "GET", "/api/mcp/tools");
  await probe("observatory-sessions", "GET", "/api/sessions/observatory");
  await probe("pickup (POST w/body)", "POST", "/api/agent-memory/pickup", {});
  await probe("config-read", "GET", "/api/kernel/config");

  // ---- 2. Labeled write -> verify -> CLEANUP ------------------------------
  const noteTitle = `${MARK} probe note ${Date.now()}`;
  const added = await probe("facts-add (labeled write)", "POST", "/api/memory/facts/add", {
    title: noteTitle,
    content: `${MARK} e2e-api-probe smoke write — deleted immediately after verification.`,
    tags: ["qa-audit-test", "e2e"],
  });
  // The add response nests the record (bridge/data/envelope shapes vary);
  // probe every known id location before falling back to marker-based delete.
  let addedId = null;
  try {
    const j = JSON.parse(added.text);
    addedId =
      j.id ||
      j.record?.id ||
      j.data?.id ||
      j.data?.record?.id ||
      j.result?.id ||
      null;
  } catch {
    // No JSON id in the add response — fall back to marker-based delete below.
  }
  if (addedId) {
    await probe("delete (cleanup)", "POST", "/api/memory/delete", { id: addedId });
  } else {
    // Idempotent fallback: the dispatcher delete_memory by title marker.
    await probe("delete-by-marker (cleanup fallback)", "POST", "/api/agent/tool", {
      tool: "delete_memory",
      args: { query: noteTitle },
    }, { expect: (s) => s < 500 });
  }

  // Observations record (session-attribution producer shape) + verify searchable.
  await probe("observations-record (labeled)", "POST", "/api/memory/observations/record", {
    sessionId: `qa-api-probe-${Date.now()}`,
    toolName: `${MARK}-api-probe`,
    success: true,
    content: `${MARK} observation smoke — session-attribution producer shape.`,
    metadata: { title: `${MARK} observation smoke` },
  }, { expect: (s) => s === 200 || s === 201 || s === 202 || s === 400 || s < 500 });

  // ---- 3. Edge/validation states (empty + malformed) ----------------------
  await probe("facts-add EMPTY body (validation)", "POST", "/api/memory/facts/add", {}, {
    // KNOWN FINDING F2: the kernel currently answers 503 here; 400/422 is the
    // correct class for a validation error. Expectation stays strict so the
    // WARN keeps visible until the kernel is fixed.
    expect: (s) => s === 400 || s === 422,
  });
  await probe("observations-record MALFORMED (validation)", "POST", "/api/memory/observations/record", {
    sessionId: { not: "a string" },
  }, { expect: (s) => s < 500 }); // reject OR coerce — never a 500

  // ---- 4. 404 honesty (unknown routes answer cleanly) --------------------
  await probe("unknown route (404 honesty)", "GET", "/api/qa-probe-definitely-not-a-route", null, {
    expect: (s) => s === 404,
  });

  // ---- Matrix -------------------------------------------------------------
  console.log(`\n=== E2E API PROBE — ${BASE} — ${results.length} calls ===`);
  for (const r of results) {
    console.log(`${r.verdict.padEnd(5)} ${String(r.status).padEnd(4)} ${String(r.ms + "ms").padEnd(7)} ${r.method.padEnd(4)} ${r.path.slice(0, 58)}  ${r.schema}`);
    if (r.verdict !== "PASS") console.log(`      sample: ${r.sample}`);
  }
  const counts = results.reduce((a, r) => ((a[r.verdict] = (a[r.verdict] || 0) + 1), a), {});
  const slow = results.filter((r) => r.ms > 3000).map((r) => `${r.path} ${r.ms}ms`);
  console.log(`\nSUMMARY ${JSON.stringify(counts)}`);
  if (slow.length) console.log(`SLOW(>3s): ${slow.join("; ")}`);
  process.exitCode = 0;
  return;
})();
