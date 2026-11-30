"use client";

import { useCallback, useEffect, useState } from 'react';
import { Card, CardHeader, CardTitle, CardContent } from "@hypernexus/ui";
import { Button } from "@hypernexus/ui";
import { AlertTriangle, Globe, Loader2, Plus, Trash2, Wifi, WifiOff } from "lucide-react";
import { toast } from 'sonner';

// Web Connector + Federation console. Web sessions (browser extension)
// and cross-machine federation peers are kernel features with no other
// UI; this page is their representation (see
// docs/SESSION_CONNECTOR_DESIGN.md).
async function connectorRequest(path: string, body?: unknown): Promise<any> {
    const response = await fetch(`/api/go${path}`, {
        method: body === undefined ? 'GET' : 'POST',
        headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
        body: body === undefined ? undefined : JSON.stringify(body),
    });
    const payload = await response.json().catch(() => null) as { success?: boolean; ok?: boolean; data?: any; error?: unknown } | null;
    if (!response.ok || payload?.success === false || payload?.ok === false) {
        throw new Error(typeof payload?.error === 'string' ? payload.error : `kernel returned ${response.status}`);
    }
    return payload?.data ?? payload;
}

interface WebSession { connectorId: string; platform: string; label?: string; thread?: string; lastSeen: number; online: boolean }
interface Peer { name: string; baseUrl: string }

export default function ConnectorsDashboard() {
    const [sessions, setSessions] = useState<WebSession[]>([]);
    const [peers, setPeers] = useState<Peer[]>([]);
    const [fedStatus, setFedStatus] = useState<any>(null);
    const [identity, setIdentity] = useState<string>('');
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);
    const [peerForm, setPeerForm] = useState({ name: '', baseUrl: '', token: '', publicKey: '' });
    const [sendForm, setSendForm] = useState({ to: '', text: '' });
    const [historyId, setHistoryId] = useState('');
    const [history, setHistory] = useState<any[] | null>(null);

    const refetch = useCallback(async () => {
        try {
            const [sess, peerList, status, idn] = await Promise.all([
                connectorRequest('/api/connector/sessions'),
                connectorRequest('/api/federation/peers'),
                connectorRequest('/api/federation/status'),
                connectorRequest('/api/federation/identity'),
            ]);
            setSessions(Array.isArray(sess?.sessions) ? sess.sessions : []);
            setPeers(Array.isArray(peerList?.peers) ? peerList.peers : []);
            setFedStatus(status);
            setIdentity(typeof idn?.publicKey === 'string' ? idn.publicKey : '');
            setError(null);
        } catch (err) {
            setError(err instanceof Error ? err.message : String(err));
        } finally {
            setLoading(false);
        }
    }, []);

    useEffect(() => {
        void refetch();
        const interval = window.setInterval(() => { void refetch(); }, 10000);
        return () => window.clearInterval(interval);
    }, [refetch]);

    const act = async (fn: () => Promise<void>) => {
        try { await fn(); await refetch(); } catch (err) {
            toast.error(err instanceof Error ? err.message : String(err));
        }
    };

    return (
        <div className="p-8 space-y-8">
            <div>
                <h1 className="text-3xl font-bold tracking-tight text-white flex items-center gap-3">
                    <Globe className="h-8 w-8 text-sky-400" /> Web Sessions &amp; Federation
                </h1>
                <p className="text-zinc-500 mt-1">
                    Browser-extension web sessions on the bus, and secure cross-machine
                    federation between HyperNexus kernels (Ed25519-signed, enclave-held keys).
                </p>
            </div>

            {error && (
                <div className="flex items-center gap-2 rounded-lg border border-red-900 bg-red-950/30 p-4 text-sm text-red-300" role="alert">
                    <AlertTriangle className="h-4 w-4 shrink-0" />
                    <span className="min-w-0 flex-1">Connector surface unavailable — {error}</span>
                    <button type="button" className="shrink-0 underline" onClick={() => void refetch()}>Retry</button>
                </div>
            )}

            <Card className="bg-zinc-900 border-zinc-800">
                <CardHeader><CardTitle className="text-lg text-zinc-200">Web Sessions (browser extension)</CardTitle></CardHeader>
                <CardContent className="space-y-3">
                    {loading ? <Loader2 className="h-5 w-5 animate-spin text-zinc-500" /> : sessions.length === 0 ? (
                        <p className="text-sm text-zinc-500">
                            No web sessions connected. Load <span className="font-mono text-zinc-300">apps/web-connector-extension</span> unpacked,
                            pair it with a <span className="font-mono text-zinc-300">connector</span>-scope capability from the Enclave tab,
                            then open a muse.ai / ChatGPT / Gemini / Grok thread.
                        </p>
                    ) : sessions.map((s) => (
                        <div key={s.connectorId} className="flex flex-wrap items-center justify-between gap-2 rounded border border-zinc-800 bg-black/40 p-2 text-sm">
                            <span className="flex items-center gap-2 min-w-0">
                                {s.online ? <Wifi className="h-4 w-4 text-emerald-400" /> : <WifiOff className="h-4 w-4 text-zinc-600" />}
                                <span className="text-zinc-200 truncate">{s.connectorId}</span>
                                <span className="text-zinc-500">· {s.platform}{s.label ? ` · ${s.label}` : ''}</span>
                            </span>
                            <span className="flex gap-2">
                                <span className={`text-xs ${s.online ? 'text-emerald-400' : 'text-zinc-500'}`}>{s.online ? 'online' : 'offline'}</span>
                                <button className="text-xs underline text-sky-300" onClick={() => void act(async () => {
                                    setHistoryId(s.connectorId);
                                    const data = await connectorRequest(`/api/connector/history?connectorId=${encodeURIComponent(s.connectorId)}`);
                                    setHistory(Array.isArray(data?.messages) ? data.messages : []);
                                })}>Read history</button>
                            </span>
                        </div>
                    ))}
                    {history !== null && (
                        <div className="rounded border border-zinc-800 bg-black/60 p-3">
                            <div className="text-xs uppercase tracking-wide text-zinc-500 mb-2">History · {historyId} ({history.length})</div>
                            <div className="max-h-64 overflow-auto space-y-1">
                                {history.slice(-30).map((m, i) => (
                                    <div key={i} className="text-xs text-zinc-300"><span className="text-zinc-500">{m.role}:</span> {String(m.text).slice(0, 220)}</div>
                                ))}
                                {history.length === 0 && <p className="text-xs text-zinc-500">No history snapshot yet — the extension pushes one on registration and after requests.</p>}
                            </div>
                        </div>
                    )}
                </CardContent>
            </Card>

            <div className="grid gap-6 lg:grid-cols-2">
                <Card className="bg-zinc-900 border-zinc-800">
                    <CardHeader><CardTitle className="text-lg text-zinc-200">Federation Peers</CardTitle></CardHeader>
                    <CardContent className="space-y-4">
                        <form className="space-y-2" onSubmit={(e) => { e.preventDefault(); void act(async () => {
                            await connectorRequest('/api/federation/peers', { name: peerForm.name, baseUrl: peerForm.baseUrl, token: peerForm.token, publicKey: peerForm.publicKey || undefined });
                            toast.success('Peer registered (token sealed in enclave)');
                            setPeerForm({ name: '', baseUrl: '', token: '', publicKey: '' });
                        }); }}>
                            <input required value={peerForm.name} onChange={(e) => setPeerForm({ ...peerForm, name: e.target.value })} placeholder="peer name (their capability tenant id)" className="w-full bg-zinc-950 border border-zinc-800 rounded-md p-2 text-sm text-white" />
                            <input required value={peerForm.baseUrl} onChange={(e) => setPeerForm({ ...peerForm, baseUrl: e.target.value })} placeholder="peer kernel URL (https://machine:7778)" className="w-full bg-zinc-950 border border-zinc-800 rounded-md p-2 text-sm text-white" />
                            <input required type="password" value={peerForm.token} onChange={(e) => setPeerForm({ ...peerForm, token: e.target.value })} placeholder="shared capability token (stored in enclave, never shown)" className="w-full bg-zinc-950 border border-zinc-800 rounded-md p-2 text-sm text-white" />
                            <input value={peerForm.publicKey} onChange={(e) => setPeerForm({ ...peerForm, publicKey: e.target.value })} placeholder="peer Ed25519 public key (optional; requires identity signatures)" className="w-full bg-zinc-950 border border-zinc-800 rounded-md p-2 text-sm text-white font-mono" />
                            <Button type="submit" size="sm"><Plus className="mr-1 h-3 w-3" /> Register peer</Button>
                        </form>
                        <div className="space-y-2">
                            {peers.map((p) => (
                                <div key={p.name} className="flex items-center justify-between rounded border border-zinc-800 bg-black/40 p-2 text-sm">
                                    <span className="min-w-0 truncate"><span className="text-zinc-200">{p.name}</span> <span className="text-zinc-500 font-mono text-xs">{p.baseUrl}</span></span>
                                    <button className="text-zinc-600 hover:text-red-400" title="Remove peer" onClick={() => { if (confirm(`Remove federation peer "${p.name}"?`)) void act(async () => { await connectorRequest('/api/federation/peers/delete', { name: p.name }); toast.success('Peer removed'); }); }}>
                                        <Trash2 className="h-4 w-4" />
                                    </button>
                                </div>
                            ))}
                            {peers.length === 0 && !loading && <p className="text-sm text-zinc-500">No peers registered. Peers: {fedStatus?.peers ?? 0} · envelopes seen: {fedStatus?.envelopesSeen ?? 0}</p>}
                        </div>
                    </CardContent>
                </Card>

                <Card className="bg-zinc-900 border-zinc-800">
                    <CardHeader><CardTitle className="text-lg text-zinc-200">Send &amp; Identity</CardTitle></CardHeader>
                    <CardContent className="space-y-4">
                        <form className="space-y-2" onSubmit={(e) => { e.preventDefault(); void act(async () => {
                            await connectorRequest('/api/sessions/bus/send', { from: 'dashboard-connectors', to: sendForm.to, text: sendForm.text });
                            toast.success('Message sent (auto-relays if addressed session@peer)');
                            setSendForm({ to: '', text: '' });
                        }); }}>
                            <input required value={sendForm.to} onChange={(e) => setSendForm({ ...sendForm, to: e.target.value })} placeholder="to: session id, web-… connector, or session@peer" className="w-full bg-zinc-950 border border-zinc-800 rounded-md p-2 text-sm text-white" />
                            <input required value={sendForm.text} onChange={(e) => setSendForm({ ...sendForm, text: e.target.value })} placeholder="message text" className="w-full bg-zinc-950 border border-zinc-800 rounded-md p-2 text-sm text-white" />
                            <Button type="submit" size="sm">Send via bus</Button>
                        </form>
                        <div>
                            <div className="text-xs uppercase tracking-wide text-zinc-500 mb-1">This kernel's Ed25519 public key (register it on peers)</div>
                            <div className="bg-black p-2 rounded border border-zinc-800 font-mono text-[11px] text-emerald-300 break-all select-all">{identity || '…'}</div>
                            <p className="text-xs text-zinc-600 mt-2">
                                Federation status: {fedStatus?.peers ?? 0} peers · {fedStatus?.envelopesSeen ?? 0} envelopes seen.
                                Full protocol: <span className="font-mono">docs/SESSION_CONNECTOR_DESIGN.md</span>.
                            </p>
                        </div>
                    </CardContent>
                </Card>
            </div>
        </div>
    );
}
