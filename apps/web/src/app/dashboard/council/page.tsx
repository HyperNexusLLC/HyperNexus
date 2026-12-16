"use client";

import { useState, useEffect } from "react";
import { PageHeader } from "@/components/PageHeader";
import { PageStatusBanner } from "@/components/PageStatusBanner";
import { Button, Input, Badge } from "@hypernexus/ui";
import { DebateVisualizer } from "@/components/council/DebateVisualizer";
import { trpc } from "@/utils/trpc";
import { Gavel, Loader2, MessageSquare } from "lucide-react";
import {
	normalizeCouncilSessions,
	type CouncilSessionRow,
} from "../swarm/council-page-normalizers";

// Standalone Council screen. Until now /dashboard/council was a deep-link
// alias into the Swarm page's council tab; this page renders that same tab
// (same queries, same normalizers, same DebateVisualizer) as its own screen
// so the route is a real destination instead of a redirect.
export default function CouncilPage() {
	const [councilSessions, setCouncilSessions] = useState<CouncilSessionRow[]>(
		[],
	);
	const [selectedCouncilSession, setSelectedCouncilSession] =
		useState<CouncilSessionRow | null>(null);
	const [newCouncilTopic, setNewCouncilTopic] = useState("");

	const councilListQuery = trpc.council.listSessions.useQuery(undefined, {
		refetchInterval: 5000,
	});
	const runCouncilMutation = trpc.council.runSession.useMutation();

	useEffect(() => {
		if (councilListQuery.data) {
			const data = normalizeCouncilSessions(councilListQuery.data);
			setCouncilSessions(data);
			if (!selectedCouncilSession && data.length > 0) {
				setSelectedCouncilSession(data[0]);
			}
			if (selectedCouncilSession) {
				const updated = data.find((s) => s.id === selectedCouncilSession.id);
				if (updated) setSelectedCouncilSession(updated);
			}
		}
	}, [councilListQuery.data, selectedCouncilSession]);

	const handleCreateCouncilSession = async () => {
		if (!newCouncilTopic) return;
		try {
			await runCouncilMutation.mutateAsync({ proposal: newCouncilTopic });
			setNewCouncilTopic("");
			councilListQuery.refetch();
		} catch (e) {
			console.error("Failed to start session:", e);
		}
	};

	return (
		<div className="flex flex-col min-h-full bg-slate-950 text-slate-100 p-6 space-y-6">
			<PageHeader
				title="Council Debates"
				description="Multi-model consensus debates: convene a session, follow each agent's opinions and votes, and watch the council reach a conclusion."
			/>
			<PageStatusBanner
				status="experimental"
				message="Council debates run live on the local TormentNexus mesh; sessions below are read from the kernel's council router."
			/>

			{councilListQuery.isError && (
				<div
					className="text-sm text-red-400 border border-red-900/50 bg-red-950/30 rounded-lg p-3"
					role="alert"
				>
					Council sessions could not be loaded from the kernel. The list
					keeps retrying automatically every 5 seconds.
				</div>
			)}

			<div className="space-y-6">
				<div className="flex justify-between items-center border-b border-slate-800 pb-4">
					<h3 className="text-lg font-bold flex items-center gap-2">
						<Gavel className="h-5 w-5 text-indigo-400" />
						Consensus Debate Loop
					</h3>
					<div className="flex gap-2">
						<Input
							placeholder="Propose a topic for debate..."
							value={newCouncilTopic}
							onChange={(e) => setNewCouncilTopic(e.target.value)}
							onKeyDown={(e) =>
								e.key === "Enter" && handleCreateCouncilSession()
							}
							className="w-80 bg-slate-950 border-slate-800"
							aria-label="Topic for a new council debate session"
							title="Type a proposal and convene a session — the council's agents will debate it in rounds and vote."
						/>
						<Button
							onClick={handleCreateCouncilSession}
							disabled={!newCouncilTopic || runCouncilMutation.isPending}
							className="bg-indigo-600 hover:bg-indigo-700"
							title="Start a new council debate session on the proposed topic"
						>
							{runCouncilMutation.isPending
								? "Convening..."
								: "Convene Session"}
						</Button>
					</div>
				</div>

				<div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
					<div className="space-y-4">
						<h4 className="text-xs font-semibold text-slate-500 uppercase tracking-wider">
							Active & Recent
						</h4>
						{councilListQuery.isPending ? (
							<div className="flex justify-center p-8">
								<Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
							</div>
						) : councilSessions.length === 0 ? (
							<div className="text-center p-8 border border-dashed border-slate-800 rounded-lg">
								<p className="text-muted-foreground">No sessions found.</p>
								<p className="text-xs text-slate-600 mt-2">
									Convene the first session by proposing a topic above.
								</p>
							</div>
						) : (
							<div className="space-y-2">
								{councilSessions.map((session) => (
									<div
										key={session.id}
										onClick={() => setSelectedCouncilSession(session)}
										className={`p-4 rounded-lg border cursor-pointer transition-colors ${
											selectedCouncilSession?.id === session.id
												? "bg-indigo-500/10 border-indigo-500/50"
												: "bg-slate-900 hover:bg-slate-800 border-slate-800"
										}`}
									>
										<div className="flex justify-between items-start mb-2">
											<Badge
												variant={
													session.status === "active"
														? "default"
														: "secondary"
												}
												className={
													session.status === "active"
														? "bg-green-500/20 text-green-400 hover:bg-green-500/30"
														: ""
												}
											>
												{session.status}
											</Badge>
											<span className="text-xs text-muted-foreground">
												{new Date(session.createdAt).toLocaleTimeString()}
											</span>
										</div>
										<h4 className="font-medium text-sm line-clamp-2 mb-2">
											{session.topic}
										</h4>
										<div className="flex items-center gap-2 text-xs text-muted-foreground">
											<MessageSquare className="h-3 w-3" />
											<span>{session.opinions.length} Opinions</span>
										</div>
									</div>
								))}
							</div>
						)}
					</div>

					<div className="lg:col-span-2">
						{selectedCouncilSession ? (
							<DebateVisualizer
								topic={selectedCouncilSession.topic}
								transcripts={selectedCouncilSession.opinions.map((o) => ({
									speaker: o.agentId,
									text: o.content,
									round: o.round,
									vote: undefined,
								}))}
								config={{
									rounds: selectedCouncilSession.round,
									status: selectedCouncilSession.status,
									result:
										selectedCouncilSession.status === "concluded"
											? "Session Concluded"
											: undefined,
								}}
							/>
						) : (
							<div className="h-[400px] border border-dashed border-slate-800 rounded-lg flex items-center justify-center text-muted-foreground">
								Select a session to view details
							</div>
						)}
					</div>
				</div>
			</div>
		</div>
	);
}
