"use client";

import Link from 'next/link';
import { Bot, ExternalLink, KeyRound, Server, TerminalSquare, Wrench } from 'lucide-react';
import { useAiToolsData } from './use-ai-tools-data';
import {
	CliHarnessPanel,
	ExecutionEnvironmentPanel,
	MetadataCachePanel,
	OperationalCoveragePanel,
	ProviderDirectoryPanel,
	ReadinessCard,
	StatCard,
	ToolListPanel,
	ToolSearchPanel,
} from './ai-tools-sections';

/**
 * AI Tools dashboard — composition only.
 *
 * Data fetching + envelope normalization lives in `use-ai-tools-data`.
 * Presentational panels live in `ai-tools-sections`. This file wires them
 * together in frequency-of-use order (stats → environment → directories →
 * inventory → readiness → cache ops → live coverage) so the highest-value
 * surfaces stay in the primary scroll.
 */
export default function AIToolsDashboard() {
	const data = useAiToolsData();
	const {
		query,
		setQuery,
		healthServerUuid,
		setHealthServerUuid,
		tools,
		servers,
		apiKeys,
		filteredTools,
		activeServers,
		activeKeys,
		cliHarnessCards,
		providerDirectoryCards,
		connectedProviders,
		detectedHarnesses,
		executionEnvironmentData,
		reloadMetadataMutation,
		clearMetadataCacheMutation,
		loading,
	} = data;

	return (
		<div className="p-8 space-y-8 h-full overflow-y-auto">
			<div className="flex items-center justify-between">
				<div>
					<h1 className="text-3xl font-bold tracking-tight text-white">AI Tools</h1>
					<p className="text-zinc-500">Unified operational view of CLI harness detection, provider connectivity, tool inventory, and MCP readiness.</p>
				</div>
				<div className="flex flex-wrap items-center gap-2">
					<Link href="/dashboard/billing" className="inline-flex items-center gap-2 rounded-md border border-zinc-700 bg-zinc-900 px-3 py-2 text-sm text-zinc-200 hover:border-zinc-600 hover:bg-zinc-800">
						Provider billing
						<ExternalLink className="h-4 w-4" />
					</Link>
					<Link href="/dashboard/session" className="inline-flex items-center gap-2 rounded-md border border-zinc-700 bg-zinc-900 px-3 py-2 text-sm text-zinc-200 hover:border-zinc-600 hover:bg-zinc-800">
						Session control
						<ExternalLink className="h-4 w-4" />
					</Link>
				</div>
			</div>

			<div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-5 gap-4">
				<StatCard title="Tools Indexed" value={String(tools?.length ?? 0)} icon={Wrench} tone="text-blue-400" />
				<StatCard title="Active Servers" value={`${activeServers.length}/${servers?.length ?? 0}`} icon={Server} tone="text-emerald-400" />
				<StatCard title="Active API Keys" value={`${activeKeys.length}/${apiKeys?.length ?? 0}`} icon={KeyRound} tone="text-yellow-400" />
				<StatCard title="Detected Harnesses" value={`${detectedHarnesses.length}/${cliHarnessCards.length}`} icon={TerminalSquare} tone="text-violet-400" />
				<StatCard title="Connected Providers" value={`${connectedProviders.length}/${providerDirectoryCards.length}`} icon={Bot} tone="text-cyan-400" />
			</div>

			<ExecutionEnvironmentPanel data={executionEnvironmentData} />

			<div className="grid grid-cols-1 xl:grid-cols-2 gap-4">
				<CliHarnessPanel cards={cliHarnessCards} />
				<ProviderDirectoryPanel cards={providerDirectoryCards} />
			</div>

			<ToolSearchPanel query={query} setQuery={setQuery} />

			<ToolListPanel tools={filteredTools} loading={loading} />

			<div className="grid grid-cols-1 md:grid-cols-2 gap-4">
				<ReadinessCard
					title="Server Readiness"
					healthyCount={activeServers.length}
					totalCount={servers?.length ?? 0}
					healthyLabel="Connected"
					unhealthyLabel="Issues"
				/>
				<ReadinessCard
					title="API Key Readiness"
					healthyCount={activeKeys.length}
					totalCount={apiKeys?.length ?? 0}
					healthyLabel="Active"
					unhealthyLabel="Inactive"
				/>
			</div>

			<MetadataCachePanel
				servers={servers ?? []}
				reloadMetadataMutation={reloadMetadataMutation}
				clearMetadataCacheMutation={clearMetadataCacheMutation}
			/>

			<OperationalCoveragePanel
				data={data}
				healthServerUuid={healthServerUuid}
				setHealthServerUuid={setHealthServerUuid}
			/>
		</div>
	);
}
