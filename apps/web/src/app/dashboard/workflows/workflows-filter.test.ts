import { describe, expect, it } from "vitest";
import { filterWorkflows } from "./workflows-filter";

const workflows = [
	{ id: "recall-verify", name: "Recall Verify Chain" },
	{ id: "deploy-kernel", name: "Kernel Deploy" },
	{ id: "test-workflow", name: "Test Workflow" },
];

describe("filterWorkflows", () => {
	it("returns the full list for an empty or whitespace query", () => {
		expect(filterWorkflows(workflows, "")).toEqual(workflows);
		expect(filterWorkflows(workflows, "   ")).toEqual(workflows);
	});

	it("matches name and id case-insensitively", () => {
		expect(filterWorkflows(workflows, "KERNEL")).toEqual([workflows[1]]);
		expect(filterWorkflows(workflows, "recall-verify")).toEqual([workflows[0]]);
	});

	it("returns an empty list when nothing matches", () => {
		expect(filterWorkflows(workflows, "nonexistent")).toEqual([]);
	});
});
