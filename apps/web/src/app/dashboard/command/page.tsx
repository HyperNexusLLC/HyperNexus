import CommandDashboard from "./view";

// Standalone Command Center screen. This route used to be a deep-link alias
// dumping onto the dashboard home's generic #mission-control anchor,
// even though a real Command Center view (/api/commands and /api/commands/execute) has existed in this
// folder all along. The route now renders that view directly — the
// Dec 15, 2026 pattern (knowledge/council/director/squads) applied to
// the Dec 18, 2026 audit's placeholder stubs.
export default function Page() {
	return <CommandDashboard />;
}
