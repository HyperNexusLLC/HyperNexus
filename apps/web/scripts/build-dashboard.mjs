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
process.exit(copyStatus);
