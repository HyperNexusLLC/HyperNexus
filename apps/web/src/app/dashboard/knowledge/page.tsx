import RouteAlias from "@/components/RouteAlias";

// Deep-link alias preserved (Directive §3B): this route is not a screen.
// Target kept as a literal so the alias stays greppable and testable.
export default function RedirectPage() {
	return <RouteAlias to="/dashboard#memory-graphrag" label="Memory & Knowledge" />;
}
