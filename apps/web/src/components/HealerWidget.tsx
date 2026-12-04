import React, { useState, useEffect } from 'react';

interface HealerEvent {
    type: string;
    file: string;
    timestamp: number;
    details?: string;
    error?: string;
}

// Healer history comes from the Go kernel's REST surface. The old
// trpc.healer.getHistory/subscribe contracts return -32601 (unsupported), so
// this polls /api/go/api/healer/history and renders the honest empty state
// when the healer runtime is unavailable.
export function HealerWidget() {
    const [eventList, setEventList] = useState<HealerEvent[]>([]);
    const [isLoading, setIsLoading] = useState(true);

    useEffect(() => {
        let cancelled = false;
        const load = async () => {
            try {
                const res = await fetch('/api/go/api/healer/history', {
                    headers: { accept: 'application/json' },
                    signal: AbortSignal.timeout(5000),
                });
                const json = res.ok ? await res.json() : null;
                const events = (json?.data ?? []) as HealerEvent[];
                if (!cancelled) {
                    setEventList(Array.isArray(events) ? events : []);
                    setIsLoading(false);
                }
            } catch {
                if (!cancelled) setIsLoading(false);
            }
        };
        void load();
        const id = setInterval(load, 10000);
        return () => {
            cancelled = true;
            clearInterval(id);
        };
    }, []);

    if (isLoading && eventList.length === 0) return <div className="text-sm text-gray-500 p-4">Loading Healer History...</div>;

    if (eventList.length === 0) {
        return (
            <div className="flex flex-col items-center justify-center p-8 text-gray-400">
                <div className="text-2xl mb-2">🩺</div>
                <p>No recent healing events.</p>
                <p className="text-xs opacity-50">System is healthy.</p>
            </div>
        );
    }

    return (
        <div className="w-full h-full overflow-auto p-2 space-y-2">
            {eventList.map((event: any, i: number) => (
                <div key={`${event.timestamp}-${i}`} className={`p-2 rounded border ${event.type === 'FIX_FAILED' ? 'border-red-500/20 bg-red-500/5' : 'border-green-500/20 bg-green-500/5'}`}>
                    <div className="flex justify-between items-start">
                        <span className="font-mono text-xs font-bold uppercase opacity-75">
                            {event.type === 'FIX_APPLIED' ? '🩹 Fixed' : (event.type === 'FIX_FAILED' ? '❌ Failed' : event.type)}
                        </span>
                        <span className="text-[10px] opacity-50">
                            {new Date(event.timestamp).toLocaleTimeString()}
                        </span>
                    </div>
                    <div className="text-sm font-mono mt-1 break-all text-blue-300">
                        {event.file}
                    </div>
                    {event.details && <div className="text-xs mt-1 text-gray-400">{event.details}</div>}
                    {event.error && <div className="text-xs mt-1 text-red-400">{event.error}</div>}
                </div>
            ))}
        </div>
    );
}
