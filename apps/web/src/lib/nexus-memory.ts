export interface NexusMemoryState {
	ready?: boolean;
	enabled?: boolean;
	storeExists?: boolean;
	storePath?: string | null;
	totalEntries?: number;
	sectionCount?: number;
	defaultSectionCount?: number;
	presentDefaultSectionCount?: number;
	missingSections?: string[];
	lastUpdatedAt?: string | null;
}

export interface NexusMemoryWireState {
	nexus?: NexusMemoryState;
	/** Compatibility with existing kernels reporting the previous field name. */
	tormentnexus?: NexusMemoryState;
}

export function resolveNexusMemory(memory?: NexusMemoryWireState): NexusMemoryState | undefined {
	return memory?.nexus ?? memory?.tormentnexus;
}
