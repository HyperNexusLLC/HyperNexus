import { describe, expect, it } from 'vitest';

import { filterHealthServers, getConnectedServerKeys, normalizeHealthServers } from './health-server-list';

describe('health server list helpers', () => {
    it('normalizes malformed server payloads into safe renderable entries', () => {
        const servers = normalizeHealthServers([
            null,
            123,
            {
                configKey: ' local-mcp ',
                uuid: '',
                name: ' ',
                transportType: null,
            },
            {
                uuid: 'server-2',
                configKey: 'ext-mcp',
                name: 'External MCP',
                transportType: 'sse',
            },
        ] as any);

        expect(servers).toEqual([
            {
                uuid: 'local-mcp-3',
                configKey: 'local-mcp',
                name: 'local-mcp',
                transportType: 'unknown',
            },
            {
                uuid: 'server-2',
                configKey: 'ext-mcp',
                name: 'External MCP',
                transportType: 'sse',
            },
        ]);
    });

    it('returns empty list when servers payload is not an array', () => {
        expect(normalizeHealthServers({ bad: true } as any)).toEqual([]);
        expect(normalizeHealthServers(undefined as any)).toEqual([]);
    });

    it('filters servers by name, config key, and transport case-insensitively', () => {
        const servers = normalizeHealthServers([
            { uuid: '1', configKey: 'hypernexus', name: 'HyperNexus Kernel', transportType: 'stdio' },
            { uuid: '2', configKey: 'web-search', name: 'Web Search', transportType: 'sse' },
            { uuid: '3', configKey: 'files', name: 'File Tools', transportType: 'stdio' },
        ] as any);

        expect(filterHealthServers(servers, '')).toEqual(servers);
        expect(filterHealthServers(servers, '   ')).toEqual(servers);
        expect(filterHealthServers(servers, 'KERNEL')).toEqual([servers[0]]);
        expect(filterHealthServers(servers, 'web-search')).toEqual([servers[1]]);
        expect(filterHealthServers(servers, 'STDIO')).toEqual([servers[0], servers[2]]);
        expect(filterHealthServers(servers, 'nonexistent')).toEqual([]);
    });

    it('extracts connected server keys only from object-shaped mcp status', () => {
        expect(getConnectedServerKeys({
            servers: {
                alpha: { status: 'ok' },
                beta: { status: 'ok' },
            },
        })).toEqual(['alpha', 'beta']);

        expect(getConnectedServerKeys({ servers: [] } as any)).toEqual([]);
        expect(getConnectedServerKeys({ servers: 'oops' } as any)).toEqual([]);
        expect(getConnectedServerKeys(null as any)).toEqual([]);
    });
});
