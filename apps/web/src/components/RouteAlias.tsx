"use client";
import { useRouter } from "next/navigation";
import { useEffect } from "react";

/**
 * Shared target for deep-link route aliases (Directive §3B: merge duplicate
 * code paths).
 *
 * WHY THIS EXISTS: ~65 dashboard routes are not screens at all. Each was its
 * own 11-line `page.tsx` that rendered `null` and called `router.replace()`
 * into a real view. Duplicating that shell 65 times meant any change to the
 * redirect behaviour had to be made 65 times.
 *
 * WHY IT RENDERS A PLACEHOLDER INSTEAD OF `null`: four aliases (council,
 * director, squads, knowledge) showed a "Redirecting to …" message while the
 * other 65 flashed a blank screen. The blank screen is the worse failure mode
 * — it reads as a broken page on slow links. Lifting the placeholder up gives
 * all 69 aliases the clearer behaviour rather than flattening the good ones
 * down to `null` (Directive §3A: unambiguous states).
 *
 * STRUCTURAL SIDE EFFECT: these routes stay reachable as stable deep links
 * (that is the point of them), so this is a code-shape change only. No route
 * is added or removed, and no URL changes.
 *
 * REJECTED ALTERNATIVE: Next's server-side `redirect()` would be simpler, but
 * the existing shims are client-side `router.replace()` and swapping to a
 * server redirect changes when the navigation happens relative to hydration.
 * Out of scope for a de-duplication pass — see TODO for the follow-up.
 */
export default function RouteAlias({
	to,
	label,
}: {
	/** Static redirect target. A literal at every call site, so greppable. */
	to: string;
	/** Human name of the destination shown while redirecting. */
	label?: string;
}) {
	const router = useRouter();
	// `to` is a static literal at every call site, so the effect runs once.
	useEffect(() => {
		router.replace(to);
	}, [router, to]);

	const destination = label ?? "the requested view";

	return (
		<div className="flex min-h-screen items-center justify-center bg-black text-zinc-400">
			<p>Redirecting to {destination}&hellip;</p>
		</div>
	);
}