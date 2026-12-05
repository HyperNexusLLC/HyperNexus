const fs = require("node:fs");
const p = "C:/Users/hyper/workspace/HyperNexus/apps/web/src/app/api/go/[...path]/route.ts";
let s = fs.readFileSync(p, "utf8");
const R = (label, pattern, repl) => {
  const next = s.replace(pattern, repl);
  if (next === s) { console.log("NO-OP: " + label); process.exitCode = 1; }
  else { s = next; console.log("fixed: " + label); }
};

// A. Top doc: truncated local doc + GO_SIDECAR_BASE + old-name gh doc → one clean doc.
R("doc-block seam",
  /\/\*\*\r?\n \* TN Kernel reverse proxy\.[\s\S]*?const GO_SIDECAR_BASE =\r?\n\tprocess\.env\.TORMENTNEXUS_GO_SIDECAR_URL \|\| "http:\/\/127\.0\.0\.1:7778";\r?\n\r?\n\/\*\*\r?\n \* Go sidecar reverse proxy\.[\s\S]*?http:\/\/127\.0\.0\.1:7778\/api\/mcp\/status\.\r?\n \*\//,
  `/**
 * TN Kernel reverse proxy.
 *
 * Browser requests to /api/go/<path> are forwarded to the TN Kernel
 * at <kernelBase>/<path>. The path is passed through verbatim so
 * that callers can target any kernel endpoint - e.g. /api/go/health
 * -> http://127.0.0.1:7778/health, or /api/go/api/mcp/status ->
 * http://127.0.0.1:7778/api/mcp/status. Legacy dashboard root aliases
 * are remapped through remapPath below.
 */`);

// B. Spliced duplicate GET fragment between FORWARDED_AUTH_HEADERS and buildUpstreamHeaders.
R("spliced GET fragment",
  /\] as const;\r?\nexport async function GET\(\r?\n\trequest: NextRequest,\r?\n\t\{ params \}: \{ params: Promise<\{ path: string\[\] \}> \},\r?\n\) \{\r?\n\tconst resolvedParams = await params;\r?\n\tconst pathSegments = resolvedParams\.path\.join\("\/"\);\r?\n\tconst targetURL = `\$\{GO_SIDECAR_BASE\}\/\$\{remapPath\(pathSegments\)\}`;\r?\n\r?\nfunction buildUpstreamHeaders/,
  "] as const;\n\nfunction buildUpstreamHeaders");

// C. Error-fragment spliced inside buildUpstreamHeaders's header loop.
R("spliced error fragment in buildUpstreamHeaders",
  /\r?\n\t\t\/\/ Non-JSON response — pass through as text\r?\n\t\tconst text = await response\.text\(\);\r?\n\t\treturn new NextResponse\(text, \{\r?\n\t\t\tstatus: response\.status,\r?\n\t\t\theaders: \{ "content-type": contentType \},\r?\n\t\t\}\);\r?\n\t\} catch \(error\) \{\r?\n\t\tconst message =\r?\n\t\t\terror instanceof Error \? error\.message : "Go sidecar unreachable";\r?\n\t\treturn NextResponse\.json\(\r?\n\t\t\t\{ success: false, error: message, sidecarURL: targetURL \},\r?\n\t\t\t\{ status: 502 \},\r?\n\t\t\);\r?\n\t\}\r?\n\tif \(hasBody\)/,
  "\n\t}\n\tif (hasBody)");

// D. Duplicate targetURL line (old generation) in proxyKernelRequest.
R("duplicate targetURL",
  /\tconst targetURL = `\$\{resolveKernelBase\(\)\}\/\$\{remapPath\(pathSegments\)\}\$\{search\}`;\r?\n\tconst targetURL = `\$\{GO_SIDECAR_BASE\}\/\$\{remapPath\(pathSegments\)\}`;/,
  "\tconst targetURL = `${resolveKernelBase()}/${remapPath(pathSegments)}${search}`;");

// E. Catch interleave in proxyKernelRequest: keep the test-pinned local envelope.
R("catch envelope seam",
  /\t\treturn NextResponse\.json\(\r?\n\t\t\t\{ success: false, error: message, kernelURL: targetURL \},\r?\n\t\t\terror instanceof Error \? error\.message : "Go sidecar unreachable";\r?\n\t\treturn NextResponse\.json\(\r?\n\t\t\t\{ success: false, error: message, sidecarURL: targetURL \},\r?\n\t\t\t\{ status: 502 \},\r?\n\t\t\);/,
  "\t\treturn NextResponse.json(\n\t\t\t{ success: false, error: message, kernelURL: targetURL },\n\t\t\t{ status: 502 },\n\t\t);");

fs.writeFileSync(p, s);
console.log("route.ts repair pass complete");
