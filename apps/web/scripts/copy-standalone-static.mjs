import fs from "fs";
import path from "path";
import { fileURLToPath } from "url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const webRoot = path.resolve(__dirname, "..");
const buildDir = path.join(webRoot, process.env.HN_DIST_DIR || ".next-build");
const staticSrc = path.join(buildDir, "static");

const standaloneRoot = path.join(buildDir, "standalone");
const targetNextBuildStatic = path.join(standaloneRoot, "apps", "web", ".next-build", "static");
const targetNextStatic = path.join(standaloneRoot, "apps", "web", ".next", "static");
const rootNextBuildStatic = path.join(standaloneRoot, ".next-build", "static");
const rootNextStatic = path.join(standaloneRoot, ".next", "static");

function copyRecursiveSync(src, dest) {
	const exists = fs.existsSync(src);
	const stats = exists && fs.statSync(src);
	const isDirectory = exists && stats.isDirectory();
	if (isDirectory) {
		if (!fs.existsSync(dest)) {
			fs.mkdirSync(dest, { recursive: true });
		}
		for (const childItemName of fs.readdirSync(src)) {
			copyRecursiveSync(
				path.join(src, childItemName),
				path.join(dest, childItemName),
			);
		}
	} else {
		fs.mkdirSync(path.dirname(dest), { recursive: true });
		fs.copyFileSync(src, dest);
	}
}

if (fs.existsSync(staticSrc)) {
	console.log(`[copy-static] Copying static assets from ${staticSrc} to standalone directories...`);
	copyRecursiveSync(staticSrc, targetNextBuildStatic);
	copyRecursiveSync(staticSrc, targetNextStatic);
	copyRecursiveSync(staticSrc, rootNextBuildStatic);
	copyRecursiveSync(staticSrc, rootNextStatic);
	console.log("[copy-static] Static assets copied successfully!");
} else {
	console.warn("[copy-static] Warning: Source static directory not found.");
}

// ── pnpm sibling-dep graft ─────────────────────────────────────────────────
// Next output file tracing misses private sibling deps of `next` under the
// pnpm layout (@swc/helpers, @next/env, styled-jsx, ...): the standalone then
// boots with MODULE_NOT_FOUND (verified 2026-12-04). Graft next
// pnpm neighbors into the standalone node_modules so the tree is self-sufficient.
const pnpmDir = path.resolve(webRoot, "..", "..", "node_modules", ".pnpm");
const graftTarget = path.join(standaloneRoot, "apps", "web", "node_modules");

function graftNextSiblings() {
	if (!fs.existsSync(pnpmDir) || !fs.existsSync(graftTarget)) return;
	const nextVariants = fs.readdirSync(pnpmDir).filter((d) => d.startsWith("next@"));
	if (nextVariants.length === 0) return;
	const src = path.join(pnpmDir, nextVariants[0], "node_modules");
	let grafted = 0;
	for (const entry of fs.readdirSync(src)) {
		const from = path.join(src, entry);
		const to = path.join(graftTarget, entry);
		if (fs.existsSync(to)) continue; // already traced or previously grafted
		copyRecursiveSync(from, to);
		grafted++;
	}
	console.log(`[graft] pnpm siblings of next grafted into standalone node_modules: ${grafted} entries`);
}

graftNextSiblings();
