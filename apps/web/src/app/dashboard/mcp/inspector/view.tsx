"use client";

/**
 * Inspector composition shell.
 *
 * Data lives in `use-inspector-data.ts`; presentational panels live in
 * `inspector-sections.tsx`. Default export name `InspectorDashboard` is
 * imported by `tool-surface-tabs.tsx` and `mcp/page.tsx` — do not rename.
 */

import { Suspense } from 'react';
import { useInspectorData } from './use-inspector-data';
import {
    InspectorStatCards,
    ToolListSidebar,
    ExecutionPane,
    WorkingSetPanel,
    TelemetryPanel,
    RouterTrafficPanel,
} from './inspector-sections';

function InspectorDashboardContent() {
    const data = useInspectorData();
    const serverFocus = data.searchParams.get('server');

    return (
        <div className="p-8 space-y-8 h-full flex flex-col">
            <div className="flex justify-between items-center shrink-0">
                <div>
                    <h1 className="text-3xl font-bold tracking-tight text-white">Inspector</h1>
                    <p className="text-zinc-500">
                        Inspect tools, manage the session working set, and watch live router traffic with less guesswork and more receipts
                    </p>
                    {serverFocus ? (
                        <p className="mt-2 text-xs uppercase tracking-wider text-cyan-300">
                            Server focus: {serverFocus}
                        </p>
                    ) : null}
                </div>
            </div>

            <InspectorStatCards data={data} />

            <div className="grid grid-cols-12 gap-6 min-h-0">
                <ToolListSidebar data={data} />
                <ExecutionPane data={data} />
                <WorkingSetPanel data={data} />
            </div>

            <TelemetryPanel data={data} />
            <RouterTrafficPanel />
        </div>
    );
}

export default function InspectorDashboard() {
    return (
        <Suspense fallback={<div className="p-8 text-sm text-zinc-500">Loading inspector…</div>}>
            <InspectorDashboardContent />
        </Suspense>
    );
}
