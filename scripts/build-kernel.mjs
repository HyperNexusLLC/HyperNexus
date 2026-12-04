import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../", import.meta.url));
const requestedEdition = process.env.HN_EDITION?.trim().toLowerCase();
const edition = requestedEdition === "corporate" || !requestedEdition
  ? "hypernexus"
  : requestedEdition;

if (edition !== "tormentnexus" && edition !== "hypernexus") {
  console.error("HN_EDITION must select hypernexus or tormentnexus");
  process.exit(2);
}

const args = process.argv.slice(2);
if (args.length && (args.length !== 2 || args[0] !== "--output" || !args[1])) {
  console.error("Usage: pnpm build:kernel [--output path]");
  process.exit(2);
}

const suffix = process.platform === "win32" ? ".exe" : "";
const output = args.length ? resolve(args[1]) : resolve(root, "bin", edition + suffix);
const version = readFileSync(resolve(root, "VERSION"), "utf8").trim();
const buildArgs = [
  "build",
  "-buildvcs=false",
  "-ldflags", `-X gitlab.com/HyperNexusLLC/HyperNexus/internal/buildinfo.Version=${version}`,
  "-o", output,
];
if (edition === "tormentnexus") buildArgs.push("-tags", edition);
buildArgs.push("./cmd/nexus");

const result = spawnSync("go", buildArgs, { cwd: resolve(root, "go"), stdio: "inherit" });
if (result.error) console.error(result.error.message);
process.exitCode = result.status ?? 1;
