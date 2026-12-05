"use client";

import React, { useState } from "react";
import {
	Card,
	CardContent,
	CardHeader,
	CardTitle,
	CardDescription,
} from "@hypernexus/ui";
import { Input } from "@hypernexus/ui";
import { Button } from "@hypernexus/ui";
import { Badge } from "@hypernexus/ui";
} from "@tormentnexus/ui";
import { Input } from "@tormentnexus/ui";
import { Button } from "@tormentnexus/ui";
import { Badge } from "@tormentnexus/ui";
import {
	Hammer,
	BookOpen,
	Terminal,
	CheckCircle2,
	Loader2,
} from "lucide-react";
import { filterSkills } from "./skills-filter";

interface SkillListItem {
	id: string;
	name: string;
	description: string;
	content: string;
	path: string;
}

interface LoadedSkill {
	id: string;
	loadedAt?: string;
	useCount?: number;
	autoLoaded?: boolean;
}

function normalizeLoaded(value: unknown): LoadedSkill[] {
	if (!Array.isArray(value)) return [];
	return value.filter((item): item is LoadedSkill => {
		if (!item || typeof item !== "object") return false;
		return typeof (item as LoadedSkill).id === "string";
function normalizeSkills(value: unknown): SkillListItem[] {
	if (!Array.isArray(value)) return [];

	return value.filter((item): item is SkillListItem => {
		if (!item || typeof item !== "object") return false;
		const skill = item as Partial<SkillListItem>;
		return (
			typeof skill.id === "string" &&
			typeof skill.name === "string" &&
			typeof skill.description === "string" &&
			typeof skill.content === "string" &&
			typeof skill.path === "string"
		);
	});
}

export default function SkillsPage() {
	const [topic, setTopic] = useState("");
	const [logs, setLogs] = useState<string[]>([]);
	const [status, setStatus] = useState<
		"idle" | "assimilating" | "success" | "error"
	>("idle");
	const [loaded, setLoaded] = useState<LoadedSkill[]>([]);
	const [busyId, setBusyId] = useState<string | null>(null);
	const [skillFilter, setSkillFilter] = useState("");
	const [skillList, setSkillList] = useState<SkillListItem[]>([]);
	const [listError, setListError] = useState(false);
	const filteredSkills = filterSkills(skillList, skillFilter);

	// Goal-ranked progressive disclosure (kernel /api/skills/disclose): the
	// model sees the 3-5 skills that matter for its goal instead of the whole
	// corpus — "skills as a curated portfolio". Honest states: idle hint,
	// error banner, and an empty result that surfaces the kernel's gap note.
	const [discloseGoal, setDiscloseGoal] = useState("");
	const [discloseBusy, setDiscloseBusy] = useState(false);
	const [discloseError, setDiscloseError] = useState<string | null>(null);
	const [discloseData, setDiscloseData] = useState<null | {
		candidates: Array<{
			id: string;
			name: string;
			folder?: string;
			description?: string;
			score: number;
			reasons: string[];
		}>;
		workingSet: string[];
		note?: string;
		matched: number;
		total: number;
	}>(null);

	const runDisclosure = async () => {
		const goal = discloseGoal.trim();
		if (!goal) return;
		setDiscloseBusy(true);
		setDiscloseError(null);
		try {
			const res = await fetch(
				`/api/go/api/skills/disclose?goal=${encodeURIComponent(goal)}&k=5`,
			);
			const body = await res.json();
			if (!res.ok || body?.success === false) {
				throw new Error(body?.error ?? `HTTP ${res.status}`);
			}
			setDiscloseData(body?.data ?? null);
		} catch (e) {
			setDiscloseError(String((e as Error)?.message || e));
			setDiscloseData(null);
		} finally {
			setDiscloseBusy(false);
		}
	};

	// List existing skills. The kernel's tRPC skills.list procedure is not
	// supported natively (it errors -32601), so use the REST summary
	// endpoint the working-set panel already relies on; it serves the
	// local skill folders (id, name, folder).
	const refreshSkills = React.useCallback(async () => {
		try {
			const res = await fetch("/api/go/api/skills/summary");
			if (!res.ok) throw new Error(String(res.status));
			const body = await res.json();
			const items = (body?.data ?? body?.skills ?? []) as Array<{
				id: string;
				name?: string;
				folder?: string;
			}>;
			setSkillList(
				items
					.filter((s) => s && typeof s.id === "string")
					.map((s) => ({
						id: s.id,
						name: s.name ?? s.id,
						description: s.folder ? `Skill folder: ${s.folder}` : "",
						content: "",
						path: s.folder ?? s.id,
					})),
			);
			setListError(false);
		} catch {
			setListError(true);
		}
	}, []);

	React.useEffect(() => {
		void refreshSkills();
	}, [refreshSkills]);

	const refreshLoaded = React.useCallback(async () => {
		try {
			const res = await fetch("/api/go/api/skills/list-loaded");
			const body = await res.json();
			setLoaded(
				normalizeLoaded(body?.skills ?? body?.data?.skills ?? body?.data),
			);
		} catch {
			setLoaded([]);
		}
	}, []);

	React.useEffect(() => {
		void refreshLoaded();
	}, [refreshLoaded]);

	const toggleLoaded = async (id: string, shouldLoad: boolean) => {
		setBusyId(id);
		try {
			const path = shouldLoad ? "load" : "unload";
			await fetch(`/api/go/api/skills/${path}?id=${encodeURIComponent(id)}`, {
				method: shouldLoad ? "POST" : "GET",
			});
			await refreshLoaded();
		} finally {
			setBusyId(null);
		}
	};

	// Assimilate via the REST endpoint; the tRPC skills.assimilate
	// procedure is not supported natively. The kernel currently answers
	// 503 when its upstream skill service is unavailable — surface that
	// truthfully instead of a generic RPC error.
	const handleAssimilate = async (e: React.FormEvent) => {
		e.preventDefault();
		if (!topic.trim() || status === "assimilating") return;
		setStatus("assimilating");
		setLogs([
			"Initiating assimilation protocol...",
			" contacting Deep Research...",
		]);
		try {
			const res = await fetch("/api/go/api/skills/assimilate", {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify({ topic: topic.trim() }),
			});
			const body = await res.json().catch(() => null);
			const data = body?.data ?? body;
			if (res.ok && data?.success !== false) {
	const assimilateMutation = trpc.skills.assimilate.useMutation({
		onMutate: () => {
			setStatus("assimilating");
			setLogs([
				"Initiating assimilation protocol...",
				" contacting Deep Research...",
			]);
		},
		onSuccess: (data) => {
			if (data.success) {
				setStatus("success");
				setLogs((prev) => [
					...prev,
					...((data?.logs as string[] | undefined) ?? []),
					`Successfully assimilated: ${data?.toolName ?? topic.trim()}`,
				]);
				await refreshSkills();
			} else {
				setStatus("error");
				setLogs((prev) => [
					...prev,
					`Assimilate unavailable: kernel returned ${res.status} (upstream skill service unavailable).`,
				]);
			}
		} catch (err) {
			setStatus("error");
			setLogs((prev) => [
				...prev,
				`Assimilate unavailable: ${err instanceof Error ? err.message : String(err)}`,
			]);
		}
	};

	return (
		<div className="container mx-auto p-6 space-y-6">
			<div className="flex justify-between items-center">
				<div>
					<h1 className="text-3xl font-bold tracking-tight">
						Skill Acquisition
					</h1>
					<p className="text-muted-foreground">
						Teach the agent new capabilities by pointing it to documentation.
					</p>
				</div>
			</div>

			{/* Goal-ranked disclosure — the progressive-skills surface */}
			<Card
				data-testid="skills-disclosure"
				title="Progressive skill disclosure: rank the corpus against a goal and disclose only the top matches, with reasons. Deterministic BM25-lite — no LLM in the loop."
			>
				<CardHeader>
					<CardTitle className="flex items-center gap-2">
						<Terminal className="h-5 w-5" /> Goal-ranked disclosure
					</CardTitle>
					<CardDescription>
						What are you trying to do? The top skills for that goal are revealed
						— not the whole corpus.
					</CardDescription>
				</CardHeader>
				<CardContent className="space-y-4">
					<div className="flex gap-2">
						<Input
							placeholder="e.g. store a fact to memory and check kernel health"
							value={discloseGoal}
							onChange={(e) => setDiscloseGoal(e.target.value)}
							onKeyDown={(e) => {
								if (e.key === "Enter") void runDisclosure();
							}}
							title="Describe the goal in natural language — tokens are scored against skill names, descriptions and content heads"
						/>
						<Button
							onClick={() => void runDisclosure()}
							disabled={discloseBusy || !discloseGoal.trim()}
							title="Reveal the top-5 skills for this goal"
						>
							{discloseBusy ? (
								<Loader2 className="h-4 w-4 animate-spin" />
							) : (
								"Reveal top skills"
							)}
						</Button>
					</div>

					{discloseError ? (
						<p
							className="text-sm text-red-500"
							title="The kernel rejected or failed the disclosure request — errors are errors, never empty success."
						>
							Disclosure failed: {discloseError}
						</p>
					) : discloseData ? (
						<div className="space-y-2" data-testid="skills-disclosure-results">
							<p className="text-xs text-muted-foreground">
								{discloseData.matched} of {discloseData.total} skills matched
								this goal.
							</p>
							{discloseData.candidates.length === 0 ? (
								<p
									className="text-sm text-amber-600"
									title="A truthful empty: the corpus has no skill for this goal yet."
								>
									{discloseData.note || "no skill matched this goal"}
								</p>
							) : (
								<div className="space-y-1.5">
									{discloseData.candidates.map((c) => (
										<div
											key={c.id}
											className="rounded-md border p-2 text-sm"
											title={c.reasons.join("; ")}
										>
											<div className="flex items-center gap-2">
												<Badge variant="outline">{c.score.toFixed(1)}</Badge>
												<span className="font-medium">{c.name || c.id}</span>
												{c.folder ? (
													<span className="text-xs text-muted-foreground">
														{c.folder}
													</span>
												) : null}
											</div>
											{c.description ? (
												<div className="text-xs text-muted-foreground mt-1">
													{c.description}
												</div>
											) : null}
											<div className="text-[10px] text-muted-foreground mt-1">
												{c.reasons.slice(0, 3).join(" · ")}
											</div>
										</div>
									))}
								</div>
							)}
							{discloseData.workingSet.length > 0 ? (
								<div
									className="flex flex-wrap gap-1 pt-1"
									title="Recently relevant skills (30-minute window) — recency nudges ties but never manufactures relevance."
								>
									<span className="text-[10px] text-muted-foreground mr-1">
										working set:
									</span>
									{discloseData.workingSet.map((id) => (
										<Badge key={id} variant="secondary" className="text-[10px]">
											{id}
										</Badge>
									))}
								</div>
							) : null}
						</div>
					) : (
						<p
							className="text-sm text-muted-foreground"
							title="Idle until you describe a goal."
						>
							Describe a goal above to see the skills that matter for it.
						</p>
					)}
				</CardContent>
			</Card>

			<div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
				{/* Acquisition Panel */}
				<Card className="border-blue-900/50 bg-blue-950/10">
					<CardHeader>
						<CardTitle className="flex items-center gap-2">
							<BookOpen className="w-5 h-5 text-blue-400" /> New Skill
						</CardTitle>
						<CardDescription>
							Enter a topic or tool name (e.g., "Stripe API", "cowsay CLI")
						</CardDescription>
					</CardHeader>
					<CardContent className="space-y-4">
						<form onSubmit={handleAssimilate} className="flex gap-2">
							<Input
								placeholder="What should I learn?"
								value={topic}
								onChange={(e) => setTopic(e.target.value)}
								disabled={status === "assimilating"}
							/>
							<Button type="submit" disabled={status === "assimilating"}>
								{status === "assimilating" ? (
									<Loader2 className="w-4 h-4 animate-spin" />
								) : (
									<Hammer className="w-4 h-4" />
								)}
								<span className="ml-2">Assimilate</span>
							</Button>
						</form>

						{/* Logs Console */}
						<div className="bg-black/80 rounded-md border border-zinc-800 p-4 font-mono text-sm h-[300px] flex flex-col">
							<div className="flex items-center gap-2 border-b border-zinc-800 pb-2 mb-2 text-zinc-400">
								<Terminal className="w-4 h-4" /> Assimilation Log
							</div>
							<div className="flex-1 overflow-y-auto">
								{logs.map((log, i) => (
									<div key={i} className="mb-1 text-zinc-300">
										<span className="text-zinc-600 mr-2">{">"}</span>
										{log}
									</div>
								))}
								{status === "assimilating" && (
									<div className="animate-pulse text-blue-400">
										Processing...
									</div>
								)}
							</div>
						</div>
					</CardContent>
				</Card>

				{/* Library Panel */}
				<Card>
					<CardHeader>
						<CardTitle className="flex items-center gap-2">
							<CheckCircle2 className="w-5 h-5 text-green-400" /> Skill Library
						</CardTitle>
						<CardDescription>Available capabilities</CardDescription>
					</CardHeader>
					<CardContent>
						<div className="mb-3 space-y-1">
							<label
								htmlFor="skill-library-filter"
								className="text-xs font-medium text-zinc-300"
								title="Filter the Skill Library by name, description, or id without reloading from the kernel"
							>
								Filter skills
							</label>
							<Input
								id="skill-library-filter"
								data-testid="skill-library-filter"
								aria-label="Filter skills by name, description, or id"
								title="Type to narrow the Skill Library list. Clearing the filter restores the full list."
								placeholder="Filter by name, description, or id…"
								value={skillFilter}
								onChange={(e) => setSkillFilter(e.target.value)}
							/>
							<p className="text-xs text-muted-foreground" aria-live="polite">
								Showing {filteredSkills.length} of {skillList.length} skills
							</p>
						</div>
						<div className="h-[400px] overflow-y-auto">
							{listError && (
								<p className="text-muted-foreground italic">
									Skill registry unavailable (kernel unreachable).
								</p>
							)}
							{!listError && skillList.length === 0 && (
								<p className="text-muted-foreground italic">
									No custom skills loaded.
								</p>
							)}
							{skillList.length > 0 && filteredSkills.length === 0 && (
								<p className="text-muted-foreground italic">
									No skills match &ldquo;{skillFilter.trim()}&rdquo;.
								</p>
							)}
							<div className="grid grid-cols-1 gap-2">
								{filteredSkills.map((skill, i) => {
									const isLoaded = loaded.some((s) => s.id === skill.id);
									return (
										<div
											key={i}
											className="flex items-center justify-between p-3 rounded-md border border-zinc-800 bg-zinc-900/50"
										>
											<div className="font-medium">{skill.name}</div>
											<div className="flex items-center gap-2">
												<Badge variant="outline">
													{isLoaded ? "Loaded" : "Active"}
												</Badge>
												<Button
													size="sm"
													variant="outline"
													disabled={busyId === skill.id}
													onClick={() => void toggleLoaded(skill.id, !isLoaded)}
												>
													{isLoaded ? "Unload" : "Load"}
												</Button>
											</div>
										</div>
									);
								})}
								{skillList.map((skill, i) => (
									<div
										key={i}
										className="flex items-center justify-between p-3 rounded-md border border-zinc-800 bg-zinc-900/50"
									>
										<div className="font-medium">{skill.name}</div>
										<Badge variant="outline">Active</Badge>
									</div>
								))}
							</div>
						</div>
					</CardContent>
				</Card>
			</div>

			{/* Working Set */}
			<Card>
				<CardHeader>
					<CardTitle className="flex items-center gap-2">
						<CheckCircle2 className="w-5 h-5 text-amber-400" /> Working Set
					</CardTitle>
					<CardDescription>
						Currently loaded skills ({loaded.length}) — unload to free context
					</CardDescription>
				</CardHeader>
				<CardContent>
					{loaded.length === 0 ? (
						<p className="text-muted-foreground italic">
							No skills in the working set.
						</p>
					) : (
						<div className="grid grid-cols-1 md:grid-cols-2 gap-2">
							{loaded.map((skill) => (
								<div
									key={skill.id}
									className="flex items-center justify-between p-3 rounded-md border border-amber-900/40 bg-amber-950/10"
								>
									<div>
										<div className="font-medium">{skill.id}</div>
										<div className="text-xs text-muted-foreground">
											{skill.useCount ?? 0} uses
											{skill.autoLoaded ? " · auto" : ""}
										</div>
									</div>
									<Button
										size="sm"
										variant="outline"
										disabled={busyId === skill.id}
										onClick={() => void toggleLoaded(skill.id, false)}
									>
										Unload
									</Button>
								</div>
							))}
						</div>
					)}
				</CardContent>
			</Card>
		</div>
	);
}
