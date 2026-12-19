"use client";

import { PageHeader } from "@/components/PageHeader";
import { PageStatusBanner } from "@/components/PageStatusBanner";
import WorkflowsPage from "../workflows/view";

// Standalone Workflow screen. The plural /dashboard/workflows route is
// a deep-link alias into the dashboard home's skills & workflows
// section, and the singular /dashboard/workflow did not exist at all
// (404 on the running dashboard). The workflow surface itself — the
// library, execution list, graph, and start/pause/resume controls over
// /api/workflows* — lives in the workflows folder's view, which the
// home section mounts. This page renders that same view as its own
// screen so the singular route is a real destination.
export default function WorkflowPage() {
	return (
		<div className="flex flex-col min-h-full bg-slate-950 text-slate-100">
			<div className="p-6 pb-0 space-y-6">
				<PageHeader
					title="Workflow"
					description="Workflow library and executions from the kernel's /api/workflows* surface — start, pause, and resume runs, and inspect each workflow's graph."
				/>
				<PageStatusBanner
					status="experimental"
					message="This is the same workflow view the dashboard home's skills & workflows section mounts, as a standalone screen."
				/>
			</div>
			<WorkflowsPage />
		</div>
	);
}
