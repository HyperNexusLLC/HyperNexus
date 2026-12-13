import type { ComponentType } from "react";

export type AggregatedServer = {
	uuid?: string;
	name: string;
	status: string;
	toolCount: number;
	runtimeState?: string;
	warmupState?: string;
	runtimeConnected?: boolean;
	advertisedToolCount?: number;
	advertisedSource?: string;
	lastConnectedAt?: string | null;
	lastError?: string | null;
	metadataStatus?: string;
	metadataSource?: string;
	metadataToolCount?: number;
	lastSuccessfulBinaryLoadAt?: string;
	config?: {
		command?: string;
		args?: string[];
		env?: string[];
	};
};

export type ManagedServerMetadata = {
	uuid: string;
	name: string;
	type?: "STDIO" | "SSE" | "STREAMABLE_HTTP";
	description?: string | null;
	command?: string | null;
	args?: string[];
	env?: Record<string, string>;
	url?: string | null;
	bearerToken?: string | null;
	headers?: Record<string, string>;
	always_on?: boolean;
	_meta?: {
		status?: string;
		metadataSource?: string;
		toolCount?: number;
		lastSuccessfulBinaryLoadAt?: string;
	} | null;
};

export type BulkDiscoveryOperationState = {
	mode: "all" | "unresolved";
	completedCount: number;
	totalCount: number;
};

export type AggregatedTool = {
	name: string;
	description: string;
	server: string;
};

export type StatusSummary = {
	initialized: boolean;
	serverCount: number;
	toolCount: number;
	connectedCount: number;
};

export type QuickLinkCardProps = {
	title: string;
	description: string;
	href: string;
	accentClass: string;
	icon: ComponentType<{ className?: string }>;
};

export type ServerConfigInput = {
	name: string;
	type: "STDIO" | "SSE" | "STREAMABLE_HTTP";
	command: string;
	args: string;
	url: string;
	bearerToken: string;
	headers: string;
	env: string;
};

export type BulkImportMutationResult =
	| unknown[]
	| {
			imported?: number;
	  };

export type BulkImportClassification = {
	newNames: string[];
	updatingNames: string[];
};

export type ManagedServerHealth = {
	status?: string;
	crashCount?: number;
	maxAttempts?: number;
};
