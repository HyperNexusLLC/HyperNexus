export type McpTab =
	| "overview"
	| "tools"
	| "traffic"
	| "enclave"
	| "namespaces"
	| "endpoints"
	| "policies"
	| "tool-sets"
	| "scripts"
	| "connectors";

// Legacy /dashboard/mcp/* subpages redirect here with ?tab=<name>; map
// every legacy name onto a real tab so deep links land on the feature
// itself instead of silently showing overview. The enclave, namespaces,
// endpoints, policies, tool-sets, and scripts tabs mount the views that
// were rewired to kernel REST (they were previously unreachable).
const MCP_TAB_ALIASES: Record<string, McpTab> = {
	tools: "tools",
	catalog: "tools",
	search: "tools",
	"ai-tools": "tools",
	inspector: "tools",
	alwaysOn: "tools",
	"always-on": "tools",
	traffic: "traffic",
	observability: "traffic",
	audit: "traffic",
	"api-keys": "enclave",
	enclave: "enclave",
	namespaces: "namespaces",
	endpoints: "endpoints",
	policies: "policies",
	"tool-sets": "tool-sets",
	scripts: "scripts",
	connectors: "connectors",
	federation: "connectors",
	"web-sessions": "connectors",
};

export function resolveMcpTab(param: string | null): McpTab {
	if (param && Object.prototype.hasOwnProperty.call(MCP_TAB_ALIASES, param)) {
		return MCP_TAB_ALIASES[param];
	}
	return "overview";
}
