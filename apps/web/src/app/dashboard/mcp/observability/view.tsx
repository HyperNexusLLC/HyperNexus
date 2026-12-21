"use client";

import type { ComponentType } from 'react';
import { Card, CardHeader, CardTitle, CardContent } from "@hypernexus/ui";
import { trpc } from '@/utils/trpc';
import { Loader2, Activity, Clock, AlertTriangle, CheckCircle2 } from "lucide-react";
import SmoothBars from '@/components/charts/SmoothBars';
import { useInterpolatedValues } from '@/components/charts/use-interpolated-values';

type ToolStat = {
    name: string;
    count: number;
    errors: number;
};

type ActivityPoint = {
    toolName: string;
    durationMs: number;
    error: boolean;
    timestamp: number | null;
};

export default function ObservabilityDashboard() {
    const summaryQuery = trpc.logs.summary.useQuery({ limit: 1000 }, { refetchInterval: 5000 });

    const totals = summaryQuery.data?.totals;
    const totalCalls = totals?.totalCalls ?? 0;
    const errorCount = totals?.errorCount ?? 0;
    const errorRate = totals?.errorRate ?? 0;
    const avgDuration = totals?.avgDurationMs ?? 0;
    const successRate = totals?.successRate ?? 100;
    const topTools = (summaryQuery.data?.topTools ?? []) as ToolStat[];
    const recentActivity = (summaryQuery.data?.recentActivity ?? []) as ActivityPoint[];
    // Top Tools bar widths, interpolated at 60fps between the 5s refetches
    // (Robert's dashboard spec, Dec 21 2026) via the shared hook.
    const topToolTargets = topTools
        .slice(0, 5)
        .map((tool) => (totalCalls > 0 ? (tool.count / totalCalls) * 100 : 0));
    const animatedTopToolPcts = useInterpolatedValues(topToolTargets);

    return (
        <div className="p-8 space-y-8">
            <div className="flex justify-between items-center">
                <div>
                    <h1 className="text-3xl font-bold tracking-tight text-white">Observability</h1>
                    <p className="text-zinc-500">
                        Metrics and analytics for MCP tool usage
                    </p>
                </div>
            </div>

            {/* KPI Cards */}
            <div className="grid gap-4 md:grid-cols-4">
                <MetricCard
                    title="Total Calls"
                    value={totalCalls.toString()}
                    icon={Activity}
                    trend="Last 1000 logs"
                />
                <MetricCard
                    title="Error Rate"
                    value={`${errorRate.toFixed(1)}%`}
                    icon={AlertTriangle}
                    color="text-red-500"
                    trend={`${errorCount} errors`}
                />
                <MetricCard
                    title="Avg Latency"
                    value={`${avgDuration}ms`}
                    icon={Clock}
                    color="text-yellow-500"
                />
                <MetricCard
                    title="Success Rate"
                    value={`${successRate.toFixed(1)}%`}
                    icon={CheckCircle2}
                    color="text-green-500"
                />
            </div>

            {/* Charts Area */}
            <div className="grid gap-4 md:grid-cols-2">
                <Card className="bg-zinc-900 border-zinc-800">
                    <CardHeader>
                        <CardTitle className="text-zinc-200">Top Tools by Volume</CardTitle>
                    </CardHeader>
                    <CardContent>
                        {summaryQuery.isLoading ? (
                            <div className="h-64 flex items-center justify-center">
                                <Loader2 className="h-8 w-8 animate-spin text-zinc-500" />
                            </div>
                        ) : (
                            <div className="space-y-4">
                                {topTools.slice(0, 5).map((tool, idx) => (
                                    <div key={`${tool.name}:${idx}`} className="space-y-1">
                                        <div className="flex justify-between text-base">
                                            <span className="text-zinc-100 font-medium">{tool.name}</span>
                                            <span className="text-white font-bold tabular-nums">{tool.count.toLocaleString()} calls</span>
                                        </div>
                                        <div className="h-3.5 bg-zinc-800 rounded-full overflow-hidden">
                                            <div
                                                className="h-full bg-blue-500 rounded-full"
                                                style={{ width: `${animatedTopToolPcts[idx] ?? 0}%` }}
                                            />
                                        </div>
                                    </div>
                                ))}
                                {topTools.length === 0 && <div className="text-zinc-300 text-base text-center py-10">No data available</div>}
                            </div>
                        )}
                    </CardContent>
                </Card>

                <Card className="bg-zinc-900 border-zinc-800">
                    <CardHeader>
                        <CardTitle className="text-zinc-200">Recent Activity</CardTitle>
                    </CardHeader>
                    <CardContent>
                        {recentActivity.length === 0 ? (
                            <div className="h-64 flex items-center justify-center text-base text-zinc-300">No recent activity</div>
                        ) : (
                            <SmoothBars
                                data={recentActivity.slice(0, 20).reverse().map((log) => ({
                                    label: log.toolName,
                                    value: Number(log.durationMs) || 0,
                                    tone: log.error ? ('error' as const) : ('default' as const),
                                    title: `${log.toolName} (${log.durationMs}ms)`,
                                }))}
                                heightPx={208}
                                formatValue={(v) => `${Math.round(v)}ms`}
                                barClassName="bg-blue-500/60 hover:bg-blue-400"
                                errorBarClassName="bg-red-500/60 hover:bg-red-400"
                                labelClassName="text-white"
                                mutedLabelClassName="text-zinc-200"
                            />
                        )}
                    </CardContent>
                </Card>
            </div>
        </div>
    );
}

function MetricCard({
    title,
    value,
    icon: Icon,
    color = "text-blue-500",
    trend,
}: {
    title: string;
    value: string;
    icon: ComponentType<{ className?: string }>;
    color?: string;
    trend?: string;
}) {
    return (
        <Card className="bg-zinc-900 border-zinc-800">
            <CardContent className="p-6">
                <div className="flex items-center justify-between space-y-0 pb-2">
                    <p className="text-base font-semibold text-zinc-100">{title}</p>
                    <Icon className={`h-5 w-5 ${color}`} />
                </div>
                <div className="text-4xl font-extrabold text-white">{value}</div>
                {trend && <p className="text-sm font-medium text-zinc-300 mt-1">{trend}</p>}
            </CardContent>
        </Card>
    );
}
