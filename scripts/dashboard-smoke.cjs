#!/usr/bin/env node
const { readdirSync } = require("node:fs");
const path = require("node:path");

const base = new URL(process.env.DASHBOARD_URL || "http://127.0.0.1:7779");
const timeout = Number(process.env.DASHBOARD_TIMEOUT_MS || 12_000);
const appDir = path.resolve(__dirname, "../apps/web/src/app");
const routes = new Set();
const dynamicRoutes = new Set();

for (const file of readdirSync(appDir, { recursive: true })) {
  if (!/^page\.[jt]sx?$/.test(path.basename(file))) continue;
  const segments = path.dirname(file).split(path.sep).filter(segment => segment !== ".");
  if (segments.some(segment => segment.startsWith("_"))) continue;
  const route = "/" + segments.filter(segment => !segment.startsWith("(") && !segment.startsWith("@")).join("/");
  (segments.some(segment => segment.startsWith("[")) ? dynamicRoutes : routes).add(route);
}

// These pages render features of their own. A successful response from the
// dashboard home would mask a proxy that intercepted either route.
const directPages = new Set(["/dashboard", "/dashboard/mcp"]);

async function checkRoute(route) {
  const start = new URL(route, base);
  const response = await fetch(start, { signal: AbortSignal.timeout(timeout) });
  await response.body?.cancel();
  const finalUrl = new URL(response.url);
  if (!response.ok || !response.headers.get("content-type")?.includes("text/html")) {
    throw new Error(`HTTP ${response.status} from ${finalUrl}`);
  }
  if (finalUrl.origin !== base.origin) {
    throw new Error(`redirected outside dashboard to ${finalUrl.origin}`);
  }
  if (directPages.has(route) && finalUrl.pathname !== start.pathname) {
    throw new Error(`redirected to ${finalUrl.pathname}${finalUrl.search}`);
  }
}

async function main() {
  if (!Number.isSafeInteger(timeout) || timeout <= 0) {
    throw new Error("DASHBOARD_TIMEOUT_MS must be a positive integer");
  }

  const failures = [];
  const sortedRoutes = [...routes].sort();
  for (let offset = 0; offset < sortedRoutes.length; offset += 4) {
    await Promise.all(sortedRoutes.slice(offset, offset + 4).map(async route => {
      try {
        await checkRoute(route);
      } catch (error) {
        const detail = error.cause?.code || error.message;
        failures.push({ route, detail });
      }
    }));
  }

  for (const { route, detail } of failures) console.error(`FAIL ${route} (${detail})`);
  if (dynamicRoutes.size) console.log(`Skipped dynamic routes without fixtures: ${[...dynamicRoutes].sort().join(", ")}`);
  console.log(`Dashboard smoke against ${base.origin}: ${routes.size - failures.length}/${routes.size} routes passed`);
  process.exitCode = failures.length || !routes.size ? 1 : 0;
}

main().catch(error => {
  console.error(error.message);
  process.exitCode = 1;
});
