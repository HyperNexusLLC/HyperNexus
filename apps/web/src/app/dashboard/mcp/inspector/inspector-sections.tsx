"use client";

/**
 * Inspector presentational panels — props-in, JSX-out.
 *
 * Parity note: every control keeps its original title/aria-label and action
 * wording so standard/advanced density can shift later without renaming
 * affordances. No data fetching lives here.
 */

import { Card, CardHeader, CardTitle, CardContent, Button } from "@hypernexus/ui";
import {
    Loader2, Play, Wrench, Search, ChevronRight, Layers, Database,
    ExternalLink, Link2, Activity, ArrowDownToLine, Sparkles, Trash2,
} from "lucide-react";
import { TrafficInspector } from '@/components/TrafficInspector';
import {
    formatRelativeTimestamp,
    type InspectorData,
    type InspectorTool,
    type TelemetryFilter,
    type ToolSelectionTelemetryEvent,
} from './use-inspector-data';

export function InspectorStatCards({ data }: { data: InspectorData }) {
    return (
        <div className="grid grid-cols-1 md:grid-cols-3 gap-4 shrink-0">
            <Card className="bg-zinc-900 border-zinc-800">
                <CardContent className="p-4">
                    <div className="text-xs uppercase tracking-wider text-zinc-500">Aggregated tools</div>
                    <div className="mt-1 text-2xl font-semibold text-white">{data.tools?.length ?? 0}</div>
                </CardContent>
            </Card>
            <Card className="bg-zinc-900 border-zinc-800">
                <CardContent className="p-4">
                    <div className="text-xs uppercase tracking-wider text-zinc-500">Loaded tools</div>
                    <div className="mt-1 text-2xl font-semibold text-white">{data.workingSet.length}</div>
                </CardContent>
            </Card>
            <Card className="bg-zinc-900 border-zinc-800">
                <CardContent className="p-4">
                    <div className="text-xs uppercase tracking-wider text-zinc-500">Hydrated schemas</div>
                    <div className="mt-1 text-2xl font-semibold text-white">{data.workingSet.filter((tool) => tool.hydrated).length}</div>
                </CardContent>
            </Card>
        </div>
    );
}

export function ToolListSidebar({ data }: { data: InspectorData }) {
    return (
        <Card className="col-span-3 bg-zinc-900 border-zinc-800 flex flex-col overflow-hidden">
            <CardHeader className="pb-3 border-b border-zinc-800">
                <div className="space-y-3">
                    <CardTitle className="text-sm font-medium text-zinc-400 flex items-center gap-2">
                        <Search className="h-4 w-4" /> Available Tools
                    </CardTitle>
                    <input
                        value={data.toolFilter}
                        onChange={(e) => data.setToolFilter(e.target.value)}
                        placeholder="Filter tools..."
                        title="Filter aggregated tools by name, description, or server"
                        aria-label="Filter inspector tool list"
                        className="w-full bg-zinc-950 border border-zinc-800 rounded-md px-3 py-2 text-xs text-white focus:ring-1 focus:ring-blue-500 outline-none"
                    />
                </div>
            </CardHeader>
            <CardContent className="p-0 flex-1 overflow-y-auto">
                {data.isLoadingTools ? (
                    <div className="flex justify-center p-8">
                        <Loader2 className="h-6 w-6 animate-spin text-zinc-500" />
                    </div>
                ) : (
                    <div className="divide-y divide-zinc-800/50">
                        {data.filteredTools.map((tool, idx) => (
                            <button
                                type="button"
                                key={`${tool.server ?? ''}:${tool.name}:${idx}`}
                                onClick={() => data.selectTool(tool)}
                                title={`Select ${tool.name} from ${tool.server ?? 'unknown server'} for inspection`}
                                aria-label={`Select tool ${tool.name}`}
                                className={`w-full text-left p-3 text-sm hover:bg-zinc-800 transition-colors flex items-center justify-between group ${data.selectedTool?.name === tool.name ? 'bg-blue-900/20 text-blue-400 border-l-2 border-l-blue-500' : 'text-zinc-300'
                                    }`}
                            >
                                <div className="truncate pr-2">
                                    <div className="font-mono">{tool.name}</div>
                                    <div className="text-xs text-zinc-500 truncate flex items-center gap-2">
                                        <span>{tool.server ?? 'unknown'}</span>
                                        {data.loadedToolNames.has(tool.name) ? <span className="text-emerald-400">• loaded</span> : null}
                                        {data.hydratedToolNames.has(tool.name) ? <span className="text-purple-400">• schema</span> : null}
                                    </div>
                                </div>
                                <ChevronRight className={`h-4 w-4 text-zinc-600 group-hover:text-zinc-400 ${data.selectedTool?.name === tool.name ? 'text-blue-500' : ''
                                    }`} />
                            </button>
                        ))}
                        {data.filteredTools.length === 0 && (
                            <div className="p-4 text-xs text-zinc-500 text-center">
                                No tools match "{data.toolFilter}".
                            </div>
                        )}
                    </div>
                )}
            </CardContent>
        </Card>
    );
}

export function ExecutionPane({ data }: { data: InspectorData }) {
    const selectedTool = data.selectedTool;

    return (
        <Card className="col-span-6 bg-zinc-900 border-zinc-800 flex flex-col overflow-hidden">
            {selectedTool ? (
                <>
                    <CardHeader className="pb-4 border-b border-zinc-800">
                        <div className="flex justify-between items-start">
                            <div>
                                <CardTitle className="text-xl font-mono text-white flex items-center gap-2">
                                    <Wrench className="h-5 w-5 text-purple-500" />
                                    {selectedTool.name}
                                </CardTitle>
                                <p className="text-sm text-zinc-400 mt-1">{selectedTool.description}</p>
                                <div className="mt-3 flex flex-wrap gap-2 text-[10px] uppercase tracking-wider">
                                    <span className="bg-zinc-800 px-2 py-1 rounded text-zinc-400">{selectedTool.server}</span>
                                    <span className={`px-2 py-1 rounded ${data.selectedIsLoaded ? 'bg-emerald-500/10 text-emerald-300 border border-emerald-500/20' : 'bg-zinc-800 text-zinc-500'}`}>
                                        {data.selectedIsLoaded ? 'loaded' : 'not loaded'}
                                    </span>
                                    <span className={`px-2 py-1 rounded ${data.selectedIsHydrated ? 'bg-purple-500/10 text-purple-300 border border-purple-500/20' : 'bg-zinc-800 text-zinc-500'}`}>
                                        {data.selectedIsHydrated ? 'schema hydrated' : 'metadata only'}
                                    </span>
                                    <span className={`px-2 py-1 rounded ${data.selectedIsAlwaysLoaded ? 'bg-cyan-500/10 text-cyan-300 border border-cyan-500/20' : 'bg-zinc-800 text-zinc-500'}`}>
                                        {data.selectedIsAlwaysLoaded ? 'always on' : 'standard'}
                                    </span>
                                </div>
                            </div>
                            <div className="flex flex-wrap justify-end gap-2">
                                <Button
                                    onClick={data.handleCopySelectedToolLink}
                                    variant="outline"
                                    title="Copy a shareable inspector URL with this tool preselected"
                                    aria-label={`Copy inspector link for ${selectedTool.name}`}
                                    className="border-zinc-700 text-zinc-300 hover:bg-zinc-800"
                                >
                                    <Link2 className="mr-2 h-4 w-4" />
                                    Copy link
                                </Button>
                                <Button
                                    onClick={() => data.loadMutation.mutate({ name: selectedTool.name })}
                                    disabled={data.loadMutation.isPending}
                                    variant="outline"
                                    title="Load this tool into the active session working set"
                                    aria-label={`Load tool ${selectedTool.name}`}
                                    className="border-zinc-700 text-zinc-300 hover:bg-zinc-800"
                                >
                                    Load
                                </Button>
                                <Button
                                    onClick={() => data.schemaMutation.mutate({ name: selectedTool.name })}
                                    disabled={data.schemaMutation.isPending}
                                    variant="outline"
                                    title="Hydrate and fetch full input schema for this tool"
                                    aria-label={`Hydrate schema for ${selectedTool.name}`}
                                    className="border-zinc-700 text-zinc-300 hover:bg-zinc-800"
                                >
                                    <Database className="mr-2 h-4 w-4" />
                                    Schema
                                </Button>
                                <Button
                                    onClick={() => data.unloadMutation.mutate({ name: selectedTool.name })}
                                    disabled={data.unloadMutation.isPending || !data.selectedIsLoaded}
                                    variant="outline"
                                    title="Unload this tool from the current working set"
                                    aria-label={`Unload tool ${selectedTool.name}`}
                                    className="border-zinc-700 text-zinc-300 hover:bg-zinc-800"
                                >
                                    Unload
                                </Button>
                                <Button
                                    onClick={() => data.toggleAlwaysLoaded(selectedTool.name)}
                                    disabled={data.setPreferencesMutation.isPending || data.setDbAlwaysOnMutation.isPending}
                                    variant="outline"
                                    title="Keep this tool warm so it is reloaded automatically into the session working set"
                                    aria-label={`${data.selectedIsAlwaysLoaded ? 'Disable' : 'Enable'} always-on loading for ${selectedTool.name}`}
                                    className={data.selectedIsAlwaysLoaded ? "border-cyan-500/30 text-cyan-200 bg-cyan-500/10 hover:bg-cyan-500/20" : "border-cyan-700/50 text-cyan-500 hover:bg-cyan-950/30"}
                                >
                                    {data.selectedIsAlwaysLoaded ? 'Disable always-on' : 'Enable always-on'}
                                </Button>
                                <Button
                                    onClick={data.handleRun}
                                    disabled={data.runMutation.isPending || !data.parsedArgs.ok}
                                    title="Execute the selected tool with the JSON arguments below"
                                    aria-label={`Run tool ${selectedTool.name}`}
                                    className="bg-green-600 hover:bg-green-500"
                                >
                                    {data.runMutation.isPending ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : <Play className="mr-2 h-4 w-4" />}
                                    Run Tool
                                </Button>
                            </div>
                        </div>
                    </CardHeader>
                    <CardContent className="flex-1 overflow-y-auto p-6 space-y-6">
                        <div className="space-y-2">
                            <label htmlFor="tool-args-json" className="text-xs text-zinc-500 uppercase font-bold">Arguments (JSON)</label>
                            <div className="relative">
                                <textarea
                                    id="tool-args-json"
                                    value={data.argsJson}
                                    onChange={(e) => data.setArgsJson(e.target.value)}
                                    title="JSON arguments payload passed to the selected tool"
                                    aria-label="Tool execution JSON arguments"
                                    className={`w-full h-40 bg-zinc-950 border rounded-md p-4 font-mono text-sm text-zinc-300 focus:ring-1 focus:ring-blue-500 outline-none resize-none ${data.parsedArgs.ok ? 'border-zinc-800' : 'border-red-900/50'}`}
                                />
                                <div className="absolute top-2 right-2 text-[10px] text-zinc-600 bg-zinc-900 px-2 py-1 rounded border border-zinc-800">
                                    {data.parsedArgs.ok ? 'JSON Valid' : 'JSON Invalid'}
                                </div>
                            </div>
                            {!data.parsedArgs.ok && (
                                <div className="text-xs text-red-400">{data.parsedArgs.error}</div>
                            )}
                            {data.selectedToolSchema && (
                                <div className="text-xs text-zinc-500">
                                    Expected keys: <code className="bg-zinc-800 px-1 rounded">{JSON.stringify(((data.selectedToolSchema as { properties?: Record<string, unknown> }).properties ? Object.keys((data.selectedToolSchema as { properties?: Record<string, unknown> }).properties || {}) : []))}</code>
                                </div>
                            )}
                        </div>

                        <div className="space-y-2">
                            <label htmlFor="tool-schema-preview" className="text-xs text-zinc-500 uppercase font-bold">Schema Preview</label>
                            <div id="tool-schema-preview" className="bg-zinc-950 border border-zinc-800 rounded-md p-4 font-mono text-xs text-zinc-300 overflow-auto max-h-[240px]">
                                <pre>{JSON.stringify(data.selectedToolSchema ?? { type: 'object', properties: {} }, null, 2)}</pre>
                            </div>
                        </div>

                        <div className="space-y-2 flex-1 flex flex-col min-h-0">
                            <label htmlFor="tool-exec-result" className="text-xs text-zinc-500 uppercase font-bold">Execution Result</label>
                            <div id="tool-exec-result" className={`flex-1 bg-zinc-950 border border-zinc-800 rounded-md p-4 font-mono text-sm overflow-auto min-h-[200px] ${data.result?.error ? 'text-red-400 border-red-900/30' : 'text-green-400'
                                }`}>
                                {data.result ? (
                                    <pre>{JSON.stringify(data.result, null, 2)}</pre>
                                ) : (
                                    <span className="text-zinc-600 italic">Waiting for execution...</span>
                                )}
                            </div>
                        </div>
                    </CardContent>
                </>
            ) : (
                <div className="h-full flex flex-col items-center justify-center text-zinc-500 space-y-4">
                    <div className="w-16 h-16 bg-zinc-800/50 rounded-full flex items-center justify-center">
                        <Search className="h-8 w-8 text-zinc-600" />
                    </div>
                    <p className="text-lg">Select a tool to inspect</p>
                </div>
            )}
        </Card>
    );
}

export function WorkingSetPanel({ data }: { data: InspectorData }) {
    return (
        <Card className="col-span-3 bg-zinc-900 border-zinc-800 flex flex-col overflow-hidden">
            <CardHeader className="pb-3 border-b border-zinc-800">
                <CardTitle className="text-sm font-medium text-zinc-400 flex items-center gap-2">
                    <Layers className="h-4 w-4" /> Session Working Set
                </CardTitle>
            </CardHeader>
            <CardContent className="p-0 flex-1 overflow-y-auto">
                {data.workingSet.length > 0 ? (
                    <div className="divide-y divide-zinc-800/50">
                        {data.workingSet.map((tool, idx) => (
                            <div key={`${tool.name}:${idx}`} className="p-3 space-y-2">
                                <div className="font-mono text-xs text-zinc-200 break-all">{tool.name}</div>
                                <div className="flex flex-wrap gap-2 text-[10px] uppercase tracking-wider">
                                    <span className="bg-zinc-800 px-2 py-0.5 rounded text-zinc-400">loaded</span>
                                    {tool.hydrated ? (
                                        <span className="bg-purple-500/10 border border-purple-500/20 px-2 py-0.5 rounded text-purple-300">schema</span>
                                    ) : null}
                                    {(data.alwaysLoadedTools.has(tool.name) || data.dbAlwaysOnTools.has(tool.name)) ? (
                                        <span className="bg-cyan-500/10 border border-cyan-500/20 px-2 py-0.5 rounded text-cyan-300">always on</span>
                                    ) : null}
                                </div>
                                <div className="flex gap-2">
                                    <Button
                                        onClick={() => data.selectTool(data.toolList.find((item) => item.name === tool.name) ?? null)}
                                        variant="outline"
                                        title={`Focus ${tool.name} in the inspector`}
                                        aria-label={`Focus loaded tool ${tool.name}`}
                                        className="flex-1 border-zinc-700 text-zinc-300 hover:bg-zinc-800"
                                    >
                                        Focus
                                    </Button>
                                    <Button
                                        onClick={() => data.unloadMutation.mutate({ name: tool.name })}
                                        variant="outline"
                                        title={`Unload ${tool.name} from the working set`}
                                        aria-label={`Unload loaded tool ${tool.name}`}
                                        className="flex-1 border-zinc-700 text-zinc-300 hover:bg-zinc-800"
                                    >
                                        Unload
                                    </Button>
                                </div>
                            </div>
                        ))}
                    </div>
                ) : (
                    <div className="p-4 text-xs text-zinc-500 text-center">
                        No tools loaded yet. Use search or the left panel to build a working set.
                    </div>
                )}
            </CardContent>
        </Card>
    );
}

function TelemetryEventCard({ event }: { event: ToolSelectionTelemetryEvent }) {
    return (
        <div className="rounded-lg border border-zinc-800 bg-zinc-950/60 p-3 space-y-2">
            <div className="flex items-center justify-between gap-3">
                <div className="flex items-center gap-2 min-w-0">
                    {event.type === 'search' ? <Sparkles className="h-4 w-4 text-blue-400" /> : null}
                    {event.type === 'load' ? <ArrowDownToLine className="h-4 w-4 text-emerald-400" /> : null}
                    {event.type === 'hydrate' ? <Database className="h-4 w-4 text-purple-400" /> : null}
                    {event.type === 'unload' ? <Layers className="h-4 w-4 text-zinc-400" /> : null}
                    <span className="text-xs uppercase tracking-wider text-zinc-300">{event.type}</span>
                    <span className={`text-[10px] px-2 py-0.5 rounded border ${event.status === 'success' ? 'border-emerald-500/20 bg-emerald-500/10 text-emerald-300' : 'border-red-500/20 bg-red-500/10 text-red-300'}`}>
                        {event.status}
                    </span>
                </div>
                <span className="text-[10px] text-zinc-500">{formatRelativeTimestamp(event.timestamp)}</span>
            </div>

            {event.query ? <div className="text-xs text-zinc-400 break-all">query: <span className="text-zinc-200">{event.query}</span></div> : null}
            {event.toolName ? <div className="text-xs text-zinc-400 break-all">tool: <span className="font-mono text-zinc-200">{event.toolName}</span></div> : null}
            {typeof event.resultCount === 'number' ? <div className="text-xs text-zinc-400">results: <span className="text-zinc-200">{event.resultCount}</span></div> : null}
            {event.topResultName ? <div className="text-xs text-zinc-400 break-all">top result: <span className="font-mono text-zinc-200">{event.topResultName}</span></div> : null}
            {event.topMatchReason ? <div className="text-xs text-zinc-400">why: <span className="text-zinc-200">{event.topMatchReason}</span></div> : null}
            {event.source ? <div className="text-xs text-zinc-500">source: {event.source}</div> : null}
            {event.evictedTools && event.evictedTools.length > 0 ? (
                <div className="text-xs text-amber-300 break-all">evicted: {event.evictedTools.join(', ')}</div>
            ) : null}
            {event.message ? <div className="text-xs text-zinc-500 break-all">{event.message}</div> : null}
        </div>
    );
}

export function TelemetryPanel({ data }: { data: InspectorData }) {
    return (
        <Card className="bg-zinc-900 border-zinc-800 overflow-hidden">
            <CardHeader className="pb-3 border-b border-zinc-800 flex flex-row items-center justify-between gap-3">
                <div>
                    <CardTitle className="text-white text-base flex items-center gap-2">
                        <Activity className="h-4 w-4 text-emerald-400" />
                        Search & working-set telemetry
                    </CardTitle>
                    <p className="text-xs text-zinc-500 mt-1">Correlate discovery, loads, schema hydration, and evictions without leaving the execution surface.</p>
                </div>
                <div className="flex items-center gap-2">
                    <select
                        value={data.telemetryFilter}
                        onChange={(event) => data.setTelemetryFilter(event.target.value as TelemetryFilter)}
                        title="Filter telemetry to specific event types or errors"
                        aria-label="Telemetry event filter"
                        className="bg-zinc-950 border border-zinc-800 rounded-md px-3 py-2 text-xs text-zinc-300 outline-none"
                    >
                        <option value="all">All events</option>
                        <option value="search">Searches</option>
                        <option value="load">Loads</option>
                        <option value="hydrate">Hydrations</option>
                        <option value="unload">Unloads</option>
                        <option value="errors">Errors</option>
                    </select>
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        disabled={data.clearTelemetryMutation.isPending || data.telemetry.length === 0}
                        onClick={() => data.clearTelemetryMutation.mutate()}
                        title="Clear the current telemetry history shown in this panel"
                        aria-label="Clear inspector telemetry history"
                        className="border-zinc-700 text-zinc-300 hover:bg-zinc-800"
                    >
                        {data.clearTelemetryMutation.isPending ? <Loader2 className="mr-2 h-3.5 w-3.5 animate-spin" /> : <Trash2 className="mr-2 h-3.5 w-3.5" />}
                        Clear
                    </Button>
                </div>
            </CardHeader>
            <CardContent className="p-4">
                <div className="grid gap-3 lg:grid-cols-2">
                    {data.filteredTelemetry.length > 0 ? (
                        data.filteredTelemetry.map((event) => (
                            <TelemetryEventCard key={event.id} event={event} />
                        ))
                    ) : (
                        <div className="rounded-lg border border-dashed border-zinc-800 p-6 text-sm text-zinc-500 text-center lg:col-span-2">
                            No telemetry events match the current filter yet.
                        </div>
                    )}
                </div>
            </CardContent>
        </Card>
    );
}

export function RouterTrafficPanel() {
    return (
        <Card className="bg-zinc-900 border-zinc-800 overflow-hidden">
            <CardHeader className="pb-3 border-b border-zinc-800 flex flex-row items-center justify-between">
                <div>
                    <CardTitle className="text-white text-base">Router traffic</CardTitle>
                    <p className="text-xs text-zinc-500 mt-1">Borrowing the good idea from mcp-use: keep RPC visibility close to the execution surface.</p>
                </div>
                <a
                    href="/dashboard/inspector"
                    title="Open the global inspector for broader traffic and runtime diagnostics"
                    aria-label="Open global inspector"
                    className="inline-flex items-center gap-1 text-xs text-zinc-400 hover:text-white"
                >
                    Open global inspector
                    <ExternalLink className="h-3.5 w-3.5" />
                </a>
            </CardHeader>
            <CardContent className="p-0">
                <div className="min-h-[420px]">
                    <TrafficInspector />
                </div>
            </CardContent>
        </Card>
    );
}

// Re-export for callers that only need the tool type from the sections module.
export type { InspectorTool };
