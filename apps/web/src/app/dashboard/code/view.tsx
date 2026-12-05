'use client';

import { useEffect, useState } from 'react';
import { Card } from '@hypernexus/ui';
import { Input } from '@hypernexus/ui';
import { Button } from '@hypernexus/ui';
import { ScrollArea } from '@hypernexus/ui';
import { toast } from 'sonner';

interface RepoSymbol { name: string; type: string; containerName?: string; fileName: string; line: number }

// lsp.* tRPC is unsupported by the Go kernel; code intelligence is served
// by the kernel RepoGraph REST surface (/api/code/symbols, /api/repograph).
async function searchSymbols(term: string): Promise<RepoSymbol[]> {
    const response = await fetch(`/api/go/api/code/symbols?query=${encodeURIComponent(term)}&limit=100`);
    const payload = await response.json().catch(() => null) as { success?: boolean; data?: unknown; error?: unknown } | null;
    if (!response.ok || payload?.success === false) throw new Error(typeof payload?.error === 'string' ? payload.error : `kernel returned ${response.status}`);
    if (!Array.isArray(payload?.data)) return [];
    return payload.data.flatMap((raw) => {
        if (!raw || typeof raw !== 'object') return [];
        const row = raw as Record<string, unknown>;
        const path = typeof row.path === 'string' ? row.path : '';
        return [{
            name: typeof row.name === 'string' ? row.name : 'unknown',
            type: typeof row.type === 'string' ? row.type : 'symbol',
            containerName: typeof row.package === 'string' && row.package ? row.package : undefined,
            fileName: path.split('/').pop() ?? path,
            line: typeof row.lineStart === 'number' ? row.lineStart : 0,
        }];
    });
}

function fileStem(path: string): string {
    const base = path.split('/').pop() ?? path;
    return base.replace(/\.[^.]+$/, '');
}
import { trpc } from '@/utils/trpc';
import { useState } from 'react';
import { Card } from '@tormentnexus/ui';
import { Input } from '@tormentnexus/ui';
import { Button } from '@tormentnexus/ui';
import { ScrollArea } from '@tormentnexus/ui';

export default function CodeDashboard() {
    const [filePath, setFilePath] = useState('go/internal/httpapi/server.go');
    const [query, setQuery] = useState('');
    const [results, setResults] = useState<RepoSymbol[] | undefined>(undefined);
    const [error, setError] = useState<string | null>(null);
    const [isPending, setIsPending] = useState(false);
    const [indexing, setIndexing] = useState(false);
    const [reloadToken, setReloadToken] = useState(0);

    const term = query || fileStem(filePath);
    useEffect(() => {
        if (!term) { setResults([]); return; }
        let cancelled = false;
        setIsPending(true);
        searchSymbols(term)
            .then((rows) => { if (!cancelled) { setResults(rows); setError(null); } })
            .catch((err: unknown) => { if (!cancelled) { setError(err instanceof Error ? err.message : String(err)); setResults([]); } })
            .finally(() => { if (!cancelled) setIsPending(false); });
        return () => { cancelled = true; };
    }, [term, reloadToken]);

    const indexMutation = {
        isPending: indexing,
        mutate: () => {
            setIndexing(true);
            fetch('/api/go/api/repograph/build', { method: 'POST' })
                .then(() => { toast.success('RepoGraph rebuilt'); setReloadToken((n) => n + 1); })
                .catch((err: unknown) => toast.error(`Re-index failed: ${err instanceof Error ? err.message : String(err)}`))
                .finally(() => setIndexing(false));
        },
    };

    return (
        <div className="p-6 space-y-6 h-full flex flex-col">
            <div className="flex justify-between items-center">
                <div>
                    <h1 className="text-3xl font-bold tracking-tight text-blue-400">Code Intelligence</h1>
                    <p className="text-muted-foreground">LSP Symbol Navigation & Search</p>
                </div>
                <Button
                    onClick={() => indexMutation.mutate()}
                    disabled={indexMutation.isPending}
                    variant="outline"
                >
                    {indexMutation.isPending ? 'Indexing...' : 'Re-Index Project'}
                </Button>
            </div>

            <Card className="p-4 flex gap-4 bg-gray-800 border-gray-700">
                <div className="flex-1">
                    <label className="text-xs text-gray-400 mb-1 block">File Path (Relative to Root)</label>
                    <Input
                        value={filePath}
                        onChange={(e) => { setFilePath(e.target.value); setQuery(''); }}
                        className="bg-gray-900 border-gray-600 font-mono text-sm"
                    />
                </div>
                <div className="flex-1">
                    <label className="text-xs text-gray-400 mb-1 block">Search Symbols (Global)</label>
                    <Input
                        value={query}
                        onChange={(e) => setQuery(e.target.value)}
                        className="bg-gray-900 border-gray-600 font-mono text-sm"
                        placeholder="e.g. MCPServer"
                    />
                </div>
            </Card>

            <Card className="flex-1 min-h-0 bg-gray-800 border-gray-700 overflow-hidden flex flex-col">
                <div className="p-3 border-b border-gray-700 bg-gray-900/50">
                    <h3 className="font-semibold text-sm text-gray-300">
                        {query ? `Search Results for "${query}"` : `Symbols in ${filePath}`}
                    </h3>
                </div>

                <ScrollArea className="flex-1 p-4">
                    {isPending && <div className="text-gray-500 animate-pulse">Loading symbols...</div>}

                    {!isPending && error && (
                        <div className="text-red-400 italic">Code search unavailable — {error}</div>
                    )}

                    {!isPending && !error && (!results || results.length === 0) && (
                        <div className="text-gray-500 italic">No symbols found. Try indexing the project.</div>
                    )}

                    <div className="space-y-2">
                        {Array.isArray(results) && results.map((symbol, idx) => (
                            <div key={idx} className="flex items-center justify-between p-2 rounded hover:bg-gray-700/50 group border border-transparent hover:border-gray-600 transition-colors">
                                <div className="flex items-center gap-3">
                                    <span className={`text-xs px-1.5 py-0.5 rounded border ${symbol.type === 'function' ? 'bg-blue-900/30 text-blue-400 border-blue-800' :
                                        symbol.type === 'type' ? 'bg-yellow-900/30 text-yellow-400 border-yellow-800' :
                                            'bg-gray-800 text-gray-400 border-gray-700'
                                        }`}>
                                        {symbol.type}
                                    </span>
                                    <span className="font-mono text-sm text-gray-200">
                                        {symbol.containerName ? <span className="text-gray-500">{symbol.containerName}.</span> : ''}
                                        {symbol.name}
                                    </span>
                                </div>
                                <div className="text-xs text-gray-500 font-mono opacity-50 group-hover:opacity-100">
                                    {symbol.fileName}:{symbol.line}
                                </div>
                            </div>
                        ))}
                    </div>
                </ScrollArea>
            </Card>
        </div>
    );
}

