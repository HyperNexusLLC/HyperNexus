"use client";

import type { FormEvent } from "react";
import { useMemo, useState } from "react";
import { productBrand } from "@/lib/product-brand";
import {
	Button,
	Card,
	CardContent,
	CardHeader,
	CardTitle,
} from "@hypernexus/ui";
import { Loader2 } from "lucide-react";
import { toast } from "sonner";
import { trpc } from "@/utils/trpc";
import { buildBulkImportServers } from "@/lib/mcp-import";
import type {
	AggregatedServer,
	BulkImportClassification,
	BulkImportMutationResult,
	ManagedServerHealth,
	ManagedServerMetadata,
	ServerConfigInput,
} from "./mcp-types";

export function maskValue(value?: string | null): string {
	if (!value) {
		return "none";
	}

	if (value.length <= 8) {
		return "\u2022".repeat(value.length);
	}

	return `${value.slice(0, 4)}${"\u2022".repeat(Math.min(Math.max(value.length - 8, 4), 12))}${value.slice(-4)}`;
}

export function StatusBadge({ status }: { status: string }): React.JSX.Element {
	const normalized = status.toLowerCase();
	let tone = "border-zinc-700 bg-zinc-800 text-zinc-400";

	if (
		normalized === "connected" ||
		normalized === "active" ||
		normalized === "ready" ||
		normalized === "configured"
	) {
		tone = "border-emerald-500/20 bg-emerald-500/10 text-emerald-300";
	} else if (
		normalized.includes("pending") ||
		normalized.includes("cold") ||
		normalized.includes("starting")
	) {
		tone = "border-amber-500/20 bg-amber-500/10 text-amber-300";
	} else if (
		normalized.includes("error") ||
		normalized.includes("failed") ||
		normalized.includes("dead")
	) {
		tone = "border-red-500/20 bg-red-500/10 text-red-300";
	}

	return (
		<span
			className={`inline-flex items-center rounded-full border px-2 py-0.5 text-[10px] uppercase tracking-wider ${tone}`}
		>
			{status}
		</span>
	);
}

export function ServerInspectionPanel({
	server,
	runtime,
	health,
	onClose,
}: {
	server?: ManagedServerMetadata;
	runtime?: AggregatedServer;
	health?: ManagedServerHealth;
	onClose: () => void;
}): React.JSX.Element {
	return (
		<Card className="border-zinc-700 border-l-4 border-l-cyan-500 bg-zinc-900">
			<CardHeader className="flex flex-row items-start justify-between gap-4">
				<div>
					<CardTitle className="text-base text-white">
						Inspect downstream MCP server
					</CardTitle>
					<p className="mt-1 text-sm text-zinc-500">
						Review the effective transport config, cached-vs-runtime posture,
						and current health counters without leaving the control plane.
					</p>
				</div>
				<Button
					variant="ghost"
					size="sm"
					onClick={onClose}
					title="Close server inspection panel"
					aria-label="Close server inspection panel"
					className="text-zinc-500 hover:text-white"
				>
					Close
				</Button>
			</CardHeader>
			<CardContent>
				{!server ? (
					<div className="rounded-lg border border-dashed border-zinc-800 p-6 text-sm text-zinc-500">
						Loading server details…
					</div>
				) : (
					<div className="space-y-4">
						<div className="flex flex-wrap items-start justify-between gap-4">
							<div>
								<div className="text-lg font-semibold text-white">
									{server.name}
								</div>
								<div className="mt-1 text-sm text-zinc-400">
									Transport{" "}
									<span className="font-medium text-white">
										{server.type ?? "STDIO"}
									</span>
								</div>
							</div>
							<div className="flex flex-wrap gap-2">
								<StatusBadge status={server._meta?.status ?? "pending"} />
								{runtime ? (
									<StatusBadge
										status={runtime.runtimeState ?? runtime.status}
									/>
								) : null}
							</div>
						</div>

						<div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
							<div className="rounded-lg border border-zinc-800 bg-zinc-950/60 p-4 text-sm">
								<div className="text-xs uppercase tracking-wider text-zinc-500">
									Runtime
								</div>
								<div className="mt-2 space-y-1 text-zinc-300">
									<div>
										Runtime state:{" "}
										<span className="font-semibold text-white">
											{runtime?.runtimeState ?? runtime?.status ?? "unknown"}
										</span>
									</div>
									<div>
										Warmup:{" "}
										<span className="font-semibold text-white">
											{runtime?.warmupState ?? "idle"}
										</span>
									</div>
									<div>
										Advertised source:{" "}
										<span className="font-semibold text-white">
											{runtime?.advertisedSource ?? "unknown"}
										</span>
									</div>
									<div>
										Advertised tools:{" "}
										<span className="font-semibold text-white">
											{String(
												runtime?.advertisedToolCount ??
													runtime?.metadataToolCount ??
													0,
											)}
										</span>
									</div>
								</div>
							</div>
							<div className="rounded-lg border border-zinc-800 bg-zinc-950/60 p-4 text-sm">
								<div className="text-xs uppercase tracking-wider text-zinc-500">
									Connection
								</div>
								<div className="mt-2 space-y-1 text-zinc-300">
									<div>
										Command:{" "}
										<span className="font-mono text-xs text-white">
											{server.command ?? "n/a"}
										</span>
									</div>
									<div>
										URL:{" "}
										<span className="break-all font-mono text-xs text-white">
											{server.url ?? "n/a"}
										</span>
									</div>
									<div>
										Last runtime connect:{" "}
										<span className="font-semibold text-white">
											{runtime?.lastConnectedAt ?? "never"}
										</span>
									</div>
								</div>
							</div>
							<div className="rounded-lg border border-zinc-800 bg-zinc-950/60 p-4 text-sm">
								<div className="text-xs uppercase tracking-wider text-zinc-500">
									Metadata
								</div>
								<div className="mt-2 space-y-1 text-zinc-300">
									<div>
										Status:{" "}
										<span className="font-semibold text-white">
											{String(server._meta?.status ?? "pending")}
										</span>
									</div>
									<div>
										Source:{" "}
										<span className="font-semibold text-white">
											{String(server._meta?.metadataSource ?? "none")}
										</span>
									</div>
									<div>
										Cached tools:{" "}
										<span className="font-semibold text-white">
											{String(server._meta?.toolCount ?? 0)}
										</span>
									</div>
									<div>
										Last binary load:{" "}
										<span className="font-semibold text-white">
											{String(
												server._meta?.lastSuccessfulBinaryLoadAt ?? "never",
											)}
										</span>
									</div>
								</div>
							</div>
							<div className="rounded-lg border border-zinc-800 bg-zinc-950/60 p-4 text-sm">
								<div className="text-xs uppercase tracking-wider text-zinc-500">
									Health
								</div>
								<div className="mt-2 space-y-1 text-zinc-300">
									<div>
										Status:{" "}
										<span className="font-semibold text-white">
											{health?.status ?? "unknown"}
										</span>
									</div>
									<div>
										Crash count:{" "}
										<span className="font-semibold text-white">
											{health?.crashCount ?? 0}
										</span>
									</div>
									<div>
										Max attempts:{" "}
										<span className="font-semibold text-white">
											{health?.maxAttempts ?? 0}
										</span>
									</div>
								</div>
							</div>
							<div className="rounded-lg border border-zinc-800 bg-zinc-950/60 p-4 text-sm">
								<div className="text-xs uppercase tracking-wider text-zinc-500">
									Description
								</div>
								<div className="mt-2 text-zinc-300">
									{server.description ?? "No description provided."}
								</div>
								{runtime?.lastError ? (
									<div className="mt-3 rounded border border-rose-500/20 bg-rose-500/10 p-3 text-xs text-rose-100">
										<div className="font-semibold text-white">
											Latest runtime error
										</div>
										<div className="mt-1 break-words">{runtime.lastError}</div>
									</div>
								) : null}
							</div>
						</div>

						<div className="grid gap-4 xl:grid-cols-2">
							<div className="rounded-lg border border-zinc-800 bg-zinc-950/60 p-4">
								<div className="text-xs uppercase tracking-wider text-zinc-500">
									Args
								</div>
								<pre className="mt-2 whitespace-pre-wrap break-all font-mono text-xs text-zinc-300">
									{JSON.stringify(server.args ?? [], null, 2)}
								</pre>
							</div>
							<div className="rounded-lg border border-zinc-800 bg-zinc-950/60 p-4">
								<div className="text-xs uppercase tracking-wider text-zinc-500">
									Environment
								</div>
								<pre className="mt-2 whitespace-pre-wrap break-all font-mono text-xs text-zinc-300">
									{JSON.stringify(server.env ?? {}, null, 2)}
								</pre>
							</div>
							<div className="rounded-lg border border-zinc-800 bg-zinc-950/60 p-4">
								<div className="text-xs uppercase tracking-wider text-zinc-500">
									Headers
								</div>
								<pre className="mt-2 whitespace-pre-wrap break-all font-mono text-xs text-zinc-300">
									{JSON.stringify(server.headers ?? {}, null, 2)}
								</pre>
							</div>
							<div className="rounded-lg border border-zinc-800 bg-zinc-950/60 p-4">
								<div className="text-xs uppercase tracking-wider text-zinc-500">
									Sensitive fields
								</div>
								<div className="mt-2 space-y-1 text-sm text-zinc-300">
									<div>
										Bearer token:{" "}
										<span className="font-mono text-xs text-white">
											{maskValue(server.bearerToken)}
										</span>
									</div>
									<div>
										Description:{" "}
										<span className="text-white">
											{server.description ?? "none"}
										</span>
									</div>
								</div>
							</div>
						</div>
					</div>
				)}
			</CardContent>
		</Card>
	);
}

export function AddServerForm({ onDone }: { onDone: () => void }): React.JSX.Element {
	const mcpServersClient = trpc.mcpServers as any;
	const [formData, setFormData] = useState<ServerConfigInput>({
		name: "",
		type: "STDIO",
		command: "npx",
		args: "",
		url: "",
		bearerToken: "",
		headers: "",
		env: "",
	});

	const createMutation = mcpServersClient.create.useMutation({
		onSuccess: () => {
			toast.success("Server added successfully");
			onDone();
		},
		onError: (error: any) => {
			toast.error(error.message);
		},
	});

	function handleSubmit(event: FormEvent<HTMLFormElement>) {
		event.preventDefault();

		let parsedEnv: Record<string, string> = {};
		if (formData.env.trim()) {
			try {
				parsedEnv = JSON.parse(formData.env) as Record<string, string>;
			} catch {
				toast.error("Environment variables must be valid JSON");
				return;
			}
		}

		let parsedHeaders: Record<string, string> = {};
		if (formData.headers.trim()) {
			try {
				parsedHeaders = JSON.parse(formData.headers) as Record<string, string>;
			} catch {
				toast.error("Headers must be valid JSON");
				return;
			}
		}

		createMutation.mutate({
			name: formData.name,
			type: formData.type,
			command: formData.type === "STDIO" ? formData.command : undefined,
			args:
				formData.type === "STDIO"
					? formData.args.split(" ").filter(Boolean)
					: undefined,
			url: formData.type === "STDIO" ? undefined : formData.url.trim(),
			bearerToken:
				formData.type === "STDIO"
					? undefined
					: formData.bearerToken.trim() || undefined,
			headers: formData.type === "STDIO" ? undefined : parsedHeaders,
			env: parsedEnv,
			metadataStrategy: "auto",
		});
	}

	return (
		<Card className="bg-zinc-900 border-zinc-700 border-l-4 border-l-blue-600">
			<CardHeader className="flex flex-row items-start justify-between">
				<div>
					<CardTitle className="text-white text-base">
						Add downstream MCP server
					</CardTitle>
					<p className="text-sm text-zinc-500 mt-1">
						Register another MCP endpoint under {productBrand.name}’s aggregated
						router.
					</p>
				</div>
				<Button
					variant="ghost"
					size="sm"
					onClick={onDone}
					title="Close add-server form"
					aria-label="Close add-server form"
					className="text-zinc-500 hover:text-white"
				>
					Close
				</Button>
			</CardHeader>
			<CardContent>
				<form onSubmit={handleSubmit} className="space-y-4">
					<div>
						<label className="block text-xs uppercase tracking-wider text-zinc-500 mb-1.5">
							Server name
						</label>
						<input
							required
							value={formData.name}
							onChange={(event) =>
								setFormData((current) => ({
									...current,
									name: event.target.value,
								}))
							}
							title="Unique display name used for this downstream MCP server"
							aria-label="MCP server name"
							className="w-full rounded-md border border-zinc-800 bg-zinc-950 p-2.5 text-sm text-white outline-none focus:ring-1 focus:ring-blue-500"
							placeholder="github"
						/>
					</div>

					<div>
						<label className="block text-xs uppercase tracking-wider text-zinc-500 mb-1.5">
							Connection type
						</label>
						<select
							value={formData.type}
							onChange={(event) =>
								setFormData((current) => ({
									...current,
									type: event.target.value as ServerConfigInput["type"],
								}))
							}
							title="Transport used to connect to the downstream MCP server"
							aria-label="MCP server connection type"
							className="w-full rounded-md border border-zinc-800 bg-zinc-950 p-2.5 text-sm text-white outline-none focus:ring-1 focus:ring-blue-500"
						>
							<option value="STDIO">STDIO</option>
							<option value="SSE">SSE</option>
							<option value="STREAMABLE_HTTP">STREAMABLE_HTTP</option>
						</select>
					</div>

					{formData.type === "STDIO" ? (
						<div className="grid grid-cols-1 gap-4 md:grid-cols-3">
							<div>
								<label className="block text-xs uppercase tracking-wider text-zinc-500 mb-1.5">
									Command
								</label>
								<input
									required
									value={formData.command}
									onChange={(event) =>
										setFormData((current) => ({
											...current,
											command: event.target.value,
										}))
									}
									title="Executable command used to launch the downstream MCP server"
									aria-label="MCP server command"
									className="w-full rounded-md border border-zinc-800 bg-zinc-950 p-2.5 text-sm text-white outline-none focus:ring-1 focus:ring-blue-500"
								/>
							</div>
							<div className="md:col-span-2">
								<label className="block text-xs uppercase tracking-wider text-zinc-500 mb-1.5">
									Args
								</label>
								<input
									value={formData.args}
									onChange={(event) =>
										setFormData((current) => ({
											...current,
											args: event.target.value,
										}))
									}
									title="Command arguments for the server process, separated by spaces"
									aria-label="MCP server command arguments"
									className="w-full rounded-md border border-zinc-800 bg-zinc-950 p-2.5 text-sm text-white outline-none focus:ring-1 focus:ring-blue-500"
									placeholder="-y @modelcontextprotocol/server-memory"
								/>
							</div>
						</div>
					) : (
						<>
							<div>
								<label className="block text-xs uppercase tracking-wider text-zinc-500 mb-1.5">
									URL
								</label>
								<input
									required
									value={formData.url}
									onChange={(event) =>
										setFormData((current) => ({
											...current,
											url: event.target.value,
										}))
									}
									title="Remote MCP endpoint URL"
									aria-label="MCP server URL"
									className="w-full rounded-md border border-zinc-800 bg-zinc-950 p-2.5 text-sm text-white outline-none focus:ring-1 focus:ring-blue-500"
									placeholder="https://example.com/mcp"
								/>
							</div>

							<div className="grid grid-cols-1 gap-4 md:grid-cols-2">
								<div>
									<label className="block text-xs uppercase tracking-wider text-zinc-500 mb-1.5">
										Bearer token
									</label>
									<input
										value={formData.bearerToken}
										onChange={(event) =>
											setFormData((current) => ({
												...current,
												bearerToken: event.target.value,
											}))
										}
										title="Optional bearer token used for remote MCP authentication"
										aria-label="MCP server bearer token"
										className="w-full rounded-md border border-zinc-800 bg-zinc-950 p-2.5 text-sm text-white outline-none focus:ring-1 focus:ring-blue-500"
										placeholder="Optional bearer token"
									/>
								</div>
								<div>
									<label className="block text-xs uppercase tracking-wider text-zinc-500 mb-1.5">
										Headers
									</label>
									<textarea
										value={formData.headers}
										onChange={(event) =>
											setFormData((current) => ({
												...current,
												headers: event.target.value,
											}))
										}
										title="Optional request headers as a JSON object"
										aria-label="MCP server headers JSON"
										className="h-24 w-full rounded-md border border-zinc-800 bg-zinc-950 p-2.5 text-sm text-white outline-none focus:ring-1 focus:ring-blue-500"
										placeholder='{"Authorization":"Bearer ..."}'
									/>
								</div>
							</div>
						</>
					)}

					<div>
						<label className="block text-xs uppercase tracking-wider text-zinc-500 mb-1.5">
							Environment variables
						</label>
						<textarea
							value={formData.env}
							onChange={(event) =>
								setFormData((current) => ({
									...current,
									env: event.target.value,
								}))
							}
							title="Optional environment variables as a JSON object"
							aria-label="MCP server environment variables JSON"
							className="h-24 w-full rounded-md border border-zinc-800 bg-zinc-950 p-2.5 text-sm text-white outline-none focus:ring-1 focus:ring-blue-500"
							placeholder='{"API_KEY":"secret"}'
						/>
					</div>

					<div className="rounded-md border border-zinc-800 bg-zinc-950/60 p-3 text-xs text-zinc-400">
						New servers use{" "}
						<span className="font-semibold text-white">Auto</span> discovery by
						default. If you ever need to force a clean rediscovery, use the{" "}
						<span className="font-semibold text-white">Clear cache</span> button
						on the server card.
					</div>

					<div className="flex justify-end">
						<Button
							type="submit"
							disabled={createMutation.isPending}
							title={`Register this downstream MCP server in ${productBrand.name}`}
							aria-label="Add downstream MCP server"
							className="bg-blue-600 hover:bg-blue-500 text-white"
						>
							{createMutation.isPending ? (
								<Loader2 className="mr-2 h-4 w-4 animate-spin" />
							) : null}
							Add Server
						</Button>
					</div>
				</form>
			</CardContent>
		</Card>
	);
}

export function classifyImportNames(
	importedNames: string[],
	existingServerNames: string[],
): BulkImportClassification {
	const existingNames = new Set(
		existingServerNames.map((name) => name.trim()).filter(Boolean),
	);

	return importedNames.reduce<BulkImportClassification>(
		(result, name) => {
			if (existingNames.has(name)) {
				result.updatingNames.push(name);
			} else {
				result.newNames.push(name);
			}

			return result;
		},
		{ newNames: [], updatingNames: [] },
	);
}

export function BulkImportForm({
	onDone,
	existingServerNames,
}: {
	onDone: () => void;
	existingServerNames: string[];
}): React.JSX.Element {
	const [jsonConfig, setJsonConfig] = useState("");
	const [lastImportedNames, setLastImportedNames] = useState<string[]>([]);

	const preview = useMemo(() => {
		if (!jsonConfig.trim()) {
			return null;
		}

		try {
			return {
				data: buildBulkImportServers(jsonConfig),
				error: null,
			} as const;
		} catch (error) {
			return {
				data: null,
				error: error instanceof Error ? error.message : "Invalid JSON",
			} as const;
		}
	}, [jsonConfig]);

	const importClassification = useMemo(() => {
		if (!preview?.data) {
			return null;
		}

		return classifyImportNames(preview.data.importedNames, existingServerNames);
	}, [existingServerNames, preview]);

	const importMutation = trpc.mcpServers.bulkImport.useMutation({
		onSuccess: (data: BulkImportMutationResult) => {
			const importedCount = Array.isArray(data)
				? data.length
				: typeof data === "object" &&
						data !== null &&
						typeof data.imported === "number"
					? data.imported
					: 0;

			const importedPreview =
				lastImportedNames.length > 0
					? ` ${lastImportedNames.slice(0, 3).join(", ")}${lastImportedNames.length > 3 ? `, +${lastImportedNames.length - 3} more` : ""}.`
					: "";

			toast.success(
				`Imported ${importedCount} server${importedCount === 1 ? "" : "s"}.${importedPreview}`,
			);
			onDone();
		},
		onError: (error) => {
			toast.error(error.message);
		},
	});

	function handleImport(event: FormEvent<HTMLFormElement>) {
		event.preventDefault();

		try {
			const { servers, importedNames } = buildBulkImportServers(jsonConfig);

			setLastImportedNames(importedNames);
			importMutation.mutate(servers);
		} catch (error) {
			const message = error instanceof Error ? error.message : "Invalid JSON";
			toast.error(message);
		}
	}

	return (
		<Card className="bg-zinc-900 border-zinc-700 border-l-4 border-l-purple-600">
			<CardHeader className="flex flex-row items-start justify-between">
				<div>
					<CardTitle className="text-white text-base">
						Bulk import MCP config
					</CardTitle>
					<p className="text-sm text-zinc-500 mt-1">
						Import existing client configs and fold them into {productBrand.name}’s
						router.
					</p>
				</div>
				<Button
					variant="ghost"
					size="sm"
					onClick={onDone}
					title="Close bulk import form"
					aria-label="Close bulk import form"
					className="text-zinc-500 hover:text-white"
				>
					Close
				</Button>
			</CardHeader>
			<CardContent>
				<form onSubmit={handleImport} className="space-y-4">
					<textarea
						value={jsonConfig}
						onChange={(event) => setJsonConfig(event.target.value)}
						title="Paste MCP JSON or JSONC config to preview and import server entries"
						aria-label="Bulk MCP config input"
						className="h-56 w-full rounded-md border border-zinc-800 bg-zinc-950 p-2.5 text-sm text-white outline-none focus:ring-1 focus:ring-purple-500"
						placeholder='{ "mcpServers": { "memory": { "command": "npx", "args": ["-y", "@modelcontextprotocol/server-memory"] } } }'
					/>
					<div className="rounded-md border border-zinc-800 bg-zinc-950/60 p-3 text-xs text-zinc-400">
						Paste a full MCP config, JSONC with comments/trailing commas, or
						just the raw{" "}
						<span className="font-semibold text-white">mcpServers</span> object.
					</div>
					<div className="rounded-md border border-zinc-800 bg-zinc-950/60 p-3 text-xs text-zinc-400">
						Imports currently{" "}
						<span className="font-semibold text-white">
							merge by server name
						</span>
						: matching names are updated, untouched servers stay in place.
					</div>
					{preview ? (
						preview.error ? (
							<div className="rounded-md border border-red-500/30 bg-red-500/10 p-3 text-xs text-red-200">
								{preview.error}
							</div>
						) : (
							<div className="rounded-md border border-emerald-500/20 bg-emerald-500/10 p-3 text-xs text-emerald-100 space-y-2">
								<div>
									Previewing{" "}
									<span className="font-semibold text-white">
										{preview.data.servers.length}
									</span>{" "}
									server{preview.data.servers.length === 1 ? "" : "s"}.
								</div>
								{importClassification ? (
									<div className="space-y-2">
										{importClassification.newNames.length > 0 ? (
											<div className="space-y-1.5">
												<div className="text-[11px] uppercase tracking-wider text-emerald-200/80">
													New servers · {importClassification.newNames.length}
												</div>
												<div className="flex flex-wrap gap-2">
													{importClassification.newNames
														.slice(0, 8)
														.map((name) => (
															<span
																key={`new-${name}`}
																className="rounded-full border border-emerald-400/20 bg-zinc-950/50 px-2 py-1 text-[11px] text-emerald-100"
															>
																{name}
															</span>
														))}
													{importClassification.newNames.length > 8 ? (
														<span className="rounded-full border border-zinc-700 bg-zinc-950/50 px-2 py-1 text-[11px] text-zinc-300">
															+{importClassification.newNames.length - 8} more
														</span>
													) : null}
												</div>
											</div>
										) : null}
										{importClassification.updatingNames.length > 0 ? (
											<div className="space-y-1.5">
												<div className="text-[11px] uppercase tracking-wider text-amber-200/80">
													Updating existing ·{" "}
													{importClassification.updatingNames.length}
												</div>
												<div className="flex flex-wrap gap-2">
													{importClassification.updatingNames
														.slice(0, 8)
														.map((name) => (
															<span
																key={`updating-${name}`}
																className="rounded-full border border-amber-400/20 bg-zinc-950/50 px-2 py-1 text-[11px] text-amber-100"
															>
																{name}
															</span>
														))}
													{importClassification.updatingNames.length > 8 ? (
														<span className="rounded-full border border-zinc-700 bg-zinc-950/50 px-2 py-1 text-[11px] text-zinc-300">
															+{importClassification.updatingNames.length - 8}{" "}
															more
														</span>
													) : null}
												</div>
											</div>
										) : null}
									</div>
								) : null}
							</div>
						)
					) : null}
					<div className="flex justify-end">
						<Button
							type="submit"
							disabled={importMutation.isPending || Boolean(preview?.error)}
							title={`Import all valid server definitions from this config into ${productBrand.name}`}
							aria-label="Import MCP server configuration"
							className="bg-purple-600 hover:bg-purple-500 text-white"
						>
							{importMutation.isPending ? (
								<Loader2 className="mr-2 h-4 w-4 animate-spin" />
							) : null}
							Import
						</Button>
					</div>
				</form>
			</CardContent>
		</Card>
	);
}
