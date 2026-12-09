import type { Metadata } from "next";

import { SessionObservatoryPanel } from "../session-observatory-panel";

export const metadata: Metadata = {
	title: "Session Observatory — HyperNexus",
	description:
		"Observe, peek, message, and stop every session across all connected machines and platforms.",
};

// Standalone surface (the session-replay precedent): the observatory lives
// on its own page so it stays independent of the consolidated home view.
export default function SessionObservatoryPage() {
	return (
		<main className="mx-auto max-w-5xl space-y-6 p-6">
			<div>
				<h1
					className="text-2xl font-semibold text-slate-100"
					title="Fleet-wide session watch: local supervisor, session-bus and federation peers unified. Remote stop is a REQUEST (202) — never faked as done."
				>
					Session Observatory
				</h1>
				<p className="text-sm text-slate-400">
					Every session on every connected machine and platform — observe
					across the fleet, peek at history and current state, send messages,
					and stop sessions. Unreachable peers are reported honestly.
				</p>
			</div>
			<SessionObservatoryPanel />
		</main>
	);
}
