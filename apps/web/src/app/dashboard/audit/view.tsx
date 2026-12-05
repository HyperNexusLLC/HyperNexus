"use client";

import React, { useState } from 'react';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "@hypernexus/ui";
import { Button } from "@hypernexus/ui";
import { Input } from "@hypernexus/ui";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@hypernexus/ui";
import { useState } from 'react';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "@tormentnexus/ui";
import { Button } from "@tormentnexus/ui";
import { Input } from "@tormentnexus/ui";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@tormentnexus/ui";
import { FileText, Search, RefreshCcw } from "lucide-react";
import { toast } from 'sonner';
import { filterAuditLogs } from "./audit-filter";

function formatTime(timestamp: number | string) {
    const d = new Date(timestamp);
    if (isNaN(d.getTime())) return String(timestamp);
    return d.toLocaleString([], { 
        month: 'short', 
        day: '2-digit',
        hour12: false, 
        hour: '2-digit', 
        minute: '2-digit', 
        second: '2-digit' 
    });
}

export default function AuditDashboard() {
    const [searchQuery, setSearchQuery] = useState("");
    const [limit, setLimit] = useState(100);
    const [auditLogs, setAuditLogs] = useState<any[]>([]);
    const [isFetching, setIsFetching] = useState(false);

    // Fetch audit entries via REST: the kernel's tRPC audit.list
    // procedure is not supported natively (it errors -32601), while
    // /api/audit serves the local file-backed audit log. Kernel entries
    // use userId/result/resource/metadata; map them onto the table's
    // agentId/level/details fields.
    const refetch = React.useCallback(async () => {
        setIsFetching(true);
        try {
            const r = await fetch(`/api/go/api/audit?limit=${limit}`);
            const body = await r.json().catch(() => null);
            const entries = (body?.data ?? []) as any[];
            setAuditLogs(
                entries.map((e, i) => ({
                    ...e,
                    id: e.id ?? `${e.timestamp ?? "audit"}-${i}`,
                    agentId: e.agentId ?? e.userId ?? "system",
                    level: e.level ?? e.result ?? "info",
                    details: e.details ?? { resource: e.resource, ...(e.metadata ?? {}) },
                })),
            );
        } catch {
            setAuditLogs([]);
        } finally {
            setIsFetching(false);
        }
    }, [limit]);

    React.useEffect(() => {
        void refetch();
    }, [refetch]);

    const handleRefresh = async () => {
        await refetch();
        toast.success("Audit trail refreshed");
    };

    // Filter audit logs client-side
    const typedAuditLogs = auditLogs;
    const filteredLogs = filterAuditLogs(typedAuditLogs, searchQuery);

    return (
        <div className="p-8 space-y-8 h-full overflow-y-auto w-full max-w-[1200px] mx-auto">
            {/* Header */}
            <div className="flex justify-between items-center">
                <div>
                    <h1 className="text-3xl font-bold tracking-tight text-white flex items-center gap-3">
                        <FileText className="h-8 w-8 text-indigo-500" />
                        System Audit
                    </h1>
                    <p className="text-zinc-500 mt-1">
                        Cryptographic and system-level audit trail of critical operational events.
                    </p>
                </div>
                <Button 
                    onClick={handleRefresh} 
                    disabled={isFetching}
                    variant="outline" 
                    className="border-zinc-700 hover:bg-zinc-800"
                >
                    <RefreshCcw className={`mr-2 h-4 w-4 ${isFetching ? 'animate-spin' : ''}`} /> 
                    Refresh
                </Button>
            </div>

            {/* Main Content Area */}
            <Card className="bg-zinc-900 border-zinc-800 overflow-hidden">
                 <CardHeader className="pb-4 bg-zinc-950/50 border-b border-zinc-800">
                    <div className="flex items-center gap-4">
                        <div className="relative flex-1 max-w-md">
                            <label htmlFor="audit-filter" className="sr-only" title="Filter the audit trail by action, agent, level, or details without reloading from the kernel">
                                Filter audit events
                            </label>
                            <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-zinc-500" />
                            <Input
                                id="audit-filter"
                                data-testid="audit-filter"
                                aria-label="Filter audit events by action, agent, level, or details"
                                title="Type to narrow the audit trail by action, agent/source, level, or details. Clearing the filter restores the full list."
                                placeholder="Filter by action, level, or agent..."
                                value={searchQuery}
                                onChange={(e) => setSearchQuery(e.target.value)}
                                className="w-full pl-9 bg-zinc-900 border-zinc-800 text-white"
                            />
                        </div>
                        <div className="flex items-center gap-2 text-sm text-zinc-500 ml-auto">
                            <span aria-live="polite">Showing {filteredLogs.length} of {typedAuditLogs.length} events</span>
                        </div>
                    </div>
                </CardHeader>
                <div className="overflow-x-auto">
                    <Table>
                        <TableHeader className="bg-zinc-950">
                            <TableRow className="border-zinc-800 hover:bg-transparent">
                                <TableHead className="w-[180px] text-zinc-400">Time</TableHead>
                                <TableHead className="w-[100px] text-zinc-400">Level</TableHead>
                                <TableHead className="w-[150px] text-zinc-400">Agent/Source</TableHead>
                                <TableHead className="w-[200px] text-zinc-400">Action</TableHead>
                                <TableHead className="text-zinc-400">Details</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {filteredLogs.length === 0 ? (
                                <TableRow>
                                    <TableCell colSpan={5} className="h-32 text-center text-zinc-500">
                                        {typedAuditLogs.length === 0
                                            ? "No audit records found."
                                            : <>No audit records match &ldquo;{searchQuery.trim()}&rdquo;.</>}
                                    </TableCell>
                                </TableRow>
                            ) : (
                                filteredLogs.map((log: any, index: number) => {
                                    // Make level colored based on severity
                                    const levelColors: Record<string, string> = {
                                        info: 'text-blue-400',
                                        warn: 'text-yellow-400',
                                        error: 'text-red-400',
                                        critical: 'text-red-500 font-bold',
                                        security: 'text-purple-400 font-bold'
                                    };
                                    const levelStyle = levelColors[log.level?.toLowerCase()] || 'text-zinc-400';

                                    // Format details
                                    let detailsText = '';
                                    if (typeof log.details === 'string') {
                                        detailsText = log.details;
                                    } else if (log.details) {
                                        detailsText = JSON.stringify(log.details);
                                        if (detailsText === '{}') detailsText = '';
                                    }

                                    return (
                                        <TableRow key={log.id || index} className="border-zinc-800/50 hover:bg-zinc-800/30">
                                            <TableCell className="font-mono text-xs text-zinc-500 whitespace-nowrap">
                                                {formatTime(log.timestamp)}
                                            </TableCell>
                                            <TableCell className={`font-mono text-xs uppercase ${levelStyle}`}>
                                                {log.level || 'INFO'}
                                            </TableCell>
                                            <TableCell className="font-mono text-xs text-zinc-300 truncate max-w-[150px]">
                                                {log.agentId || 'system'}
                                            </TableCell>
                                            <TableCell className="font-medium text-xs text-zinc-200 truncate max-w-[200px]" title={log.action}>
                                                {log.action}
                                            </TableCell>
                                            <TableCell className="text-xs text-zinc-400 truncate max-w-[400px]" title={detailsText}>
                                                {detailsText || <span className="text-zinc-700 italic">No additional details</span>}
                                            </TableCell>
                                        </TableRow>
                                    );
                                })
                            )}
                        </TableBody>
                    </Table>
                </div>
            </Card>
        </div>
    );
}
