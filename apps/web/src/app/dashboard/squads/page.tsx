"use client";

import { PageHeader } from "@/components/PageHeader";
import { PageStatusBanner } from "@/components/PageStatusBanner";
import { SquadsPanel } from "@hypernexus/ui";

// Standalone Squads screen. Until now /dashboard/squads was a deep-link
// alias into the Swarm page's squads tab; this page renders the same
// SquadsPanel the tab renders (live squad members in parallel Git
// worktrees, with spawn / chat / kill wired to the kernel's squad router)
// as its own screen so the route is a real destination instead of a
// redirect.
export default function SquadsPage() {
	return (
		<div className="flex flex-col min-h-full bg-slate-950 text-slate-100">
			<div className="p-6 pb-0 space-y-6">
				<PageHeader
					title="Squad Worktrees"
					description="Autonomous agents running in parallel Git worktrees — spawn a member, follow its Director's progress, chat with it, or terminate it."
				/>
				<PageStatusBanner
					status="experimental"
					message="Squad members are live kernel-managed worktrees; the panel below reads and controls them through the squad router."
				/>
			</div>
			<SquadsPanel />
		</div>
	);
}
