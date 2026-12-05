'use client';

import { useState, useEffect } from 'react';
import { Card, Button, Textarea, Tabs, TabsContent, TabsList, TabsTrigger } from '@hypernexus/ui';
import { Card, Button, Textarea, Tabs, TabsContent, TabsList, TabsTrigger } from '@tormentnexus/ui';
import DirectorConfig from "@/components/DirectorConfig";

async function settingsRequest(path: string, body?: unknown) {
    const res = await fetch(`/api/go${path}`, {
        method: body === undefined ? 'GET' : 'POST',
        headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
        body: body === undefined ? undefined : JSON.stringify(body),
    });
    const payload = await res.json().catch(() => null);
    if (!res.ok || payload?.success === false) {
        throw new Error(payload?.error ?? `kernel returned ${res.status}`);
    }
    return payload?.data;
}

export default function SettingsDashboard() {
    const [configJson, setConfigJson] = useState('');
    const [log, setLog] = useState('');
    const [isLoading, setIsLoading] = useState(true);
    const [isSaving, setIsSaving] = useState(false);

    // Fetch settings via REST: settings.get/update tRPC procedures are
    // not supported natively; /api/settings serves the local config.
    const loadSettings = async () => {
        setIsLoading(true);
        try {
            const data = await settingsRequest('/api/settings');
            setConfigJson(JSON.stringify(data ?? {}, null, 2));
        } catch (e: any) {
            setLog(`❌ Error loading config: ${e.message}`);
            setConfigJson('{}');
        } finally {
            setIsLoading(false);
        }
    };

    useEffect(() => {
        void loadSettings();
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    const handleSave = async () => {
        if (isSaving) return;
        setIsSaving(true);
        try {
            const config = JSON.parse(configJson);
            await settingsRequest('/api/settings/update', { config });
            setLog('✅ Configuration saved successfully.');
            await loadSettings();
        } catch (e: any) {
            setLog(`❌ Error saving config: ${e.message}`);
        } finally {
            setIsSaving(false);
        }
    };

    return (
        <div className="p-6 space-y-6 h-full flex flex-col">
            <div className="flex justify-between items-center">
                <div>
                    <h1 className="text-3xl font-bold tracking-tight text-white">System Settings</h1>
                    <p className="text-muted-foreground">Manage core configuration</p>
                </div>
            </div>

            <Tabs defaultValue="director" className="w-full flex-1 flex flex-col min-h-0">
                <TabsList className="grid grid-cols-2 max-w-[400px] mb-4 bg-zinc-900 border border-zinc-800 p-1 rounded-lg">
                    <TabsTrigger value="director" className="text-sm font-medium py-1.5 rounded-md transition-all">Director Config</TabsTrigger>
                    <TabsTrigger value="raw" className="text-sm font-medium py-1.5 rounded-md transition-all">Raw JSON Config</TabsTrigger>
                </TabsList>

                <TabsContent value="director" className="flex-1 flex flex-col min-h-0 outline-none">
                    <Card className="flex-1 overflow-y-auto bg-zinc-900 border-zinc-800 p-6 rounded-xl">
                        <DirectorConfig />
                    </Card>
                </TabsContent>

                <TabsContent value="raw" className="flex-1 flex flex-col min-h-0 outline-none gap-4">
                    <div className="flex justify-end">
                        <Button
                            onClick={handleSave}
                            disabled={isSaving}
                            className="bg-yellow-600 hover:bg-yellow-500 text-white font-medium px-4 py-2 rounded-lg"
                        >
                            {isSaving ? 'Saving...' : 'Save Changes'}
                        </Button>
                    </div>

                    <Card className="flex-1 min-h-0 bg-zinc-900 border-zinc-800 flex flex-col p-4 gap-4 rounded-xl">
                        {log && (
                            <div className={`p-2 rounded text-sm font-mono ${log.startsWith('✅') ? 'bg-green-900/30 text-green-400' : 'bg-red-900/30 text-red-400'}`}>
                                {log}
                            </div>
                        )}

                        {isLoading ? (
                            <div className="text-zinc-500 font-mono">Loading configuration...</div>
                        ) : (
                            <Textarea
                                value={configJson}
                                onChange={(e) => { setConfigJson(e.target.value); setLog(''); }}
                                className="flex-1 font-mono text-sm bg-black border-zinc-800 text-green-400 leading-relaxed resize-none p-3 rounded-lg"
                                spellCheck={false}
                            />
                        )}
                    </Card>
                </TabsContent>
            </Tabs>
        </div>
    );
}
