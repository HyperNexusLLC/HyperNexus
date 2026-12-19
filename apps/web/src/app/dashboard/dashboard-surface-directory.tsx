import Link from "next/link";

/**
 * Surface Directory — the navigational index for every dashboard route.
 *
 * Why this exists (2026-12-07 consolidation audit): 87 dashboard routes were
 * built but only 13 had any inbound link app-wide — ~74 fully working pages
 * were reachable by direct URL only. The dashboard is fragmented in
 * navigation, not in code. This section is the single discoverability layer:
 * every route, clustered, labeled, described, and tooltipped.
 *
 * Keep entries in sync with the real tree — `dashboard-surface-directory.test.ts`
 * fails if an entry points at a missing page.tsx or a page.tsx is unlisted.
 */

export type SurfaceEntry = {
	/** Route path relative to the web root, e.g. "/dashboard/tool-console". */
	href: string;
	/** Path used for drift-testing against the real app tree, e.g. "tool-console". */
	route: string;
	label: string;
	/** One-line purpose, shown under the label. */
	description: string;
	/** Tooltip (title=) with the extra context the directive requires. */
	tooltip: string;
};

export type SurfaceCluster = {
	id: string;
	title: string;
	/** Why this cluster matters, ranked per the consolidation audit. */
	blurb: string;
	entries: SurfaceEntry[];
};

const e = (
	route: string,
	label: string,
	description: string,
	tooltip: string,
): SurfaceEntry => ({
	href: `/dashboard/${route}`,
	route,
	label,
	description,
	tooltip,
});

// Clusters ordered by user value (audit §4): daily drivers first, business last.
export const SURFACE_CLUSTERS: SurfaceCluster[] = [
	{
		id: "tools",
		title: "🛠️ Tools & Harnesses",
		blurb:
			"The daily drivers: run tools, manage harnesses, read the manual.",
		entries: [
			e("tool-console", "Tool Console", "Run any kernel tool and inspect the raw payload.", "Live tool invocation against the Go kernel; the canonical test surface for tool behavior."),
			e("command", "Command Center", "Issue kernel commands and see live output.", "Command dispatch with streaming output."),
			e("code", "Code", "Repo-aware code tools.", "Code search, repomap and analysis entry point."),
			e("code/sandbox", "Code Sandbox", "Run untrusted snippets in the sandbox.", "Isolated execution surface for ad-hoc code."),
			e("inspector", "Inspector", "Inspect tool definitions and schemas.", "Schema/registry inspector for the tool catalog."),
			e("symbols", "Symbols", "Code symbol search over the repo graph.", "Definitions, references, and dependents from /api/repograph/* (added Dec 18, 2026)."),
			e("skills", "Skills", "Installed skill modules.", "Skill registry; skills extend agent capabilities."),
			e("manual", "Manual", "Operator manual and help.", "The high-quality user manual — keep every change mirrored here."),
			e("reader", "Reader", "Reading surface for documents.", "Document reader view."),
			e("tool-karma", "Tool Karma", "Tool reliability scoring.", "Historical tool success/failure karma."),
			e("browser", "Browser", "Browser automation widget.", "Agent browser control surface."),
			e("browser-extension", "Browser Extension", "Extension status and pairing.", "Browser extension bridge state."),
			e("claude-chrome", "Claude Chrome", "Chrome-side integration.", "Chrome-side companion surface."),
			e("cli-harnesses", "CLI Harnesses", "Registered CLI harnesses.", "Harness matrix (pi, codex, hax, grok, …) wiring state."),
		],
	},
	{
		id: "memory",
		title: "🧠 Memory & Knowledge",
		blurb:
			"The L2 vault is the moat: semantic search, brain, chronicle, archives.",
		entries: [
			e("memory-search", "Memory Search", "Semantic + keyword search over the vault.", "Hybrid FTS5 + vector retrieval over l2_vault."),
			e("memory", "Memory", "Browse and manage stored memories.", "Vault browser with heat/type filters."),
			e("brain", "Brain", "Cognitive memory dashboard.", "Working/long-term/archive tiers at a glance."),
			e("memory-analytics", "Memory Analytics", "Vault statistics and gaps.", "storeRows/vaultRows honesty metrics live here."),
			e("memory/hydration", "Memory Hydration", "Context hydration controls.", "What gets injected into agent context."),
			e("cold-archive", "L3 Cold Archive", "Promote/demote archived memories.", "Archive search, counts, promotion."),
			e("chronicle", "Chronicle", "The flight recorder timeline.", "Session/event chronology — core product surface."),
			e("context", "Context", "Session context harvest.", "L2-driven context building."),
			e("knowledge", "Knowledge", "Knowledge graph.", "Entities and relations persisted by the kernel."),
			e("library", "Library", "Document library.", "Ingested documents and sources."),
			e("prompts", "Prompts", "Prompt templates.", "Reusable prompt templates/slash commands."),
			e("research", "Research", "Research workbench.", "Deep research runs and artifacts."),
		],
	},
	{
		id: "sessions",
		title: "🎬 Sessions & Observability",
		blurb:
			"Flight-recorder story: observe, replay, import, and learn from sessions.",
		entries: [
			e("session-observatory", "Session Observatory", "Fleet-wide session watch.", "Unifies local-supervisor, session-bus and federation-peer sessions with honest remote semantics."),
			e("session", "Sessions", "Session list and detail.", "Imported and live sessions."),
			e("session-replay", "Session Replay", "Replay past sessions.", "Deterministic replay of recorded sessions."),
			e("sessions/import", "Import Sessions", "Import external harness sessions.", "Cross-harness session ingestion."),
			e("imports", "Imports", "Import history.", "Past import batches and outcomes."),
			e("events", "Events", "Event stream.", "Kernel event bus feed."),
			e("logs-metrics", "Logs & Metrics", "Log and metric explorer.", "Combined telemetry browser."),
			e("observability", "Observability", "Route health telemetry.", "Request counts, errors, p50/p95 latency."),
			e("metrics", "Metrics", "Performance metrics.", "System and pipeline metrics."),
		],
	},
	{
		id: "orchestration",
		title: "🐝 Orchestration",
		blurb: "Agent teams: swarm, squads, council, workflows, healing.",
		entries: [
			e("swarm", "Swarm", "Multi-worker task dispatch.", "Assign/report/roster over the session bus."),
			e("squads", "Squads", "Persistent agent squads.", "Named teams with goals."),
			e("council", "Council", "Multi-model debate.", "Model council deliberation and consensus."),
			e("director", "Director", "Director chat and directives.", "High-level direction control surface."),
			e("workflows", "Workflows", "Workflow runs.", "Multi-step workflow orchestration."),
			e("workflow", "Workflow", "Workflow library and executions as a standalone screen.", "The workflows view mounted on its own route (added Dec 18, 2026); the plural route stays the home-section alias."),
			e("workshop", "Workshop", "Build and iterate.", "Experimental workbench."),
			e("plans", "Plans", "Stored plans.", "Plan documents in L2."),
			e("healer", "Healer", "Self-healing streams.", "Failure detection and repair loops."),
			e("evolution", "Evolution", "Evolutionary improvement.", "Skill/instinct evolution tracking."),
			e("deerflow", "DeerFlow", "DeerFlow integration.", "External orchestration bridge."),
			e("pulse", "Pulse", "Liveness pulse.", "Heartbeat/pulse observability."),
		],
	},
	{
		id: "mcp",
		title: "🔌 MCP & Tool Discovery",
		blurb:
			"21 pages today (worst fragmentation) — Phase 1 folds these into one hub.",
		entries: [
			e("mcp", "MCP Overview", "MCP control plane overview.", "Entry point for the MCP surface."),
			e("mcp/catalog", "Catalog", "Server catalog.", "Available MCP servers."),
			e("mcp/tools", "Tools", "All MCP tools.", "Cross-server tool inventory."),
			e("mcp/search", "Search", "Semantic tool search.", "Find tools by meaning."),
			e("mcp/inspector", "Inspector", "Tool detail inspector.", "Per-tool schema and invocation."),
			e("mcp/registry", "Registry", "Server registry.", "Registration and health of servers."),
			e("mcp/namespaces", "Namespaces", "Tool namespaces.", "Namespace routing."),
			e("mcp/endpoints", "Endpoints", "Endpoint inventory.", "HTTP/stdio endpoint bindings."),
			e("mcp/agent", "Agent", "MCP agent bridge.", "Agent-facing MCP surface."),
			e("mcp/ai-tools", "AI Tools", "AI-oriented tool sets.", "Curated AI tool collections."),
			e("mcp/tool-sets", "Tool Sets", "Grouped tool sets.", "Named bundles of tools."),
			e("mcp/always-on", "Always On", "Always-enabled servers.", "Pinned server set."),
			e("mcp/api-keys", "API Keys", "MCP API keys.", "Key management for MCP access."),
			e("mcp/policies", "Policies", "Access policies.", "RBAC and gating rules."),
			e("mcp/audit", "Audit", "MCP audit log.", "Who invoked what, when."),
			e("mcp/observability", "Observability", "MCP telemetry.", "Per-server call telemetry."),
			e("mcp/settings", "Settings", "MCP settings.", "Bridge configuration."),
			e("mcp/system", "System", "MCP system state.", "Bridge process state."),
			e("mcp/scripts", "Scripts", "Saved scripts.", "Reusable script-tools."),
			e("mcp/nexus", "Nexus", "Nexus bridge.", "HyperNexus kernel bridge view."),
			e("mcp/docs", "Docs", "MCP documentation.", "Protocol and usage docs."),
		],
	},
	{
		id: "ops",
		title: "⚙️ Ops & Infra",
		blurb: "Health, mesh, runtime, tests — the operational confidence layer.",
		entries: [
			e("health", "Health", "Service health.", "Live kernel/MCP/pipeline health. Red = backend down, never mocked."),
			e("config", "Config", "Kernel configuration.", "Live key/value config store and status from /api/config/* (added Dec 18, 2026)."),
			e("health/connectivity", "Connectivity", "Connectivity matrix.", "Peer and endpoint reachability."),
			e("mesh", "Mesh", "P2P fleet intelligence.", "Fleet-wide peer state."),
			e("runtime", "Runtime", "Runtime state.", "Process and memory runtime view."),
			e("tests", "Tests", "Test dashboard.", "Suite status and history."),
			e("architecture", "Architecture", "Project architecture.", "Submodule map and structure."),
			e("submodules", "Submodules", "Submodule status.", "Tracked submodule commits/updates."),
			e("cloud-dev", "Cloud Dev", "Cloud development.", "Remote dev environments."),
			e("cloud-orchestrator", "Cloud Orchestrator", "Cloud orchestration.", "Cloud pipeline control."),
		],
	},
	{
		id: "business",
		title: "💼 Account & Business",
		blurb: "Money and safety surfaces — prominent but quiet.",
		entries: [
			e("billing", "Billing", "Plans and invoices.", "$1.99/team 14-day trial → $5/seat/mo (docs/PRICING.md is canonical)."),
			e("account", "Account", "Profile and org.", "Identity and team settings."),
			e("api-keys", "API Keys", "Platform API keys.", "Key lifecycle management."),
			e("security", "Security", "Security posture.", "Hardening status and advisories."),
			e("vault", "Vault", "Enclave secret vault.", "Tenants, API keys, secrets, and capability grants from /api/enclave/* (added Dec 18, 2026)."),
			e("audit", "Audit", "Audit log.", "Governance audit trail."),
			e("commercial", "Commercial Security", "Commercial licensing security.", "License and entitlement controls."),
			e("integrations", "Integrations", "Connected services.", "Third-party service wiring."),
			e("marketplace", "Marketplace", "Marketplace.", "Extensions and listings."),
			e("operator-apis", "Operator APIs", "Operator API surface.", "Programmatic operator endpoints."),
			e("outreach", "Outreach", "Campaign tools.", "Marketing/outreach campaigns."),
			e("settings", "Settings", "Dashboard settings.", "Global preferences."),
		],
	},
];

export function DashboardSurfaceDirectory() {
	return (
		<section
			id="surface-directory"
			className="scroll-mt-6 space-y-4"
			data-testid="section-surface-directory"
			aria-label="All dashboard surfaces"
		>
			<h2
				className="text-lg font-bold text-white tracking-wide"
				title="Every dashboard route in the product, clustered and searchable. If a feature is missing here, it is unreachable — add it."
			>
				🗂️ All Surfaces
			</h2>
			<p
				className="text-xs text-slate-400"
				title="Built from the 2026-12-07 consolidation audit: 87 routes existed but ~74 were reachable by direct URL only. This directory is the discoverability layer."
			>
				Complete directory of every dashboard surface — click through to any
				feature. Hover any entry for details.
			</p>
			{SURFACE_CLUSTERS.map((cluster) => (
				<div
					key={cluster.id}
					className="rounded-xl border border-slate-800 bg-slate-900/40 p-4"
					title={cluster.blurb}
					data-testid={`surface-cluster-${cluster.id}`}
				>
					<h3 className="text-sm font-semibold text-slate-200">
						{cluster.title}
					</h3>
					<p className="text-xs text-slate-500 mb-3">{cluster.blurb}</p>
					<ul className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
						{cluster.entries.map((entry) => (
							<li key={entry.route}>
								<Link
									href={entry.href}
									className="block rounded-lg border border-slate-800 bg-slate-900/60 px-3 py-2 hover:border-cyan-600 hover:bg-slate-800/60"
									title={entry.tooltip}
									data-testid={`surface-link-${entry.route}`}
								>
									<span className="block text-xs font-medium text-slate-200">
										{entry.label}
									</span>
									<span className="block text-[11px] leading-snug text-slate-500">
										{entry.description}
									</span>
								</Link>
							</li>
						))}
					</ul>
				</div>
			))}
		</section>
	);
}
