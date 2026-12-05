import { describe, expect, it } from "vitest";

import {
	observatoryMetrics,
	parseObservatorySnapshot,
	peekAddress,
	stopStatusLabel,
	type ObservatorySession,
} from "./session-observatory-panel";

describe("session observatory panel helpers", () => {
	it("parses a kernel snapshot and keeps honest defaults", () => {
		const snapshot = parseObservatorySnapshot({
			success: true,
			data: {
				machine: "box-a",
				platform: "windows/amd64",
				local: [
					{ id: "s1", source: "local-supervisor", machine: "box-a", platform: "windows/amd64" },
				],
				peers: [
					{ name: "peer-b", reachable: true, checkedAt: 1 },
				],
			},
		});
		expect(snapshot).not.toBeNull();
		expect(snapshot?.machine).toBe("box-a");
		expect(snapshot?.local).toHaveLength(1);
		expect(snapshot?.peers).toHaveLength(1);
	});

	it("returns null for unparseable payloads instead of fake-empty snapshots", () => {
		expect(parseObservatorySnapshot(null)).toBeNull();
		expect(parseObservatorySnapshot({})).toBeNull();
		expect(parseObservatorySnapshot({ data: "nope" })).toBeNull();
	});

	it("counts each population separately", () => {
		const metrics = observatoryMetrics({
			machine: "box-a",
			platform: "linux/amd64",
			local: [
				{ id: "a", source: "local-supervisor", machine: "box-a", platform: "linux/amd64" },
				{ id: "b", source: "local-supervisor", machine: "box-a", platform: "linux/amd64" },
				{ id: "c", source: "session-bus", machine: "box-a", platform: "linux/amd64" },
			],
			peers: [
				{ name: "p1", reachable: true, checkedAt: 1 },
				{ name: "p2", reachable: false, error: "timeout", checkedAt: 1 },
			],
		});
		expect(metrics.localSessions).toBe(2);
		expect(metrics.busWorkers).toBe(1);
		expect(metrics.peersReachable).toBe(1);
		expect(metrics.peersTotal).toBe(2);
	});

	it("never blurs stopped vs requested stop outcomes", () => {
		expect(stopStatusLabel({ status: "stopped" })).toBe("Stopped");
		expect(stopStatusLabel({ status: "requested" })).toContain(
			"Stop requested",
		);
		expect(stopStatusLabel({})).toBe("Unknown outcome");
		expect(stopStatusLabel(undefined)).toBe("Unknown outcome");
	});

	it("addresses peer sessions with federation id@peer addressing", () => {
		const peerSession: ObservatorySession = {
			id: "s9",
			source: "peer",
			machine: "peer-host-1",
			platform: "linux/amd64",
			peer: "peer-test",
		};
		const localSession: ObservatorySession = {
			id: "s10",
			source: "local-supervisor",
			machine: "box-a",
			platform: "windows/amd64",
		};
		expect(peekAddress(peerSession)).toBe("s9@peer-test");
		expect(peekAddress(peerSession, "other-peer")).toBe("s9@other-peer");
		expect(peekAddress(localSession)).toBe("s10");
	});
});
