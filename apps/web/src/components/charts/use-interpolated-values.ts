'use client';

import * as React from 'react';

/**
 * useInterpolatedValues — 60fps interpolation for chart values.
 *
 * Robert's dashboard spec (Dec 21, 2026): realtime graphs must animate
 * smoothly at display refresh rate instead of stepping once per poll.
 * Given the latest target values, this hook returns display values that
 * ease (easeOutCubic) from the previous sample to the newest over
 * `durationMs`, driven by a single requestAnimationFrame loop inside the
 * chart component — no extra network traffic.
 *
 * Pause behavior: requestAnimationFrame is inherently paused by the
 * browser while the tab is hidden, and a change that arrives while
 * document.hidden is applied immediately without starting a loop, so a
 * background tab never burns frames on chart animation.
 *
 * New series entries (index beyond the previous array) start from 0 so
 * new bars grow in; removed entries simply drop off.
 */
export function useInterpolatedValues(targets: number[], durationMs = 700): number[] {
    // Depend on the serialized values, not array identity: parents compute
    // target arrays inline during render, and a fresh array identity must
    // not restart the tween on every render.
    const key = targets.join('|');
    const [display, setDisplay] = React.useState<number[]>([]);
    const displayRef = React.useRef<number[]>([]);

    React.useEffect(() => {
        const targetVals = key === '' ? [] : key.split('|').map(Number);
        if (document.hidden) {
            displayRef.current = targetVals;
            setDisplay(targetVals);
            return;
        }
        const from = targetVals.map((_, i) => displayRef.current[i] ?? 0);
        let raf = 0;
        const start = performance.now();
        const tick = (now: number) => {
            const t = Math.min(1, (now - start) / durationMs);
            const eased = 1 - Math.pow(1 - t, 3);
            const next = targetVals.map((target, i) => from[i] + (target - from[i]) * eased);
            displayRef.current = next;
            setDisplay(next);
            if (t < 1) {
                raf = requestAnimationFrame(tick);
            }
        };
        raf = requestAnimationFrame(tick);
        return () => cancelAnimationFrame(raf);
    }, [key, durationMs]);

    // Always return an array aligned with the current targets so consumers
    // can index freely even on the first frame before the tween runs.
    return targets.map((_, i) => display[i] ?? 0);
}
