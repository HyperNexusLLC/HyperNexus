import { describe, expect, it } from "vitest";
import fs from "node:fs";
import path from "node:path";
import { SURFACE_CLUSTERS } from "./dashboard-surface-directory";

// Route-drift pin for the Surface Directory (2026-12-07 consolidation audit).
// The directory is the discoverability layer for every dashboard route; this
// test guarantees it cannot drift from the real tree in either direction:
//   - an entry pointing at a deleted page = dead link in the index;
//   - a page missing from the index = a feature back to invisible.
// Both failures were the status quo before the directory existed (74 routes
// were direct-URL-only orphans), so both directions are pinned.

const dashboardDir = __dirname;

function walk(dir: string): string[] {
	const out: string[] = [];
	for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
		const full = path.join(dir, entry.name);
		if (entry.isDirectory()) out.push(...walk(full));
		else if (entry.name === "page.tsx") out.push(full);
	}
	return out;
}

const realRoutes = walk(dashboardDir)
	.map((file) => {
		const rel = path.relative(dashboardDir, file).replace(/\\/g, "/");
		// Root home route (dashboard/page.tsx) hosts the directory itself;
		// its relative path is bare "page.tsx" — not a listed surface.
		return rel === "page.tsx" ? "" : rel.replace(/\/page\.tsx$/, "");
	})
	.filter((route) => route !== "");

describe("dashboard surface directory", () => {
	const entries = SURFACE_CLUSTERS.flatMap((cluster) => cluster.entries);
	const listedRoutes = entries.map((entry) => entry.route);

	it("every listed surface has a real page.tsx", () => {
		for (const entry of entries) {
			expect(
				fs.existsSync(path.join(dashboardDir, entry.route, "page.tsx")),
				`directory entry "${entry.label}" points at missing route ${entry.route}`,
			).toBe(true);
		}
	});

	it("every real page is listed in exactly one cluster", () => {
		const seen = new Set(listedRoutes);
		for (const route of realRoutes) {
			expect(seen.has(route), `route ${route} is missing from the surface directory`).toBe(
				true,
			);
		}
		const dupes = listedRoutes.filter((route, i) => listedRoutes.indexOf(route) !== i);
		expect(dupes, `duplicate directory entries: ${dupes.join(", ")}`).toEqual([]);
	});

	it("every entry carries a label, description, and tooltip", () => {
		for (const entry of entries) {
			expect(entry.label.length, JSON.stringify(entry)).toBeGreaterThan(0);
			expect(entry.description.length, JSON.stringify(entry)).toBeGreaterThan(0);
			expect(entry.tooltip.length, JSON.stringify(entry)).toBeGreaterThan(0);
		}
	});
});
