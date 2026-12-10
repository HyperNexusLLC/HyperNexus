"use client";

import { useMemo, useState } from 'react';
import { trpc } from '@/utils/trpc';
import { toArray } from '@/lib/shape-safe';
import {
	useToolsList,
	useMcpServersList,
	useApiKeysList,
	useProviderQuotas,
	useSessionList,
	useExpertStatus,
	useSessionState,
	useAgentMemoryStats,
	useShellHistory,
	useServerHealth,
} from '@/hooks/use-mcp-http';
import { toast } from 'sonner';
import { getCliHarnessCards, getProviderDirectoryCards } from './ai-tool-directory';

/**
 * Data layer for the AI Tools dashboard.
 *
 * WHY THIS IS A HOOK: `AIToolsDashboard` used to hold every query, envelope
 * normalizer, and derived memo in one 600-line function (lint cc 147). The
 * only thing that changed between renders was the filter string — the rest
 * is pure fetch/normalize/derive. Splitting here keeps the view dumb and
 * makes the shape-safe `toArray()` contract a single call site (the 2026-02-08
 * crash was an un-normalized envelope reaching `.map`).
 */
export function useAiToolsData() {
	const [query, setQuery] = useState('');
	const [healthServerUuid, setHealthServerUuid] = useState('');

	const mcpServersClient = trpc.mcpServers as any;
	const toolsClient = trpc.tools as any;
	const hasCliDetectionQuery = typeof toolsClient?.detectCliHarnesses?.useQuery === 'function';
	const hasExecutionEnvironmentQuery = typeof toolsClient?.detectExecutionEnvironment?.useQuery === 'function';

	const toolsQuery = useToolsList();
	const serversQuery = useMcpServersList();
	const apiKeysQuery = useApiKeysList();
	const cliDetectionsQuery = hasCliDetectionQuery
		? toolsClient.detectCliHarnesses.useQuery()
		: { data: null, isLoading: false, refetch: async () => undefined };
	const executionEnvironmentQuery = hasExecutionEnvironmentQuery
		? toolsClient.detectExecutionEnvironment.useQuery()
		: { data: null, isLoading: false, refetch: async () => undefined };
	const providerQuotasQuery = useProviderQuotas();
	const sessionsQuery = useSessionList();

	const { data: toolsRaw, isLoading: loadingTools } = toolsQuery;
	const { data: serversRaw, isLoading: loadingServers } = serversQuery;
	const { data: apiKeysRaw, isLoading: loadingKeys } = apiKeysQuery;

	// Shape-safe: payloads arrive as bare arrays OR envelopes ({data: [...]} /
	// {tools: [...]} / {servers: [...]}) depending on which backend era
	// answered. `x ?? []` let a truthy envelope through and crashed render.
	const tools = toArray(toolsRaw);
	const servers = toArray(serversRaw);
	const apiKeys = toArray(apiKeysRaw);

	const { data: cliDetections, isLoading: loadingCliDetections } = cliDetectionsQuery;
	const { data: providerQuotas } = providerQuotasQuery;
	const { data: sessions } = sessionsQuery;
	const { data: expertStatus } = useExpertStatus();
	const { data: sessionState } = useSessionState();
	const { data: memoryStats } = useAgentMemoryStats();
	const { data: shellHistory } = useShellHistory(8);
	const { data: serverHealth } = useServerHealth();

	const reloadMetadataMutation = mcpServersClient.reloadMetadata.useMutation({
		onSuccess: async (result: any) => {
			toast.success(`Reloaded metadata for ${result.server.name} from ${result.metadata.metadataSource ?? 'metadata cache'}.`);
			await Promise.all([toolsQuery.refetch(), serversQuery.refetch()]);
		},
		onError: (error: any) => {
			toast.error(error.message);
		},
	});
	const clearMetadataCacheMutation = mcpServersClient.clearMetadataCache.useMutation({
		onSuccess: async (result: any) => {
			toast.success(`Cleared cached metadata for ${result.server.name}. Auto mode will rediscover from the binary next time.`);
			await Promise.all([toolsQuery.refetch(), serversQuery.refetch()]);
		},
		onError: (error: any) => {
			toast.error(error.message);
		},
	});

	const normalized = query.trim().toLowerCase();

	const filteredTools = useMemo(() => {
		const source = tools ?? [];
		if (!normalized) return source;
		return source.filter((tool: any) => {
			const name = String(tool?.name ?? '').toLowerCase();
			const description = String(tool?.description ?? '').toLowerCase();
			const server = String(tool?.server ?? '').toLowerCase();
			return name.includes(normalized) || description.includes(normalized) || server.includes(normalized);
		});
	}, [normalized, tools]);

	const activeServers = useMemo(
		() => (servers ?? []).filter((server: any) => server?.error_status === 'NONE'),
		[servers],
	);

	const firstServerUuid = useMemo(() => {
		const first = (servers ?? [])[0] as any;
		return typeof first?.uuid === 'string' ? first.uuid : '';
	}, [servers]);

	const effectiveHealthServerUuid = healthServerUuid || firstServerUuid;

	const activeKeys = useMemo(
		() => (apiKeys ?? []).filter((key: any) => Boolean(key?.is_active)),
		[apiKeys],
	);

	const normalizedSessions = useMemo(() => {
		return (Array.isArray(sessions) ? sessions : [])
			.filter((session: any) => session && typeof session === 'object' && typeof session.cliType === 'string')
			.map((session: any) => ({
				cliType: String(session.cliType),
				status: String(session.status ?? 'unknown'),
			}));
	}, [sessions]);

	const normalizedCliDetections = useMemo(() => {
		return (Array.isArray(cliDetections) ? cliDetections : [])
			.filter((detection: any) => detection && typeof detection === 'object')
			.map((detection: any, index: number) => ({
				id: typeof detection.id === 'string' && detection.id.trim().length > 0 ? detection.id : `cli-${index}`,
				name: typeof detection.name === 'string' && detection.name.trim().length > 0 ? detection.name : 'Unknown harness',
				command: typeof detection.command === 'string' ? detection.command : '',
				homepage: typeof detection.homepage === 'string' && detection.homepage.trim().length > 0 ? detection.homepage : '#',
				docsUrl: typeof detection.docsUrl === 'string' && detection.docsUrl.trim().length > 0 ? detection.docsUrl : '#',
				installHint: typeof detection.installHint === 'string' ? detection.installHint : 'Installation instructions unavailable',
				sessionCapable: Boolean(detection.sessionCapable),
				installed: Boolean(detection.installed),
				resolvedPath: typeof detection.resolvedPath === 'string' && detection.resolvedPath.trim().length > 0 ? detection.resolvedPath : null,
				version: typeof detection.version === 'string' && detection.version.trim().length > 0 ? detection.version : null,
				detectionError: typeof detection.detectionError === 'string' && detection.detectionError.trim().length > 0 ? detection.detectionError : null,
			}));
	}, [cliDetections]);

	const normalizedProviderQuotas = useMemo(
		() => (Array.isArray(providerQuotas) ? providerQuotas : []).filter((quota: any) => quota && typeof quota === 'object'),
		[providerQuotas],
	);

	const cliHarnessCards = useMemo(
		() => getCliHarnessCards(normalizedCliDetections, normalizedSessions),
		[normalizedCliDetections, normalizedSessions],
	);
	const providerDirectoryCards = useMemo(
		() => getProviderDirectoryCards(normalizedProviderQuotas),
		[normalizedProviderQuotas],
	);
	const connectedProviders = useMemo(
		() => providerDirectoryCards.filter((card) => card.statusTone === 'success'),
		[providerDirectoryCards],
	);
	const detectedHarnesses = useMemo(
		() => cliHarnessCards.filter((card) => card.installed),
		[cliHarnessCards],
	);

	const executionEnvironmentData = useMemo(() => {
		const raw = executionEnvironmentQuery.data as any;
		if (!raw || typeof raw !== 'object') return null;

		const summary = raw.summary && typeof raw.summary === 'object' ? raw.summary : {};
		const shells = (Array.isArray(raw.shells) ? raw.shells : []).map((shell: any, index: number) => {
			const candidate = shell && typeof shell === 'object' ? shell : {};
			return {
				id: typeof candidate.id === 'string' && candidate.id.trim().length > 0 ? candidate.id : `shell-${index}`,
				name: typeof candidate.name === 'string' && candidate.name.trim().length > 0 ? candidate.name : 'Unknown shell',
				verified: Boolean(candidate.verified),
				installed: Boolean(candidate.installed),
				preferred: Boolean(candidate.preferred),
				resolvedPath: typeof candidate.resolvedPath === 'string' && candidate.resolvedPath.trim().length > 0 ? candidate.resolvedPath : null,
				family: typeof candidate.family === 'string' && candidate.family.trim().length > 0 ? candidate.family : 'unknown',
				version: typeof candidate.version === 'string' && candidate.version.trim().length > 0 ? candidate.version : null,
			};
		});
		const tools = (Array.isArray(raw.tools) ? raw.tools : []).map((tool: any, index: number) => {
			const candidate = tool && typeof tool === 'object' ? tool : {};
			return {
				id: typeof candidate.id === 'string' && candidate.id.trim().length > 0 ? candidate.id : `tool-${index}`,
				name: typeof candidate.name === 'string' && candidate.name.trim().length > 0 ? candidate.name : 'Unknown tool',
				verified: Boolean(candidate.verified),
				installed: Boolean(candidate.installed),
				resolvedPath: typeof candidate.resolvedPath === 'string' && candidate.resolvedPath.trim().length > 0 ? candidate.resolvedPath : null,
				version: typeof candidate.version === 'string' && candidate.version.trim().length > 0 ? candidate.version : null,
				capabilities: Array.isArray(candidate.capabilities)
					? candidate.capabilities.filter((capability: unknown): capability is string => typeof capability === 'string' && capability.trim().length > 0)
					: [],
			};
		});

		return {
			summary: {
				preferredShellLabel: typeof summary.preferredShellLabel === 'string' ? summary.preferredShellLabel : null,
				verifiedShellCount: typeof summary.verifiedShellCount === 'number' ? summary.verifiedShellCount : 0,
				shellCount: typeof summary.shellCount === 'number' ? summary.shellCount : shells.length,
				verifiedToolCount: typeof summary.verifiedToolCount === 'number' ? summary.verifiedToolCount : 0,
				toolCount: typeof summary.toolCount === 'number' ? summary.toolCount : tools.length,
				ready: Boolean(summary.ready),
			},
			shells,
			tools,
		};
	}, [executionEnvironmentQuery.data]);

	const loading = loadingTools || loadingServers || loadingKeys || loadingCliDetections || executionEnvironmentQuery.isLoading;

	return {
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
		firstServerUuid,
		effectiveHealthServerUuid,
		cliHarnessCards,
		providerDirectoryCards,
		connectedProviders,
		detectedHarnesses,
		executionEnvironmentData,
		expertStatus,
		sessionState,
		memoryStats,
		shellHistory,
		serverHealth,
		reloadMetadataMutation,
		clearMetadataCacheMutation,
		loading,
	};
}

export type AiToolsData = ReturnType<typeof useAiToolsData>;
