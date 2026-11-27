// Read-only smoke checks against routes published by the Go kernel.
const BASE = process.env.HYPERNEXUS_URL || "http://127.0.0.1:7778";
const EP = [
  "/health", "/version", "/api/system/overview", "/api/runtime/status", "/api/config/status",
  "/api/mcp/status", "/api/mcp/servers", "/api/mcp/tools", "/api/native/tools/search?q=files",
  "/api/memory/list?limit=1", "/api/memory/fts-search?q=a&limit=1", "/api/skills", "/api/skills/summary",
  "/api/sessions/summary", "/api/sessions/imported/list?limit=1", "/api/billing/status", "/api/providers/status",
  "/api/mesh/status", "/api/metrics/stats", "/api/catalog/stats", "/api/agent-memory/stats",
  "/api/plan/summary", "/api/workflows", "/api/team/list", "/api/plan/mode", "/api/tools/search?query=files",
  "/api/council/sessions", "/api/director/status", "/api/swarm/missions", "/api/squad",
  "/api/submodules", "/api/knowledge/graph", "/api/memory/observations/recent", "/api/repograph/stats",
  "/api/symbols", "/api/research/queue", "/api/clouddev/providers", "/api/browser/status",
  "/api/import/summary", "/api/settings", "/api/audit?limit=1", "/api/tool-chains",
];
let ok = 0;
const blocked = [];
const failures = [];
for (const ep of EP) {
  try {
    const r = await fetch(new URL(ep, BASE), {
      redirect: "error",
      signal: AbortSignal.timeout(15_000),
    });
    const data = await r.json();
    if (r.ok && data && data.success !== false && data.ok !== false) {
      ok++;
    } else if (ep === "/api/team/list" && r.status === 400 && data?.error === "token required") {
      blocked.push(`${ep}: requires a team token`);
    } else if (ep === "/api/browser/status" && r.status === 503 &&
      data?.data?.available === false && data?.bridge?.fallback === "go-local-browser") {
      blocked.push(`${ep}: browser runtime unavailable`);
    } else if (ep === "/api/symbols" && r.status === 503 &&
      Array.isArray(data?.data) && data.data.length === 0 && data?.bridge?.fallback === "go-local-symbols") {
      blocked.push(`${ep}: upstream symbols service and local pin index unavailable`);
    } else {
      failures.push(`[${r.status}] ${ep}`);
    }
  } catch (error) {
    failures.push(`[ERR] ${ep}: ${error.message}`);
  }
}
console.log(`ENDPOINT SWEEP: ${ok} healthy, ${blocked.length} unavailable, ${failures.length} failed (${EP.length} total)`);
for (const entry of blocked) console.log(`  SKIP ${entry}`);
for (const entry of failures) console.error(`  FAIL ${entry}`);
process.exitCode = failures.length ? 1 : 0;
