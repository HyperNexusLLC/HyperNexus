"use client";

import { Button, Card, CardContent, CardHeader, CardTitle } from '@hypernexus/ui';
import {
	Bot,
	CheckCircle2,
	Database,
	ExternalLink,
	Loader2,
	RefreshCw,
	Search,
	XCircle,
} from 'lucide-react';
import { getPortalBadgeClasses } from '../../billing/billing-portal-data';
import { getStatusBadgeClasses } from './ai-tool-directory';
import type { AiToolsData } from './use-ai-tools-data';

/**
 * Presentational panels for the AI Tools dashboard.
 *
 * WHY SPLIT FROM THE VIEW: each card is an independent slice of the same
 * already-normalized data. Keeping them here means a copy change or an extra
 * affordance does not re-open the 600-line god-component, and the panels can
 * be unit-tested / storybook'd without booting every MCP query.
 */

export function DetectionBadge({ item }: { item: { verified?: boolean; installed?: boolean } | null | undefined }) {
	let text = 'missing';
	let tone: 'success' | 'warning' | 'muted' = 'muted';
	if (item?.verified) {
		text = 'verified';
		tone = 'success';
	} else if (item?.installed) {
		text = 'detected';
		tone = 'warning';
	}
	return (
		<span className={`rounded-full border px-2 py-0.5 text-[10px] uppercase tracking-wide ${getStatusBadgeClasses(tone)}`}>
			{text}
		</span>
	);
}

export function ExecutionEnvironmentPanel({ data }: { data: AiToolsData['executionEnvironmentData'] }) {
	return (
		<Card className="bg-zinc-900 border-zinc-800">
			<CardHeader>
				<CardTitle className="text-white">Execution Environment</CardTitle>
			</CardHeader>
			<CardContent className="space-y-4">
				{data ? (
					<>
						<div className="grid grid-cols-1 md:grid-cols-4 gap-3 text-xs text-zinc-300">
							<div className="rounded border border-zinc-800 bg-zinc-950/50 p-3">
								<div className="text-zinc-500 uppercase tracking-wide text-[10px]">Preferred shell</div>
								<div className="mt-2 text-sm text-white">{data.summary.preferredShellLabel ?? 'None verified'}</div>
							</div>
							<div className="rounded border border-zinc-800 bg-zinc-950/50 p-3">
								<div className="text-zinc-500 uppercase tracking-wide text-[10px]">Verified shells</div>
								<div className="mt-2 text-sm text-white">{data.summary.verifiedShellCount}/{data.summary.shellCount}</div>
							</div>
							<div className="rounded border border-zinc-800 bg-zinc-950/50 p-3">
								<div className="text-zinc-500 uppercase tracking-wide text-[10px]">Verified tools</div>
								<div className="mt-2 text-sm text-white">{data.summary.verifiedToolCount}/{data.summary.toolCount}</div>
							</div>
							<div className="rounded border border-zinc-800 bg-zinc-950/50 p-3">
								<div className="text-zinc-500 uppercase tracking-wide text-[10px]">Execution posture</div>
								<div className="mt-2 text-sm text-white">{data.summary.ready ? 'Ready' : 'Partial'}</div>
							</div>
						</div>

						<div className="grid grid-cols-1 xl:grid-cols-2 gap-4">
							<div className="space-y-3">
								<div className="text-[10px] uppercase tracking-wide text-zinc-500">Detected shells</div>
								{data.shells.map((shell: any) => (
									<div key={shell.id} className="rounded-lg border border-zinc-800 bg-zinc-950/50 p-4 space-y-2">
										<div className="flex items-center justify-between gap-3">
											<div>
												<div className="flex items-center gap-2">
													<span className="text-sm font-semibold text-white">{shell.name}</span>
													<DetectionBadge item={shell} />
													{shell.preferred ? (
														<span className="rounded-full border border-cyan-500/30 bg-cyan-500/10 px-2 py-0.5 text-[10px] uppercase tracking-wide text-cyan-300">
															preferred
														</span>
													) : null}
												</div>
												<div className="mt-1 text-xs text-zinc-400 break-all">{shell.resolvedPath ?? 'Not detected'}</div>
											</div>
											<div className="text-xs text-zinc-500 uppercase tracking-wide">{shell.family}</div>
										</div>
										<div className="text-xs text-zinc-300">{shell.version ?? 'Version unavailable'}</div>
									</div>
								))}
							</div>

							<div className="space-y-3">
								<div className="text-[10px] uppercase tracking-wide text-zinc-500">Common local tools</div>
								{data.tools.map((tool: any) => (
									<div key={tool.id} className="rounded-lg border border-zinc-800 bg-zinc-950/50 p-4 space-y-2">
										<div className="flex items-center justify-between gap-3">
											<div>
												<div className="flex items-center gap-2">
													<span className="text-sm font-semibold text-white">{tool.name}</span>
													<DetectionBadge item={tool} />
												</div>
												<div className="mt-1 text-xs text-zinc-400 break-all">{tool.resolvedPath ?? 'Not detected'}</div>
											</div>
											<div className="text-xs text-zinc-500">{tool.version ?? '—'}</div>
										</div>
										<div className="flex flex-wrap gap-2">
											{(Array.isArray(tool?.capabilities) ? tool.capabilities : []).map((capability: string) => (
												<span key={capability} className="rounded-full border border-zinc-700 bg-zinc-900 px-2 py-1 text-[11px] text-zinc-300">
													{capability}
												</span>
											))}
										</div>
									</div>
								))}
							</div>
						</div>
					</>
				) : (
					<div className="rounded border border-dashed border-zinc-800 bg-zinc-950/40 p-6 text-sm text-zinc-500">
						Execution environment details are still loading.
					</div>
				)}
			</CardContent>
		</Card>
	);
}

export function CliHarnessPanel({ cards }: { cards: AiToolsData['cliHarnessCards'] }) {
	return (
		<Card className="bg-zinc-900 border-zinc-800">
			<CardHeader>
				<CardTitle className="text-white">CLI Harness Directory</CardTitle>
			</CardHeader>
			<CardContent className="space-y-3">
				{cards.length === 0 ? (
					<div className="rounded border border-dashed border-zinc-800 bg-zinc-950/40 p-6 text-sm text-zinc-500">
						No CLI harness detections available yet.
					</div>
				) : (
					cards.map((card) => (
						<div key={card.id} className="rounded-lg border border-zinc-800 bg-zinc-950/50 p-4 space-y-3">
							<div className="flex items-start justify-between gap-3">
								<div>
									<div className="flex items-center gap-2">
										<span className="text-sm font-semibold text-white">{card.name}</span>
										<span className={`rounded-full border px-2 py-0.5 text-[10px] uppercase tracking-wide ${getStatusBadgeClasses(card.statusTone)}`}>
											{card.statusLabel}
										</span>
									</div>
									<div className="mt-1 text-xs text-zinc-400 font-mono">{card.command}</div>
								</div>
								<div className="flex gap-2 text-xs">
									<a href={card.homepage} target="_blank" rel="noreferrer" className="text-blue-300 hover:text-blue-200">Homepage</a>
									<a href={card.docsUrl} target="_blank" rel="noreferrer" className="text-zinc-300 hover:text-white">Docs</a>
								</div>
							</div>
							<div className="grid grid-cols-1 md:grid-cols-3 gap-3 text-xs text-zinc-300">
								<div>
									<div className="text-zinc-500 uppercase tracking-wide text-[10px]">Version</div>
									<div className="mt-1 break-all">{card.version ?? 'Not detected'}</div>
								</div>
								<div>
									<div className="text-zinc-500 uppercase tracking-wide text-[10px]">Sessions</div>
									<div className="mt-1">{card.runningSessions} running / {card.activeSessions} total</div>
								</div>
								<div>
									<div className="text-zinc-500 uppercase tracking-wide text-[10px]">Binary</div>
									<div className="mt-1 break-all">{card.resolvedPath ?? card.installHint}</div>
								</div>
							</div>
						</div>
					))
				)}
			</CardContent>
		</Card>
	);
}

export function ProviderDirectoryPanel({ cards }: { cards: AiToolsData['providerDirectoryCards'] }) {
	return (
		<Card className="bg-zinc-900 border-zinc-800">
			<CardHeader>
				<CardTitle className="text-white">Provider Directory</CardTitle>
			</CardHeader>
			<CardContent className="space-y-3">
				{cards.length === 0 ? (
					<div className="rounded border border-dashed border-zinc-800 bg-zinc-950/40 p-6 text-sm text-zinc-500">
						Provider quota data has not been discovered yet.
					</div>
				) : (
					cards.map((card) => (
						<div key={card.provider} className="rounded-lg border border-zinc-800 bg-zinc-950/50 p-4 space-y-3">
							<div className="flex items-start justify-between gap-3">
								<div>
									<div className="flex items-center gap-2">
										<span className="text-sm font-semibold text-white">{card.label}</span>
										<span className={`rounded-full border px-2 py-0.5 text-[10px] uppercase tracking-wide ${getPortalBadgeClasses(card.statusTone)}`}>
											{card.statusLabel}
										</span>
									</div>
									<div className="mt-1 text-xs text-zinc-400">{card.authLabel} • {card.availabilityLabel}</div>
								</div>
								<a href={card.href} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 text-xs text-blue-300 hover:text-blue-200">
									Open portal
									<ExternalLink className="h-3.5 w-3.5" />
								</a>
							</div>
							<div className="grid grid-cols-1 md:grid-cols-2 gap-3 text-xs text-zinc-300">
								<div>
									<div className="text-zinc-500 uppercase tracking-wide text-[10px]">Usage</div>
									<div className="mt-1">{card.usageLabel}</div>
								</div>
								<div>
									<div className="text-zinc-500 uppercase tracking-wide text-[10px]">Reset</div>
									<div className="mt-1 break-all">{card.resetLabel}</div>
								</div>
							</div>
						</div>
					))
				)}
			</CardContent>
		</Card>
	);
}

export function ToolSearchPanel({
	query,
	setQuery,
}: {
	query: string;
	setQuery: (value: string) => void;
}) {
	return (
		<Card className="bg-zinc-900 border-zinc-800">
			<CardHeader>
				<CardTitle className="text-white">Search Tool Inventory</CardTitle>
			</CardHeader>
			<CardContent>
				<div className="relative">
					<Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-zinc-500" />
					<input
						value={query}
						onChange={(e) => setQuery(e.target.value)}
						placeholder="Filter by tool name, description, or server"
						className="w-full bg-zinc-950 border border-zinc-800 rounded-md p-2.5 pl-9 text-sm text-white focus:ring-1 focus:ring-blue-500 outline-none"
					/>
				</div>
			</CardContent>
		</Card>
	);
}

export function ToolListPanel({
	tools,
	loading,
}: {
	tools: any[];
	loading: boolean;
}) {
	return (
		<Card className="bg-zinc-900 border-zinc-800">
			<CardHeader>
				<CardTitle className="text-white">Tool List ({tools.length})</CardTitle>
			</CardHeader>
			<CardContent>
				{loading && (
					<div className="flex items-center justify-center p-12 text-zinc-500 gap-2">
						<Loader2 className="h-5 w-5 animate-spin" />
						Loading AI tools dashboard...
					</div>
				)}
				{!loading && tools.length === 0 && (
					<div className="text-center p-10 text-zinc-500 border border-zinc-800 border-dashed rounded-lg bg-zinc-950/40">
						<Bot className="h-10 w-10 mx-auto mb-3 opacity-40" />
						<p className="text-sm">No tools match your filter.</p>
					</div>
				)}
				{!loading && tools.length > 0 && (
					<div className="space-y-2">
						{tools.map((tool: any, idx: number) => (
							<div
								key={tool.uuid ? `${tool.uuid}-${idx}` : `${tool.name}-${tool.server}-${idx}`}
								className="rounded-md border border-zinc-800 bg-zinc-950/60 p-3 flex items-start justify-between gap-3"
							>
								<div className="min-w-0">
									<div className="text-sm font-mono text-blue-300 truncate">{tool.name}</div>
									<div className="text-xs text-zinc-400 mt-1 line-clamp-2">{tool.description || 'No description'}</div>
								</div>
								<div className="text-[10px] px-2 py-0.5 rounded border border-zinc-700 text-zinc-400 bg-zinc-900 whitespace-nowrap">
									{tool.server || 'unknown-server'}
								</div>
							</div>
						))}
					</div>
				)}
			</CardContent>
		</Card>
	);
}

export function MetadataCachePanel({
	servers,
	reloadMetadataMutation,
	clearMetadataCacheMutation,
}: {
	servers: any[];
	reloadMetadataMutation: any;
	clearMetadataCacheMutation: any;
}) {
	return (
		<Card className="bg-zinc-900 border-zinc-800">
			<CardHeader>
				<CardTitle className="text-white">MCP metadata cache</CardTitle>
			</CardHeader>
			<CardContent className="space-y-3">
				{servers.length === 0 ? (
					<div className="rounded border border-dashed border-zinc-800 bg-zinc-950/40 p-6 text-sm text-zinc-500">
						No MCP servers are available yet.
					</div>
				) : (
					servers.map((server: any) => {
						const metadata = server?._meta;
						const pending = reloadMetadataMutation.isPending && reloadMetadataMutation.variables?.uuid === server.uuid;

						return (
							<div key={server.uuid} className="rounded border border-zinc-800 bg-zinc-950/50 p-3">
								<div className="flex flex-col gap-3 lg:flex-row lg:items-start lg:justify-between">
									<div className="min-w-0">
										<div className="flex items-center gap-2 text-white">
											<Database className="h-4 w-4 text-cyan-400" />
											<span className="font-medium">{server.name}</span>
										</div>
										<div className="mt-2 grid gap-1 text-xs text-zinc-400">
											<div>cache status: {String(metadata?.status ?? 'pending')}</div>
											<div>source: {String(metadata?.metadataSource ?? 'none')}</div>
											<div>tools cached: {String(metadata?.toolCount ?? 0)}</div>
											<div className="break-all">last binary load: {String(metadata?.lastSuccessfulBinaryLoadAt ?? 'never')}</div>
										</div>
									</div>
									<div className="flex flex-wrap gap-2">
										<Button
											type="button"
											variant="outline"
											size="sm"
											disabled={pending || clearMetadataCacheMutation.isPending}
											onClick={() => clearMetadataCacheMutation.mutate({ uuid: server.uuid })}
										>
											{clearMetadataCacheMutation.isPending && clearMetadataCacheMutation.variables?.uuid === server.uuid ? <Loader2 className="mr-2 h-3.5 w-3.5 animate-spin" /> : <Database className="mr-2 h-3.5 w-3.5" />}
											Clear cache
										</Button>
										<Button
											type="button"
											variant="outline"
											size="sm"
											disabled={pending}
											onClick={() => reloadMetadataMutation.mutate({ uuid: server.uuid, mode: 'cache' })}
										>
											{pending ? <Loader2 className="mr-2 h-3.5 w-3.5 animate-spin" /> : <Database className="mr-2 h-3.5 w-3.5" />}
											Reload cache
										</Button>
										<Button
											type="button"
											variant="outline"
											size="sm"
											disabled={pending}
											onClick={() => reloadMetadataMutation.mutate({ uuid: server.uuid, mode: 'binary' })}
										>
											{pending ? <Loader2 className="mr-2 h-3.5 w-3.5 animate-spin" /> : <RefreshCw className="mr-2 h-3.5 w-3.5" />}
											Refresh binary
										</Button>
									</div>
								</div>
							</div>
						);
					})
				)}
			</CardContent>
		</Card>
	);
}

export function CoverageCard({ title, lines }: { title: string; lines: string[] }) {
	return (
		<div className="rounded border border-zinc-800 bg-zinc-950/50 p-3">
			<div className="text-sm text-zinc-200 font-medium mb-2">{title}</div>
			<div className="space-y-1 text-xs text-zinc-300">
				{lines.map((line) => (
					<div key={line} className="break-all">{line}</div>
				))}
			</div>
		</div>
	);
}

export function OperationalCoveragePanel({
	data,
	healthServerUuid,
	setHealthServerUuid,
}: {
	data: Pick<AiToolsData, 'expertStatus' | 'sessionState' | 'memoryStats' | 'shellHistory' | 'serverHealth' | 'firstServerUuid' | 'effectiveHealthServerUuid'>;
	healthServerUuid: string;
	setHealthServerUuid: (value: string) => void;
}) {
	const { expertStatus, sessionState, memoryStats, shellHistory, serverHealth, firstServerUuid, effectiveHealthServerUuid } = data;

	return (
		<Card className="bg-zinc-900 border-zinc-800">
			<CardHeader>
				<CardTitle className="text-white">Operational Coverage (Live)</CardTitle>
			</CardHeader>
			<CardContent className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-3">
				<CoverageCard
					title="expert.getStatus"
					lines={[
						`researcher: ${String(expertStatus?.researcher ?? 'unknown')}`,
						`coder: ${String(expertStatus?.coder ?? 'unknown')}`,
					]}
				/>

				<CoverageCard
					title="session.getState"
					lines={[
						`autoDrive: ${String((sessionState as any)?.isAutoDriveActive ?? false)}`,
						`activeGoal: ${String((sessionState as any)?.activeGoal ?? 'none')}`,
					]}
				/>

				<CoverageCard
					title="agentMemory.stats"
					lines={[
						`session: ${String(memoryStats?.session ?? 0)}`,
						`working: ${String(memoryStats?.working ?? 0)}`,
						`longTerm: ${String(memoryStats?.longTerm ?? 0)}`,
						`total: ${String(memoryStats?.total ?? 0)}`,
					]}
				/>

				<div className="rounded border border-zinc-800 bg-zinc-950/50 p-3 xl:col-span-2">
					<div className="text-sm text-zinc-200 font-medium mb-2">serverHealth.check</div>
					<div className="flex items-center gap-2 mb-2">
						<input
							value={healthServerUuid}
							onChange={(e) => setHealthServerUuid(e.target.value)}
							placeholder={firstServerUuid ? `default: ${firstServerUuid}` : 'enter server UUID'}
							className="w-full bg-zinc-900 border border-zinc-700 rounded px-2 py-1 text-xs text-zinc-200 outline-none focus:border-zinc-500"
						/>
					</div>
					{effectiveHealthServerUuid ? (
						<div className="text-xs text-zinc-300 space-y-1">
							<div>status: {String(serverHealth?.status ?? 'loading')}</div>
							<div>crashCount: {String(serverHealth?.crashCount ?? 0)}</div>
							<div>maxAttempts: {String(serverHealth?.maxAttempts ?? 0)}</div>
							<div className="text-zinc-500 break-all">uuid: {effectiveHealthServerUuid}</div>
						</div>
					) : (
						<div className="text-xs text-zinc-500">No server UUID available yet.</div>
					)}
				</div>

				<CoverageCard
					title="shell.getSystemHistory"
					lines={[
						`entries: ${String(shellHistory?.length ?? 0)}`,
						...(shellHistory && shellHistory.length > 0
							? [`last: ${String((shellHistory[0] as any)?.command ?? 'n/a').slice(0, 60)}`]
							: ['last: n/a']),
					]}
				/>
			</CardContent>
		</Card>
	);
}

export function StatCard({
	title,
	value,
	icon: Icon,
	tone,
}: {
	title: string;
	value: string;
	icon: any;
	tone: string;
}) {
	return (
		<Card className="bg-zinc-900 border-zinc-800">
			<CardContent className="p-5">
				<div className="flex items-center justify-between mb-1">
					<span className="text-zinc-500 text-sm">{title}</span>
					<Icon className={`h-4 w-4 ${tone}`} />
				</div>
				<div className="text-2xl font-bold text-white">{value}</div>
			</CardContent>
		</Card>
	);
}

export function ReadinessCard({
	title,
	healthyCount,
	totalCount,
	healthyLabel,
	unhealthyLabel,
}: {
	title: string;
	healthyCount: number;
	totalCount: number;
	healthyLabel: string;
	unhealthyLabel: string;
}) {
	const unhealthy = Math.max(0, totalCount - healthyCount);

	return (
		<Card className="bg-zinc-900 border-zinc-800">
			<CardHeader>
				<CardTitle className="text-white text-base">{title}</CardTitle>
			</CardHeader>
			<CardContent className="space-y-2">
				<div className="flex items-center justify-between rounded border border-zinc-800 p-2 bg-zinc-950/50">
					<span className="text-zinc-400 text-sm">{healthyLabel}</span>
					<span className="inline-flex items-center gap-1 text-emerald-400 text-sm">
						<CheckCircle2 className="h-4 w-4" /> {healthyCount}
					</span>
				</div>
				<div className="flex items-center justify-between rounded border border-zinc-800 p-2 bg-zinc-950/50">
					<span className="text-zinc-400 text-sm">{unhealthyLabel}</span>
					<span className="inline-flex items-center gap-1 text-red-400 text-sm">
						<XCircle className="h-4 w-4" /> {unhealthy}
					</span>
				</div>
			</CardContent>
		</Card>
	);
}
