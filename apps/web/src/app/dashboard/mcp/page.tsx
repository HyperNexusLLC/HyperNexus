"use client";
export const dynamic = "force-dynamic";

import { productBrand } from "@/lib/product-brand";

import { Suspense } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import ApiKeysDashboard from "./api-keys/view";
import NamespacesDashboard from "./namespaces/view";
import EndpointsDashboard from "./endpoints/view";
import PoliciesDashboard from "./policies/view";
import ToolSetsDashboard from "./tool-sets/view";
import ScriptsDashboard from "./scripts/view";
import ConnectorsDashboard from "./connectors/view";

// Import all MCP sub-pages to consolidate
import AlwaysOnToolsPage from "./always-on/view";
import CatalogDashboard from "./catalog/view";
import InspectorDashboard from "./inspector/view";
import RegistryDashboard from "./registry/view";
import MCPSettings from "./settings/view";
import AgentPlayground from "./agent/view";
import AIToolsDashboard from "./ai-tools/view";
import AuditDashboard from "./audit/view";
import DocsDashboard from "./docs/view";
import ObservabilityDashboard from "./observability/view";
import SearchDashboardPage from "./search/view";
import SystemStatusDashboard from "./system/view";
import ToolsRegistryDashboard from "./tools/view";
import HyperNexusPage from "./nexus/view";
import MCPDashboardOverview from "./overview/view";

const MCP_TABS = [
	{ id: "dashboard", label: "MCP Dashboard" },
	{ id: "always-on", label: "Always-On" },
	{ id: "catalog", label: "Tool Catalog" },
	{ id: "inspector", label: "Tools Inspector" },
	{ id: "registry", label: "MCP Registry" },
	{ id: "settings", label: "MCP Settings" },
	{ id: "agent", label: "Agent Playground" },
	{ id: "ai-tools", label: "AI Tools" },
	{ id: "api-keys", label: "API Keys" },
	{ id: "audit", label: "Audit Log" },
	{ id: "docs", label: "Documentation" },
	{ id: "endpoints", label: "Endpoints" },
	{ id: "namespaces", label: "Namespaces" },
	{ id: "observability", label: "Observability" },
	{ id: "policies", label: "Policies" },
	{ id: "scripts", label: "Scripts" },
	{ id: "search", label: "Search" },
	{ id: "system", label: "System Status" },
	{ id: "tool-sets", label: "Tool Sets" },
	{ id: "tools", label: "Tools Registry" },
	{ id: "tormentnexus", label: `${productBrand.name} Core` },
] as const;

export default function MCPDashboard(): React.JSX.Element {
	return (
		<Suspense fallback={<div className="p-8 text-zinc-500">Loading...</div>}>
			<MCPDashboardContent />
		</Suspense>
	);
}

function MCPDashboardContent(): React.JSX.Element {
	const router = useRouter();
	const searchParams = useSearchParams();
	const activeTab = searchParams.get("tab") || "dashboard";

	const handleTabChange = (tabId: string) => {
		router.replace(`/dashboard/mcp?tab=${tabId}`);
	};

	const renderActiveTab = () => {
		switch (activeTab) {
			case "always-on":
				return <AlwaysOnToolsPage />;
			case "catalog":
				return <CatalogDashboard />;
			case "inspector":
				return <InspectorDashboard />;
			case "registry":
				return <RegistryDashboard />;
			case "settings":
				return <MCPSettings />;
			case "agent":
				return <AgentPlayground />;
			case "ai-tools":
				return <AIToolsDashboard />;
			case "api-keys":
				return <ApiKeysDashboard />;
			case "audit":
				return <AuditDashboard />;
			case "docs":
				return <DocsDashboard />;
			case "endpoints":
				return <EndpointsDashboard />;
			case "namespaces":
				return <NamespacesDashboard />;
			case "observability":
				return <ObservabilityDashboard />;
			case "policies":
				return <PoliciesDashboard />;
			case "scripts":
				return <ScriptsDashboard />;
			case "search":
				return <SearchDashboardPage />;
			case "system":
				return <SystemStatusDashboard />;
			case "tool-sets":
				return <ToolSetsDashboard />;
			case "tools":
				return <ToolsRegistryDashboard />;
			case "tormentnexus":
				return <HyperNexusPage />;
			case "dashboard":
			default:
				return <MCPDashboardOverview />;
		}
	};

	return (
		<div className="flex flex-col min-h-screen bg-black text-zinc-100">
			{/* Sleek Sub-navigation Tab Bar */}
			<div className="sticky top-0 z-20 flex overflow-x-auto border-b border-zinc-800 bg-zinc-950/95 backdrop-blur px-4 py-2 scrollbar-none gap-1">
				{MCP_TABS.map((tab) => (
					<button
						key={tab.id}
						type="button"
						onClick={() => handleTabChange(tab.id)}
						className={`px-3 py-1.5 text-xs font-semibold rounded-md whitespace-nowrap transition-all duration-150 ${
							activeTab === tab.id
								? "bg-zinc-800 text-white shadow-sm"
								: "text-zinc-400 hover:text-zinc-200 hover:bg-zinc-900"
						}`}
					>
						{tab.label}
					</button>
				))}
			</div>
			<div className="flex-1 p-4 md:p-6 min-h-0 overflow-auto">
				{renderActiveTab()}
			</div>
		</div>
	);
}
