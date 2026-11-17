export interface AuditFilterItem {
	action?: string | null;
	agentId?: string | null;
	level?: string | null;
	details?: unknown;
}

// Case-insensitive substring filter over the visible audit fields (action,
// agent/source, level, and details). An empty/whitespace query returns the
// list unchanged. Non-string fields are ignored rather than throwing.
export function filterAuditLogs<T extends AuditFilterItem>(logs: T[], query: string): T[] {
	const q = query.trim().toLowerCase();
	if (!q) return logs;
	const matches = (value: string | null | undefined) =>
		typeof value === "string" && value.toLowerCase().includes(q);
	return logs.filter((log) => {
		if (matches(log.action) || matches(log.agentId) || matches(log.level)) return true;
		if (log.details == null) return false;
		const detailsText = typeof log.details === "string" ? log.details : JSON.stringify(log.details);
		return typeof detailsText === "string" && detailsText.toLowerCase().includes(q);
	});
}
