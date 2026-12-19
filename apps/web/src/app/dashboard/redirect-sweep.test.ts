import { describe, expect, it } from "vitest";
import fs from "node:fs";
import path from "node:path";
import { resolveMcpTab } from "./mcp/tabs";

// Milestone 7 redirect sweep: every legacy dashboard subpage is either a full
// page or a RedirectPage whose target must actually exist — a home anchor, a
// home tab, a swarm tab, or an MCP tab the MCP page resolves. This test pins
// all three so a renamed anchor/tab cannot silently break deep links again
// (the MCP ?tab= params were previously ignored entirely).

const dashboardDir = __dirname;

function walk(dir: string): string[] {
	const out: string[] = [];
	for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
		const full = path.join(dir, entry.name);
		if (entry.isDirectory()) out.push(...walk(full));
		else if (entry.name === "page.tsx") out.push(full);
	}
	return out;
}

function read(file: string): string {
	return fs.readFileSync(file, "utf8");
}

const pages = walk(dashboardDir);
const redirects = new Map<string, string>();
for (const page of pages) {
	const content = read(page);
	// Legacy pattern: inline router.replace() — still found in mcp/page.tsx and swarm/page.tsx
	// Current pattern: shared <RouteAlias to="..." /> component (Directive §3B)
	const match =
		content.match(/router\.replace\(\s*['"`]([^'"`]+)['"`]\s*\)/) ??
		content.match(/<RouteAlias\s+to=["']([^"']+)["']/);
	if (match) {
		redirects.set(
			path.relative(dashboardDir, page).replace(/\\/g, "/"),
			match[1],
		);
	}
}

const homeSources = [
	"dashboard-home-view.tsx",
	"dashboard-consolidated-sections.tsx",
	"dashboard-mcp-section.tsx",
	"dashboard-memory-section.tsx",
	"dashboard-integrations-section.tsx",
	"DashboardHomeClient.tsx",
	"dashboard-mission-control-header.tsx",
	"dashboard-governance-security-section.tsx",
	"dashboard-research-workflows-section.tsx",
	"dashboard-system-recovery-section.tsx",
	"dashboard-workflow-orchestration-section.tsx",
	"dashboard-prompts-deployments-section.tsx",
	"dashboard-integrations-section.tsx",
]
	.map((f) => read(path.join(dashboardDir, f)))
	.join("\n");

describe("dashboard redirect sweep", () => {
	it("finds the legacy redirect pages", () => {
		// Floor lowered 60 -> 52 on Dec 18, 2026 (audit fix batch): 12 of the
		// 13 #mission-control placeholder stubs (plans, chronicle, command,
		// events, evolution, inspector, marketplace, prompts, reader, tests,
		// workshop, health/connectivity) became real pages rendering their
		// in-folder views, so they are no longer redirects. What remains is
		// the 52 intentional aliases plus runtime (retargeted to
		// #health-metrics) = 53. The floor guards the intentional alias
		// layer against mass accidental loss, not the placeholder count.
		expect(redirects.size).toBeGreaterThanOrEqual(52);
	});

	it("every #anchor target exists in the home view", () => {
		for (const [page, target] of redirects) {
			const anchor = target.match(/#([a-z0-9-]+)$/i)?.[1];
			if (anchor) {
				expect(homeSources, `${page} -> ${target}`).toContain(`id="${anchor}"`);
			}
		}
	});

	it("every /dashboard?tab= target is a real home tab", () => {
		const homeTabs = new Set([
			"console",
			"mcp",
			"memory",
			"workflows",
			"settings",
			"browser",
		]);
		for (const [page, target] of redirects) {
			const tab = target.match(/^\/dashboard\?tab=([a-z0-9-]+)$/i)?.[1];
			if (tab) expect(homeTabs.has(tab), `${page} -> ${target}`).toBe(true);
		}
	});

	it("every /dashboard/swarm?tab= target is handled by the swarm page", () => {
		const swarm = read(path.join(dashboardDir, "swarm/page.tsx"));
		for (const [page, target] of redirects) {
			const tab = target.match(/^\/dashboard\/swarm\?tab=([a-z0-9-]+)$/i)?.[1];
			if (tab) {
				expect(
					swarm.includes(`case "${tab}"`) || tab === "swarm",
					`${page} -> ${target}`,
				).toBe(true);
			}
		}
	});

	it("every /dashboard/mcp?tab= target resolves to a real MCP tab", () => {
		// Consolidation (owner tasking, v1.0.84): the MCP page grew from
		// 3 tabs to 9 so the REST-rewired feature views (enclave,
		// namespaces, endpoints, policies, tool-sets, scripts) are
		// actually mounted instead of unreachable. Every legacy subpage
		// name must resolve to one of the real tabs.
		const realTabs = [
			"overview",
			"tools",
			"traffic",
			"enclave",
			"namespaces",
			"endpoints",
			"policies",
			"tool-sets",
			"scripts",
			"connectors",
		];
		const legacy = [
			"agent",
			"ai-tools",
			"always-on",
			"api-keys",
			"audit",
			"catalog",
			"docs",
			"endpoints",
			"inspector",
			"namespaces",
			"observability",
			"policies",
			"registry",
			"scripts",
			"search",
			"settings",
			"system",
			"tool-sets",
			"tools",
			"nexus",
		];
		for (const name of legacy) {
			expect(realTabs).toContain(resolveMcpTab(name));
		}
		expect(resolveMcpTab("tools")).toBe("tools");
		expect(resolveMcpTab("search")).toBe("tools");
		expect(resolveMcpTab("catalog")).toBe("tools");
		expect(resolveMcpTab("traffic")).toBe("traffic");
		expect(resolveMcpTab("api-keys")).toBe("enclave");
		expect(resolveMcpTab("namespaces")).toBe("namespaces");
		expect(resolveMcpTab("scripts")).toBe("scripts");
		expect(resolveMcpTab("federation")).toBe("connectors");
		expect(resolveMcpTab("connectors")).toBe("connectors");
		expect(resolveMcpTab(null)).toBe("overview");
		expect(resolveMcpTab("nonsense")).toBe("overview");
		expect(resolveMcpTab("constructor")).toBe("overview");
		expect(resolveMcpTab("__proto__")).toBe("overview");
		for (const [page, target] of redirects) {
			const tab = target.match(/^\/dashboard\/mcp\?tab=([a-z0-9-]+)$/i)?.[1];
			if (tab) expect(legacy, `${page} -> ${target}`).toContain(tab);
		}
	});

	it("every consolidated section carries a label, test id, and tooltip", () => {
		const sections = read(
			path.join(dashboardDir, "dashboard-consolidated-sections.tsx"),
		);
		const tags = sections.match(/<section\b[^>]*>/g) ?? [];
		expect(tags.length).toBeGreaterThanOrEqual(5);
		for (const tag of tags) {
			expect(tag, tag).toContain("data-testid=");
			expect(tag, tag).toContain("aria-label=");
		}
		// Section headings carry the descriptive tooltip, matching the
		// health/skills/security/operator sections' pattern.
		const headings = sections.match(/<h2\b[^>]*>/g) ?? [];
		for (const h of headings) expect(h, h).toContain("title=");
	});

	it("skill library filter is wired into the consolidated home view", () => {
		const skillsView = read(path.join(dashboardDir, "skills/view.tsx"));
		expect(skillsView).toContain('data-testid="skill-library-filter"');
		expect(skillsView).toContain(
			'aria-label="Filter skills by name, description, or id"',
		);
		expect(skillsView).toContain("filterSkills(skillList, skillFilter)");
		// The kernel tRPC skills.* procedures are not supported natively;
		// the page must use the working REST endpoints instead.
		expect(skillsView).toContain("/api/go/api/skills/summary");
		expect(skillsView).toContain("/api/go/api/skills/assimilate");
		expect(skillsView).not.toContain("trpc.skills");
	});

	it("workflow library filter is wired into the consolidated home view", () => {
		const workflowsView = read(path.join(dashboardDir, "workflows/view.tsx"));
		expect(workflowsView).toContain('data-testid="workflow-library-filter"');
		expect(workflowsView).toContain(
			'aria-label="Filter workflows by name or id"',
		);
		expect(workflowsView).toContain(
			"filterWorkflows(workflowList, workflowFilter)",
		);
	});

	it("audit filter is wired into the consolidated home view", () => {
		const auditView = read(path.join(dashboardDir, "audit/view.tsx"));
		expect(auditView).toContain('data-testid="audit-filter"');
		expect(auditView).toContain(
			'aria-label="Filter audit events by action, agent, level, or details"',
		);
		expect(auditView).toContain("filterAuditLogs(typedAuditLogs, searchQuery)");
	});

	it("health server filter is wired into the consolidated home view", () => {
		const healthView = read(path.join(dashboardDir, "health/view.tsx"));
		expect(healthView).toContain('data-testid="health-server-filter"');
		expect(healthView).toContain(
			'aria-label="Filter MCP servers by name, config key, or transport"',
		);
		expect(healthView).toContain(
			"filterHealthServers(normalizedServers, serverFilter)",
		);
	});

	it("workflows, audit, and health pages use REST, not unsupported tRPC", () => {
		const workflowsView = read(path.join(dashboardDir, "workflows/view.tsx"));
		const auditView = read(path.join(dashboardDir, "audit/view.tsx"));
		const healthView = read(path.join(dashboardDir, "health/view.tsx"));
		expect(workflowsView).toContain("/api/go/api/workflows");
		expect(workflowsView).not.toContain("trpc.workflow");
		expect(auditView).toContain("/api/go/api/audit");
		expect(auditView).not.toContain("trpc.audit");
		expect(healthView).toContain("/api/go/api/mcp/servers");
		expect(healthView).toContain("/api/go/api/server-health/check");
		expect(healthView).not.toContain("trpc.mcpServers");
		expect(healthView).not.toContain("trpc.serverHealth");
	});

	it("metrics and security pages do not fire unsupported tRPC either", () => {
		const metricsView = read(path.join(dashboardDir, "metrics/view.tsx"));
		const securityView = read(path.join(dashboardDir, "security/view.tsx"));
		expect(metricsView).not.toContain("trpc.metrics");
		expect(metricsView).toContain("/api/go/api/metrics/stats");
		expect(securityView).toContain("/api/go/api/audit");
		expect(securityView).not.toContain("trpc.audit");
		expect(securityView).not.toContain("trpc.autonomy");
	});

	it("healer and command pages use REST, not unsupported tRPC", () => {
		const healerView = read(path.join(dashboardDir, "healer/view.tsx"));
		const commandView = read(path.join(dashboardDir, "command/view.tsx"));
		expect(healerView).toContain("/api/go/api/agent-memory/recent");
		expect(healerView).not.toContain("trpc.healer");
		expect(commandView).toContain("/api/go/api/commands");
		expect(commandView).not.toContain("trpc.commands");
	});

	it("brain page uses REST for its dead procedures and keeps supported tRPC", () => {
		const brainView = read(path.join(dashboardDir, "brain/view.tsx"));
		expect(brainView).toContain("/api/go/api/repograph/graph");
		expect(brainView).toContain("/api/go/api/agent-memory/stats");
		expect(brainView).toContain("/api/go/api/memory/facts/add");
		expect(brainView).toContain("/api/go/api/knowledge/ingest");
		expect(brainView).not.toContain("trpc.graph.getSymbolsGraph");
		expect(brainView).not.toContain("trpc.memory.getAgentStats");
		expect(brainView).not.toContain("trpc.memory.addFact");
		expect(brainView).not.toContain("trpc.memory.getMemoryTimelineWindow");
		expect(brainView).not.toContain("trpc.memory.getCrossSessionMemoryLinks");
		expect(brainView).not.toContain("expert.research");
		expect(brainView).not.toContain("expert.code");
	});

	it("home MCP registry uses REST configured/create endpoints", () => {
		const mcpSection = read(
			path.join(dashboardDir, "dashboard-mcp-section.tsx"),
		);
		expect(mcpSection).toContain("/api/go/api/mcp/servers/configured");
		expect(mcpSection).toContain("/api/go/api/mcp/servers/registry-snapshot");
		expect(mcpSection).toContain("/api/go/api/mcp/servers/create");
		expect(mcpSection).not.toContain("trpc.mcpServers");
	});

	it("MCP access policies use REST instead of unsupported tRPC", () => {
		const policiesView = read(path.join(dashboardDir, "mcp/policies/view.tsx"));
		expect(policiesView).toContain("/api/policies");
		expect(policiesView).toContain("/api/policies/create");
		expect(policiesView).toContain("/api/policies/delete");
		expect(policiesView).not.toContain("trpc.policies");
	});

	it("MCP tool sets use REST instead of unsupported tRPC", () => {
		const toolSetsView = read(
			path.join(dashboardDir, "mcp/tool-sets/view.tsx"),
		);
		expect(toolSetsView).toContain("/api/tool-sets");
		expect(toolSetsView).toContain("/api/tool-sets/create");
		expect(toolSetsView).toContain("/api/tool-sets/delete");
		expect(toolSetsView).toContain("/api/mcp/tools");
		expect(toolSetsView).not.toContain("trpc.toolSets");
		expect(toolSetsView).not.toContain("trpc.tools");
	});

	it("MCP namespaces use REST instead of unsupported tRPC", () => {
		const namespacesView = read(
			path.join(dashboardDir, "mcp/namespaces/view.tsx"),
		);
		expect(namespacesView).toContain("/api/namespaces");
		expect(namespacesView).toContain("/api/namespaces/create");
		expect(namespacesView).toContain("/api/namespaces/delete");
		expect(namespacesView).not.toContain("trpc.namespaces");
	});

	it("MCP namespaces and endpoints use REST instead of unsupported tRPC", () => {
		const namespacesView = read(
			path.join(dashboardDir, "mcp/namespaces/view.tsx"),
		);
		const endpointsView = read(
			path.join(dashboardDir, "mcp/endpoints/view.tsx"),
		);
		expect(namespacesView).toContain("/api/namespaces");
		expect(namespacesView).not.toContain("trpc.namespaces");
		expect(endpointsView).toContain("/api/endpoints");
		expect(endpointsView).toContain("/api/namespaces");
		expect(endpointsView).not.toContain("trpc.endpoints");
		expect(endpointsView).not.toContain("trpc.namespaces");
	});

	it("plans page uses REST instead of unsupported planService tRPC", () => {
		const plansView = read(path.join(dashboardDir, "plans/view.tsx"));
		expect(plansView).toContain("/api/plan/mode");
		expect(plansView).toContain("/api/plan/diffs");
		expect(plansView).toContain("/api/plan/checkpoints");
		expect(plansView).toContain("/api/plan/create-checkpoint");
		expect(plansView).not.toContain("trpc.planService");
	});

	it("settings page uses REST instead of unsupported settings tRPC", () => {
		const settingsView = read(path.join(dashboardDir, "settings/view.tsx"));
		expect(settingsView).toContain("/api/settings");
		expect(settingsView).toContain("/api/settings/update");
		expect(settingsView).not.toContain("trpc.settings");
	});

	it("library counts come from REST, not unsupported tRPC", () => {
		const libraryView = read(path.join(dashboardDir, "library/view.tsx"));
		expect(libraryView).toContain("/api/scripts");
		expect(libraryView).toContain("/api/skills/summary");
		expect(libraryView).not.toContain("trpc.savedScripts");
		expect(libraryView).not.toContain("trpc.skills.list");
	});

	it("cloud orchestrator super tab uses REST, not unsupported tRPC", () => {
		const cloudView = read(
			path.join(dashboardDir, "cloud-orchestrator/view.tsx"),
		);
		expect(cloudView).toContain("/api/mcp/tools");
		expect(cloudView).toContain("/api/skills/summary");
		expect(cloudView).not.toContain("trpc.tools.list");
		expect(cloudView).not.toContain("trpc.skills.list");
	});

	it("manual page uses REST for queue, autonomy, and tool calls", () => {
		const manualView = read(path.join(dashboardDir, "manual/view.tsx"));
		expect(manualView).toContain("/api/research/queue");
		expect(manualView).toContain("/api/autonomy/get-level");
		expect(manualView).toContain("/api/mcp/tools/call");
		expect(manualView).not.toContain("trpc.executeTool");
		expect(manualView).not.toContain("trpc.research.ingestionQueue");
		expect(manualView).not.toContain("trpc.autonomy");
	});

	it("connectors page uses connector/federation REST", () => {
		const connectorsView = read(
			path.join(dashboardDir, "mcp/connectors/view.tsx"),
		);
		expect(connectorsView).toContain("/api/connector/sessions");
		expect(connectorsView).toContain("/api/connector/history");
		expect(connectorsView).toContain("/api/federation/peers");
		expect(connectorsView).toContain("/api/federation/identity");
		expect(connectorsView).toContain("/api/sessions/bus/send");
	});

	it("api keys page is the enclave console on REST, not unsupported tRPC", () => {
		const apiKeysView = read(path.join(dashboardDir, "mcp/api-keys/view.tsx"));
		expect(apiKeysView).toContain("/api/enclave/status");
		expect(apiKeysView).toContain("/api/enclave/keys/create");
		expect(apiKeysView).toContain("/api/enclave/secrets/create");
		expect(apiKeysView).toContain("/api/enclave/capabilities/create");
		expect(apiKeysView).toContain("/api/enclave/tenants/delete");
		expect(apiKeysView).not.toContain("trpc.apiKeys");
	});

	it("research page uses research REST, not unsupported tRPC", () => {
		const researchView = read(path.join(dashboardDir, "research/view.tsx"));
		expect(researchView).toContain("/api/research/queue");
		expect(researchView).toContain("/api/research/conduct");
		expect(researchView).toContain("/api/research/retry-failed");
		expect(researchView).toContain("/api/research/retry-all-failed");
		expect(researchView).toContain("Research engine unavailable");
		expect(researchView).not.toContain("trpc.research");
	});

	it("code intelligence comes from RepoGraph REST, not unsupported tRPC", () => {
		const codeView = read(path.join(dashboardDir, "code/view.tsx"));
		expect(codeView).toContain("/api/code/symbols");
		expect(codeView).toContain("/api/repograph/build");
		expect(codeView).not.toContain("trpc.lsp");
	});

	it("session control comes from supervisor REST, not unsupported tRPC", () => {
		const sessionView = read(path.join(dashboardDir, "session/view.tsx"));
		expect(sessionView).toContain("/api/sessions/supervisor/state");
		expect(sessionView).toContain("/api/sessions/supervisor/list");
		expect(sessionView).toContain("/api/sessions/supervisor/start");
		expect(sessionView).toContain("/api/sessions/supervisor/update-state");
		expect(sessionView).toContain("harness catalog unavailable");
		expect(sessionView).not.toContain("trpc.session");
	});

	it("saved scripts CRUD comes from REST, not unsupported tRPC", () => {
		const scriptsView = read(path.join(dashboardDir, "mcp/scripts/view.tsx"));
		expect(scriptsView).toContain("/api/scripts");
		expect(scriptsView).toContain("/api/scripts/create");
		expect(scriptsView).toContain("/api/scripts/delete");
		expect(scriptsView).toContain("/api/scripts/execute");
		expect(scriptsView).not.toContain("trpc.savedScripts");
	});

	it("anchor-style MCP-adjacent pages do not point at dead anchors", () => {
		// skills/workflows historically broke when #skills-workflows was renamed.
		expect(homeSources).toContain('id="skills-workflows"');
		expect(homeSources).toContain('id="mcp-registry"');
		expect(homeSources).toContain('id="memory-graphrag"');
		expect(homeSources).toContain('id="session-replay"');
	});

	it("session replay page reads the kernel replay surface, not unsupported tRPC", () => {
		const replay = read(path.join(dashboardDir, "session-replay/page.tsx"));
		expect(replay).toContain("/api/go/api/replay/timeline");
		expect(replay).toContain("/api/go/api/replay/activation");
		expect(replay).toContain("time-to-first-observation");
		expect(replay).toContain("replay-guided-demo");
		expect(replay).toContain("replay-traces");
		expect(replay).toContain("npm run demo");
		expect(replay).not.toContain("trpc.");
	});
});
