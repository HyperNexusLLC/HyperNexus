export interface SkillFilterItem {
	id: string;
	name: string;
	description: string;
}

// Case-insensitive substring filter over the fields a user can see in the
// Skill Library list. An empty/whitespace query returns the list unchanged.
export function filterSkills<T extends SkillFilterItem>(skills: T[], query: string): T[] {
	const q = query.trim().toLowerCase();
	if (!q) return skills;
	return skills.filter(
		(s) =>
			s.name.toLowerCase().includes(q) ||
			s.description.toLowerCase().includes(q) ||
			s.id.toLowerCase().includes(q),
	);
}
