import RouteAlias from "@/components/RouteAlias";

// Deep-link alias preserved (Directive §3B): this route is not a screen.
// Retargeted Dec 18, 2026 (audit fix batch): unlike the other former
// #mission-control placeholders, this folder has no in-folder view and
// no dedicated runtime surface exists anywhere in the tree, so the
// alias now points at the closest real parent surface — the home
// health section, which serves kernel/MCP process and service health —
// instead of the generic mission-control anchor.
// Target kept as a literal so the alias stays greppable and testable.
export default function RedirectPage() {
	return <RouteAlias to="/dashboard#health-metrics" />;
}
