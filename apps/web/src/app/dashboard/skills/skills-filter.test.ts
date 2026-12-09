import { describe, expect, it } from "vitest";
import { filterSkills } from "./skills-filter";

const skills = [
	{ id: "hypernexus", name: "HyperNexus", description: "Control plane memory and tools" },
	{ id: "hn-search", name: "HN Search", description: "Search kernel memories" },
	{ id: "taste", name: "Taste", description: "Frontend visual design preflight" },
];

describe("filterSkills", () => {
	it("returns the full list for an empty or whitespace query", () => {
		expect(filterSkills(skills, "")).toEqual(skills);
		expect(filterSkills(skills, "   ")).toEqual(skills);
	});

	it("matches name, description, and id case-insensitively", () => {
		expect(filterSkills(skills, "HYPER")).toEqual([skills[0]]);
		expect(filterSkills(skills, "memories")).toEqual([skills[1]]);
		expect(filterSkills(skills, "hn-search")).toEqual([skills[1]]);
	});

	it("returns an empty list when nothing matches", () => {
		expect(filterSkills(skills, "nonexistent")).toEqual([]);
	});
});
