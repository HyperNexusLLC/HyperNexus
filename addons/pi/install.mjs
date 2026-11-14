#!/usr/bin/env node
// HyperNexus addon: pi — installs hypernexus.ts + MCP snippet (models are pi-native; pi owns Meta OAuth).
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
const HOME = os.homedir() || process.env.USERPROFILE || process.env.HOME || "";
const MODE = process.argv.includes("--uninstall") ? "uninstall" : process.argv.includes("--check") ? "check" : "install";
const TAG = "[hypernexus-pi]";
const META_MODELS = ["muse-spark-1.3-contributor", "muse-wonder-1.0-contributor"];
const META_RAW = process.env.META_MODEL || "";
const META_NORM = META_RAW.startsWith("meta/") ? META_RAW.slice(5) : META_RAW;
const META_MODEL = META_MODELS.includes(META_NORM) ? META_NORM : META_MODELS[0];
const log = (m) => console.log(`${TAG} ${m}`);
const read = (p) => { try { return fs.readFileSync(p, "utf8"); } catch { return null; } };
const write = (f, c) => { fs.mkdirSync(path.dirname(f), { recursive: true }); fs.writeFileSync(f, c, "utf8"); };
const HERE = path.dirname(new URL(import.meta.url).pathname.replace(/^\/([A-Z]:)/, "$1"));
const SRC_EXT = path.join(HERE, "hypernexus.ts");
const DST_EXT = path.join(HOME, ".pi", "agent", "extensions", "hypernexus.ts");
const MCP_FILE = path.join(HOME, ".pi", "agent", "mcp.json");
const AUTH_FILE = path.join(HOME, ".pi", "agent", "auth.json");
const SETTINGS_FILE = path.join(HOME, ".pi", "agent", "settings.json");
const REPO_ROOT = path.resolve(HERE, "..", "..");
const CANON_SKILLS = path.join(REPO_ROOT, ".agent", "skills");
const DST_SKILLS = path.join(HOME, ".pi", "agent", "skills");
const SKILL_NAMES = ["hypernexus", "hypernexus-ops", "hypernexus-workflows"];
function snippetServer() {
  const raw = read(path.join(HERE, "mcp.pi.json"));
  return JSON.parse(raw).mcpServers.hypernexus;
}
function install() {
  const src = read(SRC_EXT);
  if (!src) { log(`FATAL: missing ${SRC_EXT}`); process.exit(1); }
  const dst = read(DST_EXT);
  if (dst !== null && dst !== src) write(DST_EXT + ".bak", dst);
  write(DST_EXT, src);
  let mcp = {};
  let mcpParseOk = true;
  const raw = read(MCP_FILE);
  if (raw) { try { mcp = JSON.parse(raw); } catch { mcpParseOk = false; log(`WARNING: cannot parse ${MCP_FILE}; leaving it untouched.`); } }
  if (mcpParseOk) {
    mcp.mcpServers = mcp.mcpServers && typeof mcp.mcpServers === "object" ? mcp.mcpServers : {};
    mcp.mcpServers.hypernexus = snippetServer();
    write(MCP_FILE, JSON.stringify(mcp, null, 2) + "\n");
  }
  for (const s of SKILL_NAMES) {
    const sSrc = read(path.join(CANON_SKILLS, s, "SKILL.md"));
    if (sSrc) write(path.join(DST_SKILLS, s, "SKILL.md"), sSrc);
  }
  log(`extension installed -> ${DST_EXT} (+ MCP + ${SKILL_NAMES.length} skills synced).`);
  log(`Meta model is pi-native: defaultProvider meta / defaultModel ${META_MODEL} (see meta-model.pi.md). META_MODEL env selects spark (default) or wonder (opt-in).`);
  return true;
}
function check() {
  const gaps = [];
  const src = read(SRC_EXT);
  const dst = read(DST_EXT);
  if (!src) gaps.push(`missing source ${SRC_EXT}`);
  if (dst === null) gaps.push(`extension not installed (${DST_EXT})`);
  else if (src !== null && dst !== src) gaps.push("installed extension drifted from source (re-run install)");
  const mraw = read(MCP_FILE);
  if (!mraw) gaps.push(`missing ${MCP_FILE}`);
  else { try { const o = JSON.parse(mraw); if (!o?.mcpServers?.hypernexus) gaps.push("mcp.json: no mcpServers.hypernexus"); } catch { gaps.push("mcp.json invalid"); } }
  const araw = read(AUTH_FILE);
  if (!araw) gaps.push(`missing ${AUTH_FILE}`);
  else { try { const o = JSON.parse(araw); if (!o?.meta?.refresh) gaps.push("auth.json: no meta.refresh (run /login meta in pi)"); } catch { gaps.push("auth.json invalid"); } }
  const sraw = read(SETTINGS_FILE);
  if (!sraw) gaps.push(`missing ${SETTINGS_FILE}`);
  else {
    if (!/"defaultProvider"\s*:\s*"meta"/.test(sraw)) gaps.push('settings.json: defaultProvider is not "meta"');
    const _mm = /"defaultModel"\s*:\s*"([^"]+)"/.exec(sraw);
    if (!_mm || !META_MODELS.includes(_mm[1])) gaps.push(`settings.json: defaultModel is not a Meta contributor model (expected ${META_MODEL} per META_MODEL)`);
    else if (_mm[1] !== META_MODEL) gaps.push(`settings.json: defaultModel is "${_mm[1]}" but META_MODEL expects "${META_MODEL}" -- update settings.json or unset META_MODEL`);
  }
  if (gaps.length) { console.log(`${TAG} CHECK FAILED:\n  - ${gaps.join("\n  - ")}`); process.exit(1); }
  console.log(`${TAG} CHECK OK: extension + MCP + meta OAuth + model pin.`);
}
function uninstall() {
  try { fs.rmSync(DST_EXT, { force: true }); } catch {}
  const raw = read(MCP_FILE);
  if (raw) {
    try {
      const o = JSON.parse(raw);
      if (o?.mcpServers?.hypernexus?.command?.includes("hypernexus")) {
        delete o.mcpServers.hypernexus;
        write(MCP_FILE, JSON.stringify(o, null, 2) + "\n");
      }
    } catch {}
  }
  log("uninstalled (extension removed, MCP entry removed).");
}
if (MODE === "check") check();
else if (MODE === "uninstall") uninstall();
else install();
