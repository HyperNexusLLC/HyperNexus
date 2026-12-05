import { describe, expect, it } from 'vitest';

import { NEXUS_CAPABILITIES, getHyperNexusOperatorGuidance, getHyperNexusStatusSummary } from './nexus-status';

describe('nexus status helpers', () => {
    it('summarizes the current HyperNexus nexus parity state honestly', () => {
        expect(getHyperNexusStatusSummary({ ready: true }, [
import { TORMENTNEXUS_CAPABILITIES, getTormentNexusOperatorGuidance, getTormentNexusStatusSummary } from './tormentnexus-status';

describe('tormentnexus status helpers', () => {
    it('summarizes the current TormentNexus tormentnexus parity state honestly', () => {
        expect(getTormentNexusStatusSummary({ ready: true }, [
            { id: 'browser-extension-chromium', status: 'ready' },
            { id: 'browser-extension-firefox', status: 'ready' },
        ])).toEqual({
            shippedCount: NEXUS_CAPABILITIES.filter((item) => item.status === 'shipped').length,
            partialCount: NEXUS_CAPABILITIES.filter((item) => item.status === 'partial').length,
            missingCount: NEXUS_CAPABILITIES.filter((item) => item.status === 'missing').length,
            stage: 'compatibility-layer',
            stageLabel: 'Compatibility layer',
            coreReady: true,
            coreStatusLabel: 'Core ready',
            coreStatusTone: 'ready',
            coreStatusDetail: null,
            pendingStartupChecks: 0,
        });
    });

    it('reports startup state when core readiness is still pending', () => {
        expect(getHyperNexusStatusSummary({ ready: false }).coreStatusLabel).toBe('Core warming up');
        expect(getHyperNexusStatusSummary({ ready: false }).coreStatusTone).toBe('warming');
        expect(getHyperNexusStatusSummary(null).coreReady).toBe(false);
    });

    it('treats degraded startup compat fallback as a first-class operator state', () => {
        expect(getHyperNexusStatusSummary({
        expect(getTormentNexusStatusSummary({ ready: false }).coreStatusLabel).toBe('Core warming up');
        expect(getTormentNexusStatusSummary({ ready: false }).coreStatusTone).toBe('warming');
        expect(getTormentNexusStatusSummary(null).coreReady).toBe(false);
    });

    it('treats degraded startup compat fallback as a first-class operator state', () => {
        expect(getTormentNexusStatusSummary({
            ready: false,
            status: 'degraded',
            summary: 'Using local MCP config fallback for 64 configured server(s); live startup telemetry is unavailable.',
        })).toMatchObject({
            coreReady: false,
            coreStatusLabel: 'Core running in compat fallback',
            coreStatusTone: 'degraded',
            coreStatusDetail: 'Using local MCP config fallback for 64 configured server(s); live startup telemetry is unavailable.',
        });
    });

    it('surfaces pending startup checks even after core reaches ready state', () => {
        expect(getHyperNexusStatusSummary({
        expect(getTormentNexusStatusSummary({
            ready: true,
            checks: {
                configSync: { ready: true },
                extensionBridge: { ready: false },
            },
        }, [
            { id: 'browser-extension-chromium', status: 'ready' },
            { id: 'browser-extension-firefox', status: 'ready' },
        ])).toMatchObject({
            coreReady: true,
            pendingStartupChecks: 1,
            coreStatusTone: 'pending',
            coreStatusLabel: 'Core ready · 1 startup check pending',
            coreStatusDetail: null,
        });
    });

    it('counts extension install artifacts as a pending startup check until both bundles are ready', () => {
        expect(getHyperNexusStatusSummary({
        expect(getTormentNexusStatusSummary({
            ready: true,
            checks: {
                configSync: { ready: true },
            },
        }, null)).toMatchObject({
            coreReady: true,
            pendingStartupChecks: 1,
            coreStatusTone: 'pending',
            coreStatusLabel: 'Core ready · 1 startup check pending',
        });

        expect(getHyperNexusStatusSummary({
        expect(getTormentNexusStatusSummary({
            ready: true,
            checks: {
                configSync: { ready: true },
            },
        }, [
            { id: 'browser-extension-chromium', status: 'ready' },
            { id: 'browser-extension-firefox', status: 'ready' },
        ])).toMatchObject({
            coreReady: true,
            pendingStartupChecks: 0,
            coreStatusTone: 'ready',
            coreStatusLabel: 'Core ready',
        });
    });

    it('does not double-count install artifacts when startup telemetry already reports that check', () => {
        expect(getHyperNexusStatusSummary({
        expect(getTormentNexusStatusSummary({
            ready: true,
            checks: {
                extensionInstallArtifacts: { ready: false },
            },
        }, [
            { id: 'browser-extension-chromium', status: 'missing' },
            { id: 'browser-extension-firefox', status: 'missing' },
        ])).toMatchObject({
            pendingStartupChecks: 1,
            coreStatusLabel: 'Core ready · 1 startup check pending',
        });
    });

    it('guides operators when the adapter store has not been created yet', () => {
        expect(getHyperNexusOperatorGuidance({
        expect(getTormentNexusOperatorGuidance({
            exists: false,
            defaultSectionCount: 5,
            presentDefaultSectionCount: 0,
            populatedSectionCount: 0,
            missingSections: ['project_context', 'user_facts', 'style_preferences', 'commands', 'general'],
            runtimePipeline: {
                configuredMode: 'redundant',
                providerNames: ['json', 'nexus'],
                providerCount: 2,
                claudeMemEnabled: true,
            },
        })).toEqual({
            title: 'Adapter store not created yet',
            detail: 'No TormentNexus-managed claude_mem store exists yet. When the adapter initializes, it seeds 5 default buckets for project context, user facts, style preferences, commands, and general notes.',
            tone: 'warning',
        });
    });

    it('guides operators when data exists but default bucket coverage is incomplete', () => {
        expect(getHyperNexusOperatorGuidance({
        expect(getTormentNexusOperatorGuidance({
            exists: true,
            totalEntries: 3,
            defaultSectionCount: 5,
            presentDefaultSectionCount: 2,
            populatedSectionCount: 2,
            missingSections: ['user_facts', 'style_preferences', 'general'],
            runtimePipeline: {
                configuredMode: 'redundant',
                providerNames: ['json', 'nexus'],
                providerCount: 2,
                claudeMemEnabled: true,
            },
        })).toEqual({
            title: 'Adapter store active, bucket coverage incomplete',
            detail: '2 buckets currently hold data, but 3 default buckets are still missing: user_facts, style_preferences, general.',
            tone: 'pending',
        });
    });

    it('warns when nexus is not part of the active memory pipeline', () => {
        expect(getHyperNexusOperatorGuidance({
    it('warns when tormentnexus is not part of the active memory pipeline', () => {
        expect(getTormentNexusOperatorGuidance({
            exists: true,
            totalEntries: 3,
            defaultSectionCount: 5,
            presentDefaultSectionCount: 5,
            populatedSectionCount: 2,
            missingSections: [],
            runtimePipeline: {
                configuredMode: 'json',
                providerNames: ['json'],
                providerCount: 1,
                claudeMemEnabled: false,
            },
        })).toEqual({
            title: 'HyperNexus adapter not active in the runtime pipeline',
            detail: 'Core reports the active memory pipeline as json with json. The adapter file can still exist on disk, but HyperNexus is not currently writing new memories through nexus.',
            title: 'TormentNexus adapter not active in the runtime pipeline',
            detail: 'Core reports the active memory pipeline as json with json. The adapter file can still exist on disk, but TormentNexus is not currently writing new memories through tormentnexus.',
            tone: 'warning',
        });
    });
});