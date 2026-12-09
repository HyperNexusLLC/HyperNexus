export interface WorkflowFilterItem {
	id: string;
	name: string;
}

// Case-insensitive substring filter over the workflow name and id shown in
// the Library sidebar. An empty/whitespace query returns the list unchanged.
export function filterWorkflows<T extends WorkflowFilterItem>(workflows: T[], query: string): T[] {
	const q = query.trim().toLowerCase();
	if (!q) return workflows;
	return workflows.filter(
		(w) => w.name.toLowerCase().includes(q) || w.id.toLowerCase().includes(q),
	);
}
