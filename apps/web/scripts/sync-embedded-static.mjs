// Repair / keep-in-sync the embedded distDir static root for the standalone
// dashboard — without a full rebuild.
//
// Why this exists (2026-12-10): apps/web/scripts/build-dashboard.mjs step 5
// already knows that standalone server.js BAKES its build-time distDir name
// ("./.next-build-locked-<ts>") and serves /_next/static from
// <standaloneApp>/<thatName>/static. A manual graft (manifests + static into
// .next/static) left that baked path empty: HTML 200'd while every
// /_next/static/* 404'd and the UI hung on RECONNECTING / "Loading dashboard".
// This script is the same fix, runnable after a graft, after a locked merge,
// or from a watchdog when assets suddenly 404.
//
// Usage: node scripts/sync-embedded-static.mjs
// Safe to re-run. Exit 0 when static is present at the baked path.

import fs from "fs";
import path from "path";
import { fileURLToPath } from "url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const webRoot = path.resolve(__dirname, "..");
const distDir = path.join(webRoot, ".next-build");
const appDir = path.join(distDir, "standalone", "apps", "web");

function log(msg) {
	console.log(`[sync-embedded-static] ${msg}`);
}

function copyRecursiveSync(src, dest) {
	const st = fs.statSync(src);
	if (st.isDirectory()) {
		if (!fs.existsSync(dest)) fs.mkdirSync(dest, { recursive: true });
		for (const entry of fs.readdirSync(src)) {
			copyRecursiveSync(path.join(src, entry), path.join(dest, entry));
		}
	} else {
		fs.mkdirSync(path.dirname(dest), { recursive: true });
		fs.copyFileSync(src, dest);
	}
}

const serverJs = path.join(appDir, "server.js");
if (!fs.existsSync(serverJs)) {
	log(`no standalone server.js at ${serverJs}`);
	process.exit(1);
}

const raw = fs.readFileSync(serverJs, "utf8");
// Prefer distDirRoot (bare name); fall back to distDir (often "./name").
const mRoot = /"distDirRoot"\s*:\s*"([^"]+)"/.exec(raw);
const mDir = /"distDir"\s*:\s*"([^"]+)"/.exec(raw);
let root = mRoot?.[1];
if (!root && mDir?.[1]) {
	root = mDir[1].replace(/^\.\//, "").replace(/\/$/, "");
}
if (!root) root = ".next";
log(`baked distDirRoot=${mRoot?.[1] ?? "(none)"} distDir=${mDir?.[1] ?? "(none)"} -> using '${root}'`);

const srcStatic = path.join(distDir, "static");
if (!fs.existsSync(srcStatic)) {
	log(`no source static at ${srcStatic} — run a build first`);
	process.exit(1);
}

const destStatic = path.join(appDir, root, "static");
copyRecursiveSync(srcStatic, destStatic);
const n = fs.readdirSync(destStatic, { recursive: true, withFileTypes: true })
	.filter((e) => e.isFile()).length;
log(`static populated at standalone/apps/web/${root}/static (${n} files)`);

// Reap stale embedded locked dirs so the served dir does not accumulate one
// per build (mirrors build-dashboard.mjs).
for (const entry of fs.readdirSync(appDir)) {
	if (entry.startsWith(".next-build-locked-") && entry !== root) {
		try {
			fs.rmSync(path.join(appDir, entry), { recursive: true, force: true });
			log(`reaped stale embedded dist dir ${entry}`);
		} catch {
			/* held open - next build retries */
		}
	}
}

process.exit(0);
