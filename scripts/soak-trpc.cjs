#!/usr/bin/env node
/*
 * soak-trpc.cjs — sustained-load soak for the tRPC compat layer.
 *
 * WHY: the 2026-12-06 cache-key fix (trpc_handler.go) ended a class where
 * batched calls could silently serve ANOTHER input's cached result. This soak
 * hammers the two cacheable, input-dependent procedures (mcp.searchTools with
 * rotating queries, billing.getCostHistory with rotating windows) and checks
 * the invariant the bug violated: different inputs must not return identical
 * payloads back-to-back, while identical inputs must (cache still works).
 *
 * It also counts transport errors and samples nothing else — no writes, no
 * mutations, safe against the live kernel (read-only GETs).
 *
 * Usage: node scripts/soak-trpc.cjs [--minutes 15] [--interval 6]
 * Output: progress lines + a final `SOAK-SUMMARY {json}` line for the caller.
 */
const http = require("http");

const args = process.argv.slice(2);
const numArg = (name, dflt) => {
  const i = args.indexOf(`--${name}`);
  return i >= 0 && args[i + 1] ? Number(args[i + 1]) : dflt;
};
const MINUTES = numArg("minutes", 15);
const INTERVAL_S = numArg("interval", 6);
const HOST = "127.0.0.1";
const PORT = 7778;

// Clearly distinct inputs: two different queries must never collide, and a
// repeat of the same query must hit the cache. "soak-<n>" markers rotate.
const QUERIES = ["memory", "billing tools", "skill disclosure", "session", "audit", "mcp routing"];
const DAYS = [3, 7, 14, 30, 90];

const stats = {
  rounds: 0,
  calls: 0,
  errors: 0,
  poisoningSuspects: 0,
  cacheHits: 0,
  firstError: null,
};

function get(path) {
  return new Promise((resolve) => {
    const req = http.get({ host: HOST, port: PORT, path, timeout: 10000 }, (res) => {
      let body = "";
      res.on("data", (c) => (body += c));
      res.on("end", () => resolve({ status: res.statusCode, body }));
    });
    req.on("error", (e) => resolve({ status: 0, body: String(e) }));
    req.on("timeout", () => { req.destroy(); resolve({ status: 0, body: "timeout" }); });
  });
}

function enc(input) {
  return encodeURIComponent(JSON.stringify({ json: input }));
}

async function round(i) {
  const q1 = QUERIES[i % QUERIES.length];
  const q2 = QUERIES[(i + 1) % QUERIES.length];
  const d = DAYS[i % DAYS.length];

  // 1) input A, single mode
  const a = await get(`/trpc/mcp.searchTools?input=${enc({ query: q1 })}`);
  // 2) different input B immediately after — must NOT be identical to A
  //    (identical payload = the exact poisoning the fix removed)
  const b = await get(`/trpc/mcp.searchTools?input=${enc({ query: q2 })}`);
  // 3) repeat A — should be byte-identical (cache hit) unless TTL expired
  const a2 = await get(`/trpc/mcp.searchTools?input=${enc({ query: q1 })}`);
  // 4) batch mode, different input again (the original bug's path)
  const batch = await get(`/trpc/mcp.searchTools?batch=1&input=${encodeURIComponent(JSON.stringify({ 0: { json: { query: q2 } } }))}`);
  // 5) second cacheable proc with rotating window
  const hist = await get(`/trpc/billing.getCostHistory?input=${enc({ days: d })}`);

  for (const r of [a, b, a2, batch, hist]) {
    stats.calls++;
    if (r.status !== 200) {
      stats.errors++;
      if (!stats.firstError) stats.firstError = `status ${r.status}: ${r.body.slice(0, 120)}`;
    }
  }
  if (a.status === 200 && b.status === 200 && a.body === b.body && a.body.length > 0) {
    stats.poisoningSuspects++;
    console.log(`POISON-SUSPECT round ${i}: distinct inputs "${q1}" vs "${q2}" returned identical payloads`);
  }
  if (a.status === 200 && a2.status === 200 && a.body === a2.body) stats.cacheHits++;
  stats.rounds++;
}

(async () => {
  console.log(`soak start: ${MINUTES}min, every ${INTERVAL_S}s, target ${HOST}:${PORT} (read-only)`);
  const end = Date.now() + MINUTES * 60000;
  let i = 0;
  while (Date.now() < end) {
    await round(i++);
    if (i % 10 === 0) console.log(`progress: ${stats.rounds} rounds, ${stats.calls} calls, ${stats.errors} errors, ${stats.poisoningSuspects} suspects, ${stats.cacheHits} cache-hits`);
    await new Promise((r) => setTimeout(r, INTERVAL_S * 1000));
  }
  console.log("SOAK-SUMMARY " + JSON.stringify(stats));
})();
