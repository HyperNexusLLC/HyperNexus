"use client";

import { PageHeader } from "@/components/PageHeader";
import { PageStatusBanner } from "@/components/PageStatusBanner";
import { Card, CardContent, CardHeader, CardTitle, Badge } from "@hypernexus/ui";
import { Shield as ShieldIcon } from "lucide-react";
import { trpc } from "@/utils/trpc";
import {
	normalizeDirectorAutonomyLevel,
	normalizeDirectorPlan,
} from "../swarm/director-page-normalizers";

// Standalone Director screen. Until now /dashboard/director was a deep-link
// alias into the Swarm page's director tab; this page renders that same tab
// (same queries, same normalizers) as its own screen so the route is a real
// destination instead of a redirect.
export default function DirectorPage() {
	const directorConfigQuery = trpc.directorConfig.get.useQuery();
	const directorTaskStatusQuery = trpc.getTaskStatus.useQuery({});
	const directorAutonomyQuery = trpc.autonomy.getLevel.useQuery();

	const directorPlan = normalizeDirectorPlan(
		directorConfigQuery.data,
		directorTaskStatusQuery.data,
	);
	const normalizedAutonomyLevel = normalizeDirectorAutonomyLevel(
		directorAutonomyQuery.data,
	);

	const hasError =
		directorConfigQuery.isError ||
		directorTaskStatusQuery.isError ||
		directorAutonomyQuery.isError;

	return (
		<div className="flex flex-col min-h-full bg-slate-950 text-slate-100 p-6 space-y-6">
			<PageHeader
				title="Director Office"
				description="The Director's current strategic goal, live plan steps, and the autonomy level it is operating under."
			/>
			<PageStatusBanner
				status="experimental"
				message="Director state is read live from the kernel's director and autonomy routers."
			/>

			{hasError && (
				<div
					className="text-sm text-red-400 border border-red-900/50 bg-red-950/30 rounded-lg p-3"
					role="alert"
				>
					Some Director state could not be loaded from the kernel. The
					panels below show the last known or default values.
				</div>
			)}

			<div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
				<Card className="lg:col-span-2 border-amber-500/20 bg-amber-950/5">
					<CardHeader>
						<CardTitle className="flex items-center justify-between">
							<span>Current Strategic Goal</span>
							<Badge
								variant="outline"
								className={`border-amber-500 ${directorPlan.status === "IN_PROGRESS" ? "text-amber-500 animate-pulse" : "text-muted-foreground"}`}
							>
								{directorPlan.status}
							</Badge>
						</CardTitle>
					</CardHeader>
					<CardContent>
						<div className="text-xl font-medium mb-6 p-4 bg-background/50 rounded border border-slate-800">
							"{directorPlan.goal}"
						</div>
						<div className="relative border-l-2 border-muted ml-4 space-y-8 pl-8 py-2">
							{directorPlan.steps.length > 0 ? (
								directorPlan.steps.map((step) => (
									<div key={step.id} className="relative">
										<div
											className={`absolute -left-[41px] h-4 w-4 rounded-full border-2 ${
												step.status === "DONE"
													? "bg-green-500 border-green-500"
													: step.status === "RUNNING"
														? "bg-amber-500 border-amber-500 animate-ping"
														: "bg-background border-muted"
											}`}
										/>
										<div className="flex flex-col gap-1">
											<div className="font-mono text-sm text-muted-foreground uppercase">
												{step.action}
											</div>
											<div className="font-medium">{step.result}</div>
										</div>
									</div>
								))
							) : (
								<div className="text-muted-foreground italic">
									No active strategic tasks.
								</div>
							)}
						</div>
					</CardContent>
				</Card>

				<div className="space-y-6">
					<Card className="border-slate-800 bg-slate-900">
						<CardHeader>
							<CardTitle className="text-sm uppercase text-muted-foreground">
								Autonomy Level
							</CardTitle>
						</CardHeader>
						<CardContent>
							<div
								className={`flex items-center gap-2 ${normalizedAutonomyLevel === "high" ? "text-green-400" : "text-yellow-400"}`}
							>
								<ShieldIcon className="h-5 w-5" />
								<span className="font-bold uppercase">
									{normalizedAutonomyLevel}
								</span>
							</div>
							<p className="text-xs text-muted-foreground mt-2">
								The Director is authorized to recruit squads and perform
								deep research without explicit approval.
							</p>
						</CardContent>
					</Card>
				</div>
			</div>
		</div>
	);
}
