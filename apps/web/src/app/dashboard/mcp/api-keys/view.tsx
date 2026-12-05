"use client";

import { useCallback, useEffect, useState } from 'react';
import { Card, CardHeader, CardTitle, CardContent } from "@hypernexus/ui";
import { Button } from "@hypernexus/ui";
import { AlertTriangle, Loader2, Plus, Key, Trash2, Copy, Check, Shield, Eye, Lock } from "lucide-react";
import { useState } from 'react';
import { Card, CardHeader, CardTitle, CardContent } from "@tormentnexus/ui";
import { Button } from "@tormentnexus/ui";
import { Loader2, Plus, Key, Trash2, Copy, Check } from "lucide-react";
import { trpc } from '@/utils/trpc';
import { toast } from 'sonner';

// apiKeys.* tRPC is unsupported by the Go kernel. This page is the Secure
// Enclave console (VRL-1 radial secret vault, native Go port): tenants on
// radial rings, hash-only API keys shown once at issuance, envelope-
// encrypted tenant secrets, scoped capability tokens, and the audit log.
async function enclaveRequest(path: string, body?: unknown): Promise<any> {
    const response = await fetch(`/api/go${path}`, {
        method: body === undefined ? 'GET' : 'POST',
        headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
        body: body === undefined ? undefined : JSON.stringify(body),
    });
    const payload = await response.json().catch(() => null) as { success?: boolean; data?: any; error?: unknown } | null;
    if (!response.ok || payload?.success === false) {
        throw new Error(typeof payload?.error === 'string' ? payload.error : `kernel returned ${response.status}`);
    }
    return payload?.data;
}

interface Tenant { id: string; name: string; tier: string; coordinate: { ring: number; theta: number; z: number } }
interface EnclaveKey { id: string; tenantId: string; name: string; masked: string; scopes?: string[]; isActive: boolean; createdAt: string; lastUsedAt?: string }
interface SecretMeta { id: string; tenantId: string; name: string; updatedAt: string }
interface Capability { id: string; tenantId: string; scopes?: string[]; expiresAt: string; maxUses: number; uses: number; revoked: boolean }

export default function ApiKeysDashboard() {
    const [status, setStatus] = useState<any>(null);
    const [tenants, setTenants] = useState<Tenant[]>([]);
    const [keys, setKeys] = useState<EnclaveKey[]>([]);
    const [secrets, setSecrets] = useState<SecretMeta[]>([]);
    const [capabilities, setCapabilities] = useState<Capability[]>([]);
    const [audit, setAudit] = useState<any[]>([]);
    const [tenantId, setTenantId] = useState('');
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);
    const [issued, setIssued] = useState<{ label: string; plaintext: string } | null>(null);
    const [revealed, setRevealed] = useState<Record<string, string>>({});

    const [tenantForm, setTenantForm] = useState({ id: '', name: '', tier: 'guest' });
    const [keyForm, setKeyForm] = useState({ name: '', scopes: 'read' });
    const [secretForm, setSecretForm] = useState({ name: '', value: '' });
    const [capForm, setCapForm] = useState({ scopes: 'read', ttlMinutes: '60', maxUses: '0' });

    const refetch = useCallback(async () => {
        try {
            const [st, ts, ks] = await Promise.all([
                enclaveRequest('/api/enclave/status'),
                enclaveRequest('/api/enclave/tenants'),
                enclaveRequest('/api/enclave/keys'),
            ]);
            setStatus(st);
            setTenants(Array.isArray(ts) ? ts : []);
            setKeys(Array.isArray(ks) ? ks : []);
            setError(null);
            const activeTenant = tenantId || (Array.isArray(ts) && ts.length > 0 ? ts[0].id : '');
            if (activeTenant) {
                const [ss, cs, au] = await Promise.all([
                    enclaveRequest(`/api/enclave/secrets?tenantId=${encodeURIComponent(activeTenant)}`),
                    enclaveRequest(`/api/enclave/capabilities?tenantId=${encodeURIComponent(activeTenant)}`),
                    enclaveRequest('/api/enclave/audit'),
                ]);
                setSecrets(Array.isArray(ss) ? ss : []);
                setCapabilities(Array.isArray(cs) ? cs : []);
                setAudit(Array.isArray(au) ? au : []);
                if (!tenantId) setTenantId(activeTenant);
            }
        } catch (err) {
            setError(err instanceof Error ? err.message : String(err));
        } finally {
            setLoading(false);
        }
    }, [tenantId]);

    useEffect(() => { void refetch(); }, [refetch]);

    const act = async (fn: () => Promise<void>) => {
        try { await fn(); await refetch(); } catch (err) {
            toast.error(err instanceof Error ? err.message : String(err));
        }
    };

    return (
        <div className="p-8 space-y-8">
            <div>
                <h1 className="text-3xl font-bold tracking-tight text-white flex items-center gap-3">
                    <Shield className="h-8 w-8 text-emerald-400" /> API Keys &amp; Secure Enclave
                </h1>
                <p className="text-zinc-500 mt-1">
                    Radial Vector Secret Vault (VRL-1): hash-only keys, envelope-encrypted tenant secrets,
                    scoped capability tokens. Plaintext is shown exactly once, at issuance.
                </p>
                {status && (
                    <div className="flex flex-wrap gap-2 mt-3 text-xs">
                        <span className="rounded border border-zinc-700 bg-zinc-900 px-2 py-1 text-zinc-300">{status.tenants} tenants</span>
                        <span className="rounded border border-zinc-700 bg-zinc-900 px-2 py-1 text-zinc-300">{status.keys} active keys</span>
                        <span className="rounded border border-zinc-700 bg-zinc-900 px-2 py-1 text-zinc-300">{status.secrets} secrets</span>
                        <span className="rounded border border-zinc-700 bg-zinc-900 px-2 py-1 text-zinc-300">{status.capabilities} capabilities</span>
                        <span className="rounded border border-zinc-700 bg-zinc-900 px-2 py-1 text-zinc-300">{status.lockedSources} locked sources</span>
                        <span className="rounded border border-emerald-800 bg-emerald-950/40 px-2 py-1 text-emerald-300">{status.encryption}</span>
                    </div>
                )}
            </div>

            {error && (
                <div className="flex items-center gap-2 rounded-lg border border-red-900 bg-red-950/30 p-4 text-sm text-red-300" role="alert">
                    <AlertTriangle className="h-4 w-4 shrink-0" />
                    <span className="min-w-0 flex-1">Secure enclave unavailable — {error}</span>
                    <button type="button" className="shrink-0 underline" onClick={() => void refetch()}>Retry</button>
                </div>
            )}

            {issued && (
                <Card className="bg-zinc-900 border-zinc-700 border-l-4 border-l-green-600">
                    <CardContent className="pt-6 space-y-3">
                        <div className="flex items-center gap-2 text-green-400 font-medium"><Check className="h-5 w-5" /> {issued.label} — copy it now, it will not be shown again</div>
                        <div className="bg-black p-3 rounded border border-zinc-800 font-mono text-green-400 break-all select-all text-sm">{issued.plaintext}</div>
                        <div className="flex gap-2">
                            <Button size="sm" variant="outline" onClick={() => { void navigator.clipboard.writeText(issued.plaintext); toast.success('Copied'); }}>
                                <Copy className="mr-2 h-3 w-3" /> Copy
                            </Button>
                            <Button size="sm" onClick={() => setIssued(null)}>Done</Button>
                        </div>
                    </CardContent>
                </Card>
            )}

            <Card className="bg-zinc-900 border-zinc-800">
                <CardHeader><CardTitle className="text-lg text-zinc-200">Tenants (radial rings: 0 core · 1 enterprise · 2 pro · 3 guest)</CardTitle></CardHeader>
                <CardContent className="space-y-4">
                    <form className="flex flex-wrap gap-2" onSubmit={(e) => { e.preventDefault(); void act(async () => { await enclaveRequest('/api/enclave/tenants/create', tenantForm); toast.success('Tenant registered'); setTenantForm({ id: '', name: '', tier: 'guest' }); }); }}>
                        <input required value={tenantForm.id} onChange={(e) => setTenantForm({ ...tenantForm, id: e.target.value })} placeholder="tenant id (e.g. acme)" className="bg-zinc-950 border border-zinc-800 rounded-md p-2 text-sm text-white" />
                        <input required value={tenantForm.name} onChange={(e) => setTenantForm({ ...tenantForm, name: e.target.value })} placeholder="display name" className="bg-zinc-950 border border-zinc-800 rounded-md p-2 text-sm text-white" />
                        <select value={tenantForm.tier} onChange={(e) => setTenantForm({ ...tenantForm, tier: e.target.value })} className="bg-zinc-950 border border-zinc-800 rounded-md p-2 text-sm text-white">
                            <option>core</option><option>enterprise</option><option>pro</option><option>guest</option>
                        </select>
                        <Button type="submit" size="sm"><Plus className="mr-1 h-3 w-3" /> Register tenant</Button>
                    </form>
                    <div className="flex flex-wrap gap-2">
                        {tenants.map((t) => (
                            <span key={t.id} className={`inline-flex items-center gap-1 rounded border px-2 py-1 text-xs ${tenantId === t.id ? 'border-emerald-600 bg-emerald-950/40 text-emerald-300' : 'border-zinc-700 bg-zinc-950 text-zinc-300'}`}>
                                <button onClick={() => setTenantId(t.id)}>
                                    {t.name} · ring {t.coordinate.ring} · θ {t.coordinate.theta.toFixed(2)} · z {t.coordinate.z}
                                </button>
                                <button title="Delete empty tenant" className="text-zinc-600 hover:text-red-400" onClick={() => { if (confirm(`Delete tenant "${t.name}"? It must hold no active keys, secrets, or capabilities.`)) void act(async () => { await enclaveRequest('/api/enclave/tenants/delete', { id: t.id }); toast.success('Tenant deleted'); if (tenantId === t.id) setTenantId(''); }); }}>
                                    <Trash2 className="h-3 w-3" />
                                </button>
                            </span>
                        ))}
                        {tenants.length === 0 && !loading && <span className="text-sm text-zinc-500">No tenants yet — register one to issue keys and store secrets.</span>}
                    </div>
                </CardContent>
            </Card>

            <div className="grid gap-6 lg:grid-cols-2">
                <Card className="bg-zinc-900 border-zinc-800">
                    <CardHeader><CardTitle className="text-lg text-zinc-200 flex items-center gap-2"><Key className="h-5 w-5 text-yellow-500" /> API Keys (hash-only storage)</CardTitle></CardHeader>
                    <CardContent className="space-y-4">
                        <form className="flex flex-wrap gap-2" onSubmit={(e) => { e.preventDefault(); void act(async () => { const data = await enclaveRequest('/api/enclave/keys/create', { tenantId, name: keyForm.name, scopes: keyForm.scopes.split(',').map((s) => s.trim()).filter(Boolean) }); setIssued({ label: `API key "${keyForm.name}" issued`, plaintext: data.plaintext }); setKeyForm({ name: '', scopes: 'read' }); }); }}>
                            <input required value={keyForm.name} onChange={(e) => setKeyForm({ ...keyForm, name: e.target.value })} placeholder="key name (e.g. ci)" className="bg-zinc-950 border border-zinc-800 rounded-md p-2 text-sm text-white" disabled={!tenantId} />
                            <input value={keyForm.scopes} onChange={(e) => setKeyForm({ ...keyForm, scopes: e.target.value })} placeholder="scopes (read,write,*)" className="bg-zinc-950 border border-zinc-800 rounded-md p-2 text-sm text-white" disabled={!tenantId} />
                            <Button type="submit" size="sm" disabled={!tenantId}>Issue key</Button>
                        </form>
                        <div className="space-y-2">
                            {keys.filter((k) => !tenantId || k.tenantId === tenantId).map((k) => (
                                <div key={k.id} className="flex items-center justify-between rounded border border-zinc-800 bg-black/40 p-2 text-sm">
                                    <div className="min-w-0">
                                        <div className="text-zinc-200 truncate">{k.name} <span className="text-zinc-500">· {k.tenantId}</span></div>
                                        <div className="font-mono text-xs text-zinc-500">{k.masked} · {(k.scopes ?? []).join(',') || 'read'} · {k.isActive ? 'active' : 'revoked'}{k.lastUsedAt ? ` · used ${new Date(k.lastUsedAt).toLocaleDateString()}` : ''}</div>
                                    </div>
                                    {k.isActive && (
                                        <button className="text-zinc-600 hover:text-red-400" title="Revoke key" onClick={() => { if (confirm(`Revoke key "${k.name}"?`)) void act(async () => { await enclaveRequest('/api/enclave/keys/delete', { id: k.id }); toast.success('Key revoked'); }); }}>
                                            <Trash2 className="h-4 w-4" />
                                        </button>
                                    )}
                                </div>
                            ))}
                            {keys.length === 0 && !loading && <p className="text-sm text-zinc-500">No keys issued yet.</p>}
                        </div>
                    </CardContent>
                </Card>

                <Card className="bg-zinc-900 border-zinc-800">
                    <CardHeader><CardTitle className="text-lg text-zinc-200 flex items-center gap-2"><Lock className="h-5 w-5 text-cyan-400" /> Tenant Secrets (envelope-encrypted)</CardTitle></CardHeader>
                    <CardContent className="space-y-4">
                        <form className="flex flex-wrap gap-2" onSubmit={(e) => { e.preventDefault(); void act(async () => { await enclaveRequest('/api/enclave/secrets/create', { tenantId, name: secretForm.name, value: secretForm.value }); toast.success('Secret stored (encrypted)'); setSecretForm({ name: '', value: '' }); }); }}>
                            <input required value={secretForm.name} onChange={(e) => setSecretForm({ ...secretForm, name: e.target.value })} placeholder="secret name (e.g. db-uri)" className="bg-zinc-950 border border-zinc-800 rounded-md p-2 text-sm text-white" disabled={!tenantId} />
                            <input required type="password" value={secretForm.value} onChange={(e) => setSecretForm({ ...secretForm, value: e.target.value })} placeholder="secret value" className="bg-zinc-950 border border-zinc-800 rounded-md p-2 text-sm text-white" disabled={!tenantId} />
                            <Button type="submit" size="sm" disabled={!tenantId}>Store secret</Button>
                        </form>
                        <div className="space-y-2">
                            {secrets.map((s) => (
                                <div key={s.id} className="rounded border border-zinc-800 bg-black/40 p-2 text-sm">
                                    <div className="flex items-center justify-between">
                                        <span className="text-zinc-200">{s.name}</span>
                                        <span className="flex gap-2">
                                            <button className="text-zinc-500 hover:text-cyan-300" title="Reveal (audit-logged)" onClick={() => void act(async () => { const data = await enclaveRequest('/api/enclave/secrets/get', { tenantId, name: s.name }); setRevealed((prev) => ({ ...prev, [s.name]: data.value })); })}>
                                                <Eye className="h-4 w-4" />
                                            </button>
                                            <button className="text-zinc-600 hover:text-red-400" title="Delete secret" onClick={() => { if (confirm(`Delete secret "${s.name}"?`)) void act(async () => { await enclaveRequest('/api/enclave/secrets/delete', { tenantId, name: s.name }); toast.success('Secret deleted'); }); }}>
                                                <Trash2 className="h-4 w-4" />
                                            </button>
                                        </span>
                                    </div>
                                    {revealed[s.name] && <div className="mt-1 font-mono text-xs text-cyan-300 break-all select-all">{revealed[s.name]}</div>}
                                </div>
                            ))}
                            {secrets.length === 0 && !loading && <p className="text-sm text-zinc-500">No secrets stored for this tenant.</p>}
                        </div>
                    </CardContent>
                </Card>

                <Card className="bg-zinc-900 border-zinc-800">
                    <CardHeader><CardTitle className="text-lg text-zinc-200">Capability Tokens (scoped · expiring · use-limited)</CardTitle></CardHeader>
                    <CardContent className="space-y-4">
                        <form className="flex flex-wrap gap-2" onSubmit={(e) => { e.preventDefault(); void act(async () => { const data = await enclaveRequest('/api/enclave/capabilities/create', { tenantId, scopes: capForm.scopes.split(',').map((s) => s.trim()).filter(Boolean), ttlMinutes: Number(capForm.ttlMinutes) || 60, maxUses: Number(capForm.maxUses) || 0 }); setIssued({ label: 'Capability token issued', plaintext: data.plaintext }); }); }}>
                            <input value={capForm.scopes} onChange={(e) => setCapForm({ ...capForm, scopes: e.target.value })} placeholder="scopes" className="bg-zinc-950 border border-zinc-800 rounded-md p-2 text-sm text-white" disabled={!tenantId} />
                            <input value={capForm.ttlMinutes} onChange={(e) => setCapForm({ ...capForm, ttlMinutes: e.target.value })} placeholder="TTL minutes" className="w-28 bg-zinc-950 border border-zinc-800 rounded-md p-2 text-sm text-white" disabled={!tenantId} />
                            <input value={capForm.maxUses} onChange={(e) => setCapForm({ ...capForm, maxUses: e.target.value })} placeholder="max uses (0=∞)" className="w-32 bg-zinc-950 border border-zinc-800 rounded-md p-2 text-sm text-white" disabled={!tenantId} />
                            <Button type="submit" size="sm" disabled={!tenantId}>Issue token</Button>
                        </form>
                        <div className="space-y-2">
                            {capabilities.map((c) => (
                                <div key={c.id} className="flex items-center justify-between rounded border border-zinc-800 bg-black/40 p-2 text-sm">
                                    <div className="text-xs text-zinc-400">
                                        <span className="font-mono text-zinc-300">{c.id}</span> · {(c.scopes ?? []).join(',') || 'read'} · uses {c.uses}/{c.maxUses === 0 ? '∞' : c.maxUses} · expires {new Date(c.expiresAt).toLocaleString()} · {c.revoked ? 'revoked' : 'active'}
                                    </div>
                                    {!c.revoked && (
                                        <button className="text-zinc-600 hover:text-red-400" title="Revoke token" onClick={() => void act(async () => { await enclaveRequest('/api/enclave/capabilities/delete', { id: c.id }); toast.success('Token revoked'); })}>
                                            <Trash2 className="h-4 w-4" />
                                        </button>
                                    )}
                                </div>
                            ))}
                            {capabilities.length === 0 && !loading && <p className="text-sm text-zinc-500">No capability tokens for this tenant.</p>}
                        </div>
                    </CardContent>
                </Card>

                <Card className="bg-zinc-900 border-zinc-800">
                    <CardHeader><CardTitle className="text-lg text-zinc-200">Enclave Audit Log</CardTitle></CardHeader>
                    <CardContent>
                        {loading ? <Loader2 className="h-5 w-5 animate-spin text-zinc-500" /> : (
                            <div className="space-y-1 max-h-80 overflow-auto pr-1">
                                {audit.map((entry, i) => (
                                    <div key={i} className="text-xs font-mono text-zinc-400 border-b border-zinc-800/60 py-1">
                                        <span className="text-zinc-500">{entry.ts}</span> <span className="text-emerald-300">{entry.action}</span> <span>{entry.tenantId}</span> <span className="text-zinc-500">{entry.detail}</span>
                                    </div>
                                ))}
                                {audit.length === 0 && <p className="text-sm text-zinc-500">No audit entries yet.</p>}
                            </div>
                        )}
                        <p className="text-xs text-zinc-600 mt-3">
                            Auth enforcement is opt-in: set <span className="font-mono">HYPERNEXUS_API_AUTH=enforce</span> to require
                            X-API-Key / Bearer capability on /api/* (management stays loopback-local). In audit mode (default),
                            presented credentials are validated and failures logged + locked out after repeated attempts.
                        </p>
                    </CardContent>
                </Card>
            </div>
        </div>
    );
}
