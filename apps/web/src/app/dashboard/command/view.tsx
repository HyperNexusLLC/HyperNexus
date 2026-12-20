"use client";

import React, { useState } from 'react';
import { Card, CardHeader, CardTitle, CardContent, Badge, Button, ScrollArea } from "@hypernexus/ui";
import { Terminal, Play, Loader2, ChevronRight, Search, Trash2 } from "lucide-react";
import { toast } from 'sonner';
import { toArray } from '@/lib/shape-safe';

type CommandResult = {
    input: string;
    output: string | null;
    error: unknown;
    handled: boolean;
    timestamp: number;
};

export default function CommandDashboard() {
    const [input, setInput] = useState('');
    const [history, setHistory] = useState<CommandResult[]>([]);
    const [historyIndex, setHistoryIndex] = useState(-1);
    const [filter, setFilter] = useState('');

    // Commands via REST: tRPC commands.* is not supported natively
    // (-32601). The local command registry is currently empty, and
    // execute returns 503 while the upstream handler is unavailable.
    // /help, /clear and unrecognized /-commands are answered locally
    // (see handleLocalCommand) so they never bounce off that 503.
    const [commands, setCommands] = useState<Array<{ name: string; description?: string }>>([]);
    const [executing, setExecuting] = useState(false);

    React.useEffect(() => {
        let cancelled = false;
        fetch("/api/go/api/commands")
            .then((r) => r.json())
            .then((body) => { if (!cancelled) setCommands(toArray(body) as Array<{ name: string; description?: string }>); })
            .catch(() => { if (!cancelled) setCommands([]); });
        return () => { cancelled = true; };
    }, []);

    // REPL-local handling. /help and /clear are the REPL's own commands;
    // an unrecognized /-command is answered here in plain language. Only
    // recognized kernel commands and free text go to the kernel execute
    // endpoint - everything else used to die there as a raw 503.
    const pushLocal = (input: string, output: string) => {
        setHistory(prev => [{
            input,
            output,
            error: null,
            handled: true,
            timestamp: Date.now(),
        }, ...prev]);
    };

    const handleLocalCommand = (trimmed: string): boolean => {
        const name = (trimmed.split(/\s+/)[0] ?? '').toLowerCase();
        if (name === '/clear') {
            setHistory([]);
            return true;
        }
        if (name === '/help') {
            const lines = [
                'REPL built-ins:',
                '  /help   - show this help',
                '  /clear  - clear the REPL history',
                '',
            ];
            if (commands.length > 0) {
                lines.push('Kernel commands:');
                for (const c of commands) {
                    lines.push('  /' + c.name + (c.description ? ' - ' + c.description : ''));
                }
            } else {
                lines.push('Kernel commands: none registered right now. The kernel command registry is empty (its command-execution core is offline), so no kernel slash commands can run yet.');
            }
            lines.push('', 'Anything without a leading / is sent to the kernel as free text.');
            pushLocal(trimmed, lines.join('\n'));
            return true;
        }
        if (trimmed.startsWith('/')) {
            const known = commands.some(c => ('/' + c.name).toLowerCase() === name);
            if (!known) {
                pushLocal(trimmed, 'Unknown command ' + name + '. Type /help to see what is available.');
                return true;
            }
        }
        return false;
    };

    const executeCommand = async (trimmed: string) => {
        setExecuting(true);
        try {
            const r = await fetch("/api/go/api/commands/execute", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ input: trimmed }),
            });
            const body = await r.json().catch(() => null);
            const result = body?.data ?? body ?? {};
            if (!r.ok) {
                toast.error(`Command failed: kernel returned ${r.status} (command execution unavailable).`);
                setHistory(prev => [{
                    input: trimmed,
                    output: null,
                    error: `kernel returned ${r.status}`,
                    handled: false,
                    timestamp: Date.now(),
                }, ...prev]);
                return;
            }
            setHistory(prev => [{
                input: trimmed,
                output: result.output ?? null,
                error: result.error ?? null,
                handled: Boolean(result.handled),
                timestamp: Date.now(),
            }, ...prev]);
        } catch (err) {
            toast.error(`Command failed: ${err instanceof Error ? err.message : String(err)}`);
        } finally {
            setExecuting(false);
        }
    };

    const handleExecute = () => {
        const trimmed = input.trim();
        if (!trimmed || executing) return;
        setHistoryIndex(-1);
        setInput('');
        if (handleLocalCommand(trimmed)) return;
        void executeCommand(trimmed);
    };

    const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
        if (e.key === 'Enter') {
            handleExecute();
            return;
        }
        // Navigate command history with arrow keys.
        if (e.key === 'ArrowUp') {
            e.preventDefault();
            const next = Math.min(historyIndex + 1, history.length - 1);
            setHistoryIndex(next);
            if (history[next]) setInput(history[next].input);
        }
        if (e.key === 'ArrowDown') {
            e.preventDefault();
            const next = Math.max(historyIndex - 1, -1);
            setHistoryIndex(next);
            setInput(next === -1 ? '' : (history[next]?.input ?? ''));
        }
    };

    const filteredCommands = commands.filter(
        cmd => !filter || cmd.name.toLowerCase().includes(filter.toLowerCase()) || cmd.description?.toLowerCase().includes(filter.toLowerCase())
    );

    return (
        <div className="p-8 space-y-8">
            <div>
                <h1 className="text-3xl font-bold tracking-tight text-white flex items-center gap-3">
                    <Terminal className="h-8 w-8 text-emerald-500" />
                    Command Center
                </h1>
                <p className="text-zinc-500 mt-2">
                    Execute slash commands and inspect available command handlers registered with TormentNexus Core.
                </p>
            </div>

            <div className="grid gap-8 lg:grid-cols-2">
                {/* Left: Available Commands */}
                <div className="space-y-4">
                    <div className="flex items-center justify-between">
                        <h2 className="text-sm font-bold text-zinc-400 uppercase tracking-widest">Available Commands</h2>
                        <Badge variant="secondary" className="text-xs">
                            {filteredCommands.length} of {commands.length}
                        </Badge>
                    </div>

                    {/* Filter */}
                    <div className="relative">
                        <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-zinc-500 pointer-events-none" />
                        <input
                            type="text"
                            value={filter}
                            onChange={e => setFilter(e.target.value)}
                            placeholder="Filter commands…"
                            className="w-full bg-zinc-900 border border-zinc-800 rounded-md pl-9 pr-3 py-2 text-sm text-white placeholder:text-zinc-600 focus:outline-none focus:ring-1 focus:ring-emerald-500"
                        />
                    </div>

                    <ScrollArea className="h-[420px]">
                        {filteredCommands.length === 0 ? (
                            <div className="text-center p-8 text-zinc-600 text-sm border border-dashed border-zinc-800 rounded-lg">
                                {filter ? 'No commands match the filter.' : 'No commands registered.'}
                            </div>
                        ) : (
                            <div className="space-y-2 pr-2">
                                {filteredCommands.map(cmd => (
                                    <button
                                        key={cmd.name}
                                        onClick={() => setInput(`/${cmd.name} `)}
                                        className="w-full text-left p-3 rounded-lg bg-zinc-900 border border-zinc-800 hover:border-emerald-500/50 hover:bg-zinc-800 transition-colors group"
                                    >
                                        <div className="flex items-center justify-between">
                                            <span className="font-mono text-sm text-emerald-400 group-hover:text-emerald-300">
                                                /{cmd.name}
                                            </span>
                                            <ChevronRight className="h-3.5 w-3.5 text-zinc-600 group-hover:text-zinc-400" />
                                        </div>
                                        {cmd.description && (
                                            <p className="text-xs text-zinc-500 mt-1">{cmd.description}</p>
                                        )}
                                    </button>
                                ))}
                            </div>
                        )}
                    </ScrollArea>
                </div>

                {/* Right: REPL */}
                <div className="space-y-4">
                    <div className="flex items-center justify-between">
                        <h2 className="text-sm font-bold text-zinc-400 uppercase tracking-widest">Command REPL</h2>
                        {history.length > 0 && (
                            <Button
                                variant="ghost"
                                size="sm"
                                className="text-zinc-600 hover:text-red-400 h-7 px-2"
                                onClick={() => setHistory([])}
                            >
                                <Trash2 className="h-3.5 w-3.5 mr-1" />
                                Clear
                            </Button>
                        )}
                    </div>

                    {/* Input row */}
                    <div className="flex gap-2">
                        <div className="flex-1 flex items-center bg-zinc-900 border border-zinc-800 rounded-lg px-3 focus-within:ring-1 focus-within:ring-emerald-500 focus-within:border-emerald-500/50">
                            <span className="text-emerald-500 text-sm font-mono mr-2 select-none">$</span>
                            <input
                                type="text"
                                value={input}
                                onChange={e => setInput(e.target.value)}
                                onKeyDown={handleKeyDown}
                                placeholder="Type a command (e.g. /help) or free text…"
                                className="flex-1 bg-transparent py-2.5 text-sm font-mono text-white placeholder:text-zinc-600 outline-none"
                                autoComplete="off"
                                spellCheck={false}
                            />
                        </div>
                        <Button
                            onClick={handleExecute}
                            disabled={!input.trim() || executing}
                            className="bg-emerald-600 hover:bg-emerald-500 text-white px-4 shrink-0"
                        >
                            {executing ? (
                                <Loader2 className="h-4 w-4 animate-spin" />
                            ) : (
                                <Play className="h-4 w-4" />
                            )}
                        </Button>
                    </div>

                    {/* Output history */}
                    <ScrollArea className="h-[360px]">
                        {history.length === 0 ? (
                            <div className="flex flex-col items-center justify-center h-32 text-zinc-600 text-sm border border-dashed border-zinc-800 rounded-lg">
                                <Terminal className="h-8 w-8 mb-2 opacity-30" />
                                Command output will appear here
                            </div>
                        ) : (
                            <div className="space-y-3 pr-2">
                                {history.map((entry, i) => (
                                    <Card key={i} className={`bg-zinc-950 border ${entry.handled ? 'border-zinc-800' : 'border-yellow-900/50'}`}>
                                        <CardContent className="p-3 space-y-2">
                                            {/* Input echo */}
                                            <div className="flex items-center gap-2">
                                                <span className="text-emerald-500 font-mono text-xs select-none">$</span>
                                                <span className="font-mono text-sm text-zinc-300">{entry.input}</span>
                                                {!entry.handled && (
                                                    <Badge variant="outline" className="ml-auto text-yellow-500 border-yellow-700 text-[10px]">
                                                        Unhandled
                                                    </Badge>
                                                )}
                                            </div>
                                            {/* Output */}
                                            {entry.output != null && (
                                                <pre className="text-xs font-mono text-zinc-400 whitespace-pre-wrap break-words bg-black/40 rounded p-2 max-h-48 overflow-y-auto">
                                                    {entry.output}
                                                </pre>
                                            )}
                                            {/* Error */}
                                            {entry.error != null && (
                                                <pre className="text-xs font-mono text-red-400 whitespace-pre-wrap bg-red-950/20 rounded p-2">
                                                    {String(entry.error)}
                                                </pre>
                                            )}
                                        </CardContent>
                                    </Card>
                                ))}
                            </div>
                        )}
                    </ScrollArea>
                </div>
            </div>
        </div>
    );
}
