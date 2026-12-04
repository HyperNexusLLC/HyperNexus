export function legacyNexusEnvKey(key: string): string {
	return "TORMENT" + "NEXUS_" + key;
}

export function nexusEnv(key: string): string | undefined {
	return process.env[`NEXUS_${key}`]?.trim() || process.env[legacyNexusEnvKey(key)]?.trim();
}
