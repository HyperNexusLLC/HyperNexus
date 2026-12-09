import { existsSync } from "node:fs";
import { join } from "node:path";

export function nexusStateDir(root: string): string {
	const preferred = join(root, ".nexus");
	if (existsSync(preferred)) return preferred;
	const legacy = join(root, ".torment" + "nexus");
	return existsSync(legacy) ? legacy : preferred;
}
