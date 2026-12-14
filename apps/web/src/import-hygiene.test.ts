import { describe, expect, it } from "vitest";
import fs from "node:fs";
import path from "node:path";

// Concurrent-lane hazard gate (TODO.md): a racing lane once spliced duplicate
// import lines into plans/view.tsx. TypeScript will not always fail on that
// class of damage, so pin it here: no exact-duplicate import statements and no
// redeclared import bindings anywhere under apps/web/src or packages/*/src.

const webSrc = path.join(__dirname);
const repoRoot = path.resolve(__dirname, "../../..");
const packagesRoot = path.join(repoRoot, "packages");
const roots = [
	webSrc,
	...fs
		.readdirSync(packagesRoot, { withFileTypes: true })
		.filter((e) => e.isDirectory())
		.map((e) => path.join(packagesRoot, e.name)),
];

function walk(dir: string): string[] {
	const out: string[] = [];
	if (!fs.existsSync(dir)) return out;
	for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
		const full = path.join(dir, entry.name);
		if (entry.isDirectory()) {
			// skip build output and dependency trees
			if (["node_modules", "dist", ".next", "coverage"].includes(entry.name)) continue;
			out.push(...walk(full));
		} else if (/\.(tsx?|jsx?)$/.test(entry.name) && !entry.name.endsWith(".d.ts")) {
			out.push(full);
		}
	}
	return out;
}

type Issue = { file: string; line: number; kind: "exact-dup" | "binding-dup"; text: string; first: number };

function scanFile(file: string): Issue[] {
	const lines = fs.readFileSync(file, "utf8").split(/\r?\n/);
	const seen = new Map<string, number>();
	const bindings = new Map<string, number>();
	const issues: Issue[] = [];
	const rel = path.relative(repoRoot, file).replace(/\\/g, "/");

	const claim = (name: string, line: number) => {
		if (bindings.has(name)) {
			issues.push({ file: rel, line, kind: "binding-dup", text: name, first: bindings.get(name)! });
		} else {
			bindings.set(name, line);
		}
	};

	for (let i = 0; i < lines.length; i++) {
		const m = lines[i].match(/^\s*import\s+(type\s+)?(.+?)\s+from\s+['"]([^'"]+)['"]/);
		if (!m) continue;

		const norm = lines[i].trim().replace(/;?\s*$/, "");
		if (seen.has(norm)) {
			issues.push({ file: rel, line: i + 1, kind: "exact-dup", text: norm, first: seen.get(norm)! });
		} else {
			seen.set(norm, i + 1);
		}

		const clause = m[2].trim();
		if (clause.startsWith("{")) {
			const names = clause
				.replace(/^\{|\}$/g, "")
				.split(",")
				.map((s) => s.trim().replace(/^type\s+/, "").split(/\s+as\s+/).pop()!.trim())
				.filter(Boolean);
			for (const n of names) claim(n, i + 1);
		} else {
			// default and namespace imports (incl. `* as ns`)
			const local = clause.split(/\s+as\s+/).pop()!.trim();
			if (local) claim(local, i + 1);
		}
	}
	return issues;
}

const files = roots.flatMap(walk);
const issues = files.flatMap(scanFile);

describe("import hygiene (duplicate-import merge gate)", () => {
	it("scans the web source tree and workspace packages", () => {
		expect(files.length).toBeGreaterThan(200);
		expect(roots.some((r) => r.includes("packages"))).toBe(true);
	});

	it("has no exact-duplicate import lines or redeclared bindings", () => {
		const detail = issues
			.map((x) => `${x.file}:${x.line} ${x.kind} '${x.text.slice(0, 80)}' (first ${x.first})`)
			.join("\n");
		expect(issues, detail).toEqual([]);
	});
});
