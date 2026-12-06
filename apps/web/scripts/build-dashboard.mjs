// Dashboard build orchestrator.
//
// Replaces `clean-build && next build && copy-standalone-static` with a
// lock-aware pipeline. Why: a wedged dashboard process can hold
// .next-build/standalone/apps/web as its CWD (observed 2026-12-04: an
// elevated child of the HyperNexus-KernelWatchdog task, unkillable from a
// normal shell). That lock blocks deletion of the dist dir, so both
// clean-build and `next build`'s own output cleanup fail with EBUSY and
// every rebuild fails - including the release gate's.
//
// A directory locked as some process's CWD cannot be deleted or renamed,
// but files CAN still be created inside it. So when the dist dir is locked:
//   1. build to a fresh dist dir (HN_DIST_DIR escape hatch in next.config.js)
//   2. merge the fresh standalone tree back into the locked dir
//   3. run the static-copy + pnpm-graft step against the real .next-build
// The normal path is unchanged.

import fs from "fs";
import path from "path";
import { spawnSync } from "child_process";
import { fileURLToPath } from "url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const webRoot = path.resolve(__dirname, "..");
const distDir = path.join(webRoot, ".next-build");

function log(msg) {
	console.log(`[build] ${msg}`);
}

function run(cmd, args, opts = {}) {
	const r = spawnSync(cmd, args, {
		cwd: webRoot,
		stdio: "inherit",
		shell: process.platform === "win32",
		...opts,
	});
	return r.status ?? 1;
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

// Best-effort cleanup of stale temp dist dirs from earlier locked-mode
// builds. They accumulate one per build and leak into test discovery
// (2026-12-04: vitest collected test-file copies inside them). A dir whose
// lock has since been released deletes fine; a still-locked one is skipped.
for (const entry of fs.readdirSync(webRoot)) {
	if (entry.startsWith(".next-build-locked-")) {
		const stale = path.join(webRoot, entry);
		// Only reap dirs older than 1 hour so the current build's dir survives.
		try {
			if (Date.now() - fs.statSync(stale).mtimeMs > 3600_000) {
				fs.rmSync(stale, { recursive: true, force: true });
				log(`reaped stale temp dist dir ${entry}`);
			}
		} catch { /* still locked - leave it */ }
	}
}
// ── 1. clean (best effort; the lock case is handled below) ────────────────
run(process.execPath, [path.join(__dirname, "clean-build.mjs")]);
const distStillThere = fs.existsSync(distDir);
const locked = distStillThere && fs.existsSync(path.join(distDir, "standalone", "apps", "web"));

const effectiveDist = locked
	? path.join(webRoot, `.next-build-locked-${Date.now()}`)
	: distDir;

if (locked) {
	log(
		".next-build is locked (a process holds standalone/apps/web as CWD) - " +
			"building to a fresh dist dir and merging back. This is the 2026-12-04 " +
			"wedged-dashboard recovery path.",
	);
}

// ── 2. next build ─────────────────────────────────────────────────────────
const buildEnv = { ...process.env };
if (locked) buildEnv.HN_DIST_DIR = path.basename(effectiveDist);
const buildStatus = run(
	process.execPath,
	[path.join(webRoot, "node_modules", "next", "dist", "bin", "next"), "build"],
	{ env: buildEnv },
);
if (buildStatus !== 0) {
	log(`next build failed (status=${buildStatus})`);
	process.exit(buildStatus);
}

// ── 3. merge back when built to a temp dist dir ───────────────────────────
if (locked) {
	const freshStandalone = path.join(effectiveDist, "standalone");
	if (!fs.existsSync(freshStandalone)) {
		log(`fresh build produced no standalone output at ${freshStandalone}`);
		process.exit(1);
	}
	log("merging fresh standalone into the locked .next-build...");
	copyRecursiveSync(freshStandalone, path.join(distDir, "standalone"));
	const freshStatic = path.join(effectiveDist, "static");
	if (fs.existsSync(freshStatic)) {
		copyRecursiveSync(freshStatic, path.join(distDir, "static"));
	}
	log("merge complete (the temp dist dir is left in place - it can be deleted after the holder exits)");
}

// ── 4. static assets + pnpm sibling graft (operates on .next-build) ──────
const copyStatus = run(process.execPath, [path.join(__dirname, "copy-standalone-static.mjs")]);

// ── 5. populate the embedded distDir static root (2026-12-06) ────────────
// The merged/standalone server.js has its build-time distDir name BAKED IN
// (e.g. "./.next-build-locked-1796575346143") and serves /_next/static from
// <standaloneApp>/<thatName>/static. Next enumerates that folder into an
// allowlist AT BOOT (next/dist/server/lib/router-utils/filesystem.js:
// nextStaticFolderItems) - files added later 404 until restart. The merge
// brings server/ along with the standalone tree but NOT that static/ dir,
// so a booted dashboard rendered every page while 404-ing every hashed asset
// (observed live: 103/103 routes with console 404s, HTTP / still 200).
// Populate it from the complete dist static tree, and reap older embedded
// locked dirs so the served dir does not accumulate one per build.
{
	const appDir = path.join(distDir, "standalone", "apps", "web");
	const serverJs = path.join(appDir, "server.js");
	if (fs.existsSync(serverJs)) {
		const m = /"distDirRoot":"([^"]+)"/.exec(fs.readFileSync(serverJs, "utf8"));
		const root = m ? m[1] : ".next-build";
		const src = path.join(distDir, "static");
		if (fs.existsSync(src)) {
			copyRecursiveSync(src, path.join(appDir, root, "static"));
			log(`static populated at standalone/apps/web/${root}/static`);
		}
		for (const entry of fs.readdirSync(appDir)) {
			if (entry.startsWith(".next-build-locked-") && entry !== root) {
				try {
					fs.rmSync(path.join(appDir, entry), { recursive: true, force: true });
					log(`reaped stale embedded dist dir ${entry}`);
				} catch { /* held open - next build retries */ }
			}
		}
	}
}

process.exit(copyStatus);
