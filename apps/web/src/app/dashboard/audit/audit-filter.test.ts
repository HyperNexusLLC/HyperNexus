import { describe, expect, it } from "vitest";
import { filterAuditLogs } from "./audit-filter";

const logs = [
	{ id: "1", action: "memory.store", agentId: "kernel", level: "info", details: "stored fact" },
	{ id: "2", action: "auth.denied", agentId: "dashboard", level: "warn", details: { reason: "bad token" } },
	{ id: "3", action: "kernel.swap", agentId: "watchdog", level: "error", details: null },
];

describe("filterAuditLogs", () => {
	it("returns the full list for an empty or whitespace query", () => {
		expect(filterAuditLogs(logs, "")).toEqual(logs);
		expect(filterAuditLogs(logs, "   ")).toEqual(logs);
	});

	it("matches action, agent, and level case-insensitively", () => {
		expect(filterAuditLogs(logs, "MEMORY")).toEqual([logs[0]]);
		expect(filterAuditLogs(logs, "watchdog")).toEqual([logs[2]]);
		expect(filterAuditLogs(logs, "warn")).toEqual([logs[1]]);
	});

	it("matches details as text or JSON", () => {
		expect(filterAuditLogs(logs, "stored")).toEqual([logs[0]]);
		expect(filterAuditLogs(logs, "bad token")).toEqual([logs[1]]);
	});

	it("returns an empty list when nothing matches", () => {
		expect(filterAuditLogs(logs, "nonexistent")).toEqual([]);
	});
});
