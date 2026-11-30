"use client";

import { Suspense, useState, useEffect } from "react";
import { useSearchParams } from "next/navigation";
import { resolveMcpTab } from "./tabs";
import ApiKeysDashboard from "./api-keys/view";
import NamespacesDashboard from "./namespaces/view";
import EndpointsDashboard from "./endpoints/view";
import PoliciesDashboard from "./policies/view";
import ToolSetsDashboard from "./tool-sets/view";
import ScriptsDashboard from "./scripts/view";
import ConnectorsDashboard from "./connectors/view";

interface McpServer {
	name: string;
	url: string;
	status: string;
	toolCount: number;
	lastSeen: string;
}

interface McpTool {
	name: string;
	description: string;
	source: string;
	alwaysOn: boolean;
}

interface McpTraffic {
	id: string;
	timestamp: string;
	method: string;
	server: string;
	tool?: string;
	status: "success" | "error" | "pending";
	duration: number;
	request?: string;
	response?: string;
}

async function fetchInventory<T>(path: string, signal: AbortSignal): Promise<T[]> {
	const response = await fetch(path, { signal });
	if (!response.ok) throw new Error(`Inventory request failed (HTTP ${response.status})`);
	const payload = await response.json();
	if (payload?.success === false || !Array.isArray(payload?.data)) {
		throw new Error("Inventory response is unavailable");
	}
	return payload.data;
}

export default function McpDashboard() {
	return (
		<Suspense fallback={<div style={{ padding: "2rem", textAlign: "center", color: "#a1a1aa" }}>Loading MCP dashboard...</div>}>
			<McpDashboardContent />
		</Suspense>
	);
}

function McpDashboardContent() {
	const searchParams = useSearchParams();
	const [servers, setServers] = useState<McpServer[]>([]);
	const [tools, setTools] = useState<McpTool[]>([]);
	const [traffic, setTraffic] = useState<McpTraffic[]>([]);
	const [toolSearch, setToolSearch] = useState("");
	const [loading, setLoading] = useState(true);
	const [serversUnavailable, setServersUnavailable] = useState(false);
	const [toolsUnavailable, setToolsUnavailable] = useState(false);
	const activeTab = resolveMcpTab(searchParams.get("tab"));
	const showInventory = activeTab === "overview" || activeTab === "tools";
	const query = toolSearch.trim().toLowerCase();
	const visibleTools = query
		? tools.filter((tool) =>
			[tool.name, tool.description, tool.source].some((value) =>
				value?.toLowerCase().includes(query),
			),
		)
		: tools;

	useEffect(() => {
		try {
			const savedTraffic = JSON.parse(localStorage.getItem("mcp_traffic") || "[]");
			if (Array.isArray(savedTraffic)) setTraffic(savedTraffic);
		} catch {
			// Local storage may be blocked or contain an older saved format.
		}
	}, []);

	useEffect(() => {
		if (!showInventory) return;
		const controller = new AbortController();

		async function loadInventory() {
			const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(10_000)]);
			const [serverResult, toolResult] = await Promise.allSettled([
				fetchInventory<McpServer>("/api/go/api/mcp/servers/runtime", signal),
				fetchInventory<McpTool>("/api/go/api/mcp/tools", signal),
			]);
			if (controller.signal.aborted) return;

			if (serverResult.status === "fulfilled") setServers(serverResult.value);
			if (toolResult.status === "fulfilled") setTools(toolResult.value);
			setServersUnavailable(serverResult.status === "rejected");
			setToolsUnavailable(toolResult.status === "rejected");
			setLoading(false);
		}

		void loadInventory();
		const interval = setInterval(loadInventory, 30_000);
		return () => {
			controller.abort();
			clearInterval(interval);
		};
	}, [showInventory]);

	return (
		<div style={{ maxWidth: 1200, margin: "0 auto", padding: "2rem" }}>
			<h1 style={{ fontSize: "2rem", marginBottom: "0.5rem" }}>
				MCP Observability
			</h1>
			<p style={{ color: "#a1a1aa", marginBottom: "2rem" }}>
				Monitor MCP server connections, tool usage, and traffic
			</p>

			{/* Tabs */}
			<div style={{ display: "flex", gap: "1rem", marginBottom: "2rem", flexWrap: "wrap" }}>
				{([["overview", "overview"], ["tools", "tools"], ["traffic", "traffic"], ["enclave", "Enclave & Keys"], ["namespaces", "namespaces"], ["endpoints", "endpoints"], ["policies", "policies"], ["tool-sets", "Tool Sets"], ["scripts", "scripts"], ["connectors", "Connectors"]] as const).map(([tab, label]) => (
					<button
						key={tab}
						aria-pressed={activeTab === tab}
						onClick={() => {
							const url = new URL(window.location.href);
							url.searchParams.set("tab", tab);
							window.history.replaceState(null, "", url);
					}}
						style={{
							padding: "0.5rem 1rem",
							background: activeTab === tab ? "#22c55e" : "#27272a",
							color: activeTab === tab ? "#000" : "#e4e4e7",
							border: "none",
							borderRadius: 6,
							cursor: "pointer",
							fontWeight: 600,
							textTransform: "capitalize",
						}}
					>
						{label}
					</button>
				))}
			</div>

			{showInventory && loading && <p role="status">Loading MCP inventory…</p>}
			{showInventory && toolsUnavailable && <p role="status">Could not refresh MCP tools.</p>}
			{activeTab === "overview" && serversUnavailable && <p role="status">Could not refresh MCP servers.</p>}

			{/* Overview Tab */}
			{activeTab === "overview" && (
				<div>
					{/* Stats */}
					<div
						style={{
							display: "grid",
							gridTemplateColumns: "repeat(auto-fit, minmax(min(100%, 10rem), 1fr))",
							gap: "1rem",
							marginBottom: "2rem",
						}}
					>
						<StatCard
							label="MCP Servers"
							value={loading || serversUnavailable ? "—" : String(servers.length)}
							color="#22c55e"
						/>
						<StatCard
							label="Available Tools"
							value={loading || toolsUnavailable ? "—" : String(tools.length)}
							color="#3b82f6"
						/>
						<StatCard
							label="Total Requests"
							value={traffic.length.toString()}
							color="#f59e0b"
						/>
						<StatCard
							label="Success Rate"
							value={
								traffic.length > 0
									? `${Math.round((traffic.filter((t) => t.status === "success").length / traffic.length) * 100)}%`
									: "N/A"
							}
							color="#22c55e"
						/>
					</div>

					{/* Servers */}
					<section
						style={{
							background: "#18181b",
							borderRadius: 12,
							padding: "1.5rem",
							marginBottom: "1.5rem",
						}}
					>
						<h2 style={{ marginBottom: "1rem" }}>Connected Servers</h2>
						{servers.length === 0 && !loading && !serversUnavailable ? (
							<p style={{ color: "#a1a1aa" }}>No MCP servers connected</p>
						) : (
							<div style={{ display: "grid", gap: "0.75rem" }}>
								{servers.map((server) => (
									<div
										key={server.name}
										style={{
											display: "flex",
											justifyContent: "space-between",
											alignItems: "center",
											padding: "0.75rem",
											background: "#27272a",
											borderRadius: 8,
										}}
									>
										<div>
											<div style={{ fontWeight: 600 }}>{server.name}</div>
											<div style={{ color: "#71717a", fontSize: "0.875rem" }}>
												{server.url}
											</div>
										</div>
										<div
											style={{
												padding: "0.25rem 0.75rem",
												borderRadius: 9999,
												background:
													server.status === "connected"
														? "#22c55e20"
														: "#ef444420",
												color:
													server.status === "connected" ? "#22c55e" : "#ef4444",
												fontSize: "0.75rem",
												fontWeight: 600,
											}}
										>
											{server.status}
										</div>
									</div>
								))}
							</div>
						)}
					</section>

					{/* Recent Traffic */}
					<section
						style={{
							background: "#18181b",
							borderRadius: 12,
							padding: "1.5rem",
						}}
					>
						<h2 style={{ marginBottom: "1rem" }}>Recent Traffic</h2>
						{traffic.length === 0 ? (
							<p style={{ color: "#a1a1aa" }}>No traffic recorded yet</p>
						) : (
							<div style={{ overflowX: "auto" }}>
								<table style={{ width: "100%", borderCollapse: "collapse" }}>
									<thead>
										<tr style={{ borderBottom: "1px solid #27272a" }}>
											<th
												style={{
													padding: "0.75rem",
													textAlign: "left",
													color: "#a1a1aa",
												}}
											>
												Time
											</th>
											<th
												style={{
													padding: "0.75rem",
													textAlign: "left",
													color: "#a1a1aa",
												}}
											>
												Method
											</th>
											<th
												style={{
													padding: "0.75rem",
													textAlign: "left",
													color: "#a1a1aa",
												}}
											>
												Tool
											</th>
											<th
												style={{
													padding: "0.75rem",
													textAlign: "left",
													color: "#a1a1aa",
												}}
											>
												Status
											</th>
											<th
												style={{
													padding: "0.75rem",
													textAlign: "left",
													color: "#a1a1aa",
												}}
											>
												Duration
											</th>
										</tr>
									</thead>
									<tbody>
										{traffic.slice(0, 10).map((entry) => (
											<tr
												key={entry.id}
												style={{ borderBottom: "1px solid #27272a" }}
											>
												<td style={{ padding: "0.75rem", color: "#71717a" }}>
													{new Date(entry.timestamp).toLocaleTimeString()}
												</td>
												<td style={{ padding: "0.75rem" }}>{entry.method}</td>
												<td style={{ padding: "0.75rem" }}>
													{entry.tool || "-"}
												</td>
												<td style={{ padding: "0.75rem" }}>
													<span
														style={{
															color:
																entry.status === "success"
																	? "#22c55e"
																	: entry.status === "error"
																		? "#ef4444"
																		: "#f59e0b",
														}}
													>
														{entry.status}
													</span>
												</td>
												<td style={{ padding: "0.75rem", color: "#71717a" }}>
													{entry.duration}ms
												</td>
											</tr>
										))}
									</tbody>
								</table>
							</div>
						)}
					</section>
				</div>
			)}

			{/* Tools Tab */}
			{activeTab === "tools" && (
				<div>
					<section
						style={{
							background: "#18181b",
							borderRadius: 12,
							padding: "1.5rem",
						}}
					>
						<h2 style={{ marginBottom: "1rem" }}>
							Available MCP Tools{!loading && !toolsUnavailable && ` (${tools.length})`}
						</h2>
						<label className="mb-4 block max-w-sm">
							<span className="mb-1 block text-sm font-medium">Filter tools</span>
							<input
								type="search"
								value={toolSearch}
								onChange={(event) => setToolSearch(event.target.value)}
								className="w-full rounded-md border border-zinc-600 bg-zinc-900 px-3 py-2"
							/>
						</label>
						{!loading && !toolsUnavailable && tools.length === 0 && (
							<p style={{ color: "#a1a1aa" }}>No MCP tools available</p>
						)}
						{tools.length > 0 && visibleTools.length === 0 && (
							<p role="status">No tools match your filter.</p>
						)}
						<div
							style={{
								display: "grid",
								gridTemplateColumns: "repeat(auto-fill, minmax(min(100%, 300px), 1fr))",
								gap: "1rem",
							}}
						>
							{visibleTools.map((tool) => (
								<div
									key={tool.name}
									style={{
										background: "#27272a",
										borderRadius: 8,
										padding: "1rem",
									}}
								>
									<div style={{ fontWeight: 600, marginBottom: "0.25rem", overflowWrap: "anywhere" }}>
										{tool.name}
									</div>
									<div
										style={{
											color: "#a1a1aa",
											fontSize: "0.875rem",
											marginBottom: "0.5rem",
										}}
									>
										{tool.description}
									</div>
									<div style={{ display: "flex", gap: "0.5rem" }}>
										<span
											style={{
												padding: "0.125rem 0.5rem",
												borderRadius: 4,
												background: "#3b82f620",
												color: "#3b82f6",
												fontSize: "0.75rem",
											}}
										>
											{tool.source}
										</span>
										{tool.alwaysOn && (
											<span
												style={{
													padding: "0.125rem 0.5rem",
													borderRadius: 4,
													background: "#22c55e20",
													color: "#22c55e",
													fontSize: "0.75rem",
												}}
											>
												always-on
											</span>
										)}
									</div>
								</div>
							))}
						</div>
					</section>
				</div>
			)}

			{/* Traffic Tab */}
			{activeTab === "traffic" && (
				<div>
					<section
						style={{
							background: "#18181b",
							borderRadius: 12,
							padding: "1.5rem",
						}}
					>
						<div
							style={{
								display: "flex",
								justifyContent: "space-between",
								alignItems: "center",
								marginBottom: "1rem",
							}}
						>
							<h2>MCP Traffic Log</h2>
							<button
								onClick={() => {
									setTraffic([]);
									localStorage.removeItem("mcp_traffic");
								}}
								style={{
									padding: "0.5rem 1rem",
									background: "#27272a",
									border: "1px solid #3f3f46",
									borderRadius: 6,
									color: "#a1a1aa",
									cursor: "pointer",
								}}
							>
								Clear Log
							</button>
						</div>

						{traffic.length === 0 ? (
							<p style={{ color: "#a1a1aa" }}>
								No traffic recorded yet. MCP requests will appear here.
							</p>
						) : (
							<div style={{ overflowX: "auto" }}>
								<table style={{ width: "100%", borderCollapse: "collapse" }}>
									<thead>
										<tr style={{ borderBottom: "1px solid #27272a" }}>
											<th
												style={{
													padding: "0.75rem",
													textAlign: "left",
													color: "#a1a1aa",
												}}
											>
												Time
											</th>
											<th
												style={{
													padding: "0.75rem",
													textAlign: "left",
													color: "#a1a1aa",
												}}
											>
												Method
											</th>
											<th
												style={{
													padding: "0.75rem",
													textAlign: "left",
													color: "#a1a1aa",
												}}
											>
												Server
											</th>
											<th
												style={{
													padding: "0.75rem",
													textAlign: "left",
													color: "#a1a1aa",
												}}
											>
												Tool
											</th>
											<th
												style={{
													padding: "0.75rem",
													textAlign: "left",
													color: "#a1a1aa",
												}}
											>
												Status
											</th>
											<th
												style={{
													padding: "0.75rem",
													textAlign: "left",
													color: "#a1a1aa",
												}}
											>
												Duration
											</th>
										</tr>
									</thead>
									<tbody>
										{traffic.map((entry) => (
											<tr
												key={entry.id}
												style={{ borderBottom: "1px solid #27272a" }}
											>
												<td style={{ padding: "0.75rem", color: "#71717a" }}>
													{new Date(entry.timestamp).toLocaleTimeString()}
												</td>
												<td style={{ padding: "0.75rem" }}>{entry.method}</td>
												<td style={{ padding: "0.75rem" }}>{entry.server}</td>
												<td style={{ padding: "0.75rem" }}>
													{entry.tool || "-"}
												</td>
												<td style={{ padding: "0.75rem" }}>
													<span
														style={{
															color:
																entry.status === "success"
																	? "#22c55e"
																	: entry.status === "error"
																		? "#ef4444"
																		: "#f59e0b",
														}}
													>
														{entry.status}
													</span>
												</td>
												<td style={{ padding: "0.75rem", color: "#71717a" }}>
													{entry.duration}ms
												</td>
											</tr>
										))}
									</tbody>
								</table>
							</div>
						)}
					</section>
				</div>
			)}

			{/* Consolidated feature tabs (mounted views, kernel REST) */}
			{activeTab === "enclave" && <ApiKeysDashboard />}
			{activeTab === "namespaces" && <NamespacesDashboard />}
			{activeTab === "endpoints" && <EndpointsDashboard />}
			{activeTab === "policies" && <PoliciesDashboard />}
			{activeTab === "tool-sets" && <ToolSetsDashboard />}
			{activeTab === "scripts" && <ScriptsDashboard />}
			{activeTab === "connectors" && <ConnectorsDashboard />}
		</div>
	);
}

function StatCard({
	label,
	value,
	color,
}: {
	label: string;
	value: string;
	color: string;
}) {
	return (
		<div
			style={{
				background: "#18181b",
				border: "1px solid #27272a",
				borderRadius: 12,
				padding: "1.5rem",
				textAlign: "center",
			}}
		>
			<div style={{ fontSize: "2rem", fontWeight: 700, color }}>{value}</div>
			<div
				style={{ color: "#a1a1aa", fontSize: "0.875rem", marginTop: "0.25rem" }}
			>
				{label}
			</div>
		</div>
	);
}
