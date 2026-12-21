'use client';

import * as React from 'react';
import { useInterpolatedValues } from './use-interpolated-values';

export interface SmoothBarDatum {
    /** Axis label for the bar (time, tool name, ...). Shown in the readout and as first/last axis labels. */
    label: string;
    value: number;
    tone?: 'default' | 'error';
    /** Native tooltip text for the bar. */
    title?: string;
}

interface SmoothBarsProps {
    data: SmoothBarDatum[];
    /** Chart area height in px (default 192). */
    heightPx?: number;
    /** Formats the readout value (default: locale string of the rounded value). */
    formatValue?: (value: number) => string;
    barClassName?: string;
    errorBarClassName?: string;
    /** Readout + axis label color classes (default: semantic foreground, adapts to theme). */
    labelClassName?: string;
    mutedLabelClassName?: string;
}

/**
 * SmoothBars — vertical bar chart built to Robert's dashboard spec
 * (Dec 21, 2026): realtime data with 60fps interpolation and LARGE,
 * high-contrast labels.
 *
 * - Bar heights are interpolated with useInterpolatedValues (rAF lerp,
 *   easeOutCubic) whenever the polled data changes — bars glide between
 *   samples instead of jumping once per poll.
 * - A large readout line (28px extrabold value, 16px semibold label)
 *   shows the hovered bar, defaulting to the latest bar, so the current
 *   value is readable across the room at any series density.
 * - First/last axis labels render at 15px semibold in full-contrast
 *   foreground — no tiny grey text on this surface.
 */
export default function SmoothBars({
    data,
    heightPx = 192,
    formatValue,
    barClassName = 'bg-sky-500/70 hover:bg-sky-400',
    errorBarClassName = 'bg-red-500/70 hover:bg-red-400',
    labelClassName = 'text-foreground',
    mutedLabelClassName = 'text-foreground/70',
}: SmoothBarsProps) {
    const targets = React.useMemo(() => data.map((d) => d.value), [data]);
    const animated = useInterpolatedValues(targets);
    const [hovered, setHovered] = React.useState<number | null>(null);

    const max = Math.max(1, ...targets);
    const readoutIndex = hovered !== null && hovered < data.length ? hovered : data.length - 1;
    const readout = readoutIndex >= 0 ? data[readoutIndex] : undefined;
    const format = formatValue ?? ((v: number) => Math.round(v).toLocaleString());

    return (
        <div data-testid="smooth-bars">
            {/* Large current-value readout: hovered bar, defaulting to latest. */}
            <div className="flex items-baseline gap-3 mb-3 min-h-[36px]">
                {readout ? (
                    <>
                        <span className={`text-[28px] leading-none font-extrabold tabular-nums ${labelClassName}`}>
                            {format(readout.value)}
                        </span>
                        <span className={`text-base font-semibold truncate ${mutedLabelClassName}`}>
                            {readout.label}
                        </span>
                    </>
                ) : (
                    <span className={`text-base font-semibold ${mutedLabelClassName}`}>No data</span>
                )}
            </div>

            <div
                className="flex items-end gap-px"
                style={{ height: heightPx }}
                onMouseLeave={() => setHovered(null)}
            >
                {data.map((d, i) => {
                    const v = animated[i] ?? 0;
                    const pct = Math.max(0, Math.min(100, (v / max) * 100));
                    return (
                        <div
                            key={i}
                            className={`flex-1 rounded-t transition-colors ${
                                d.tone === 'error' ? errorBarClassName : barClassName
                            }`}
                            style={{ height: `${Math.max(2, pct)}%` }}
                            title={d.title ?? `${d.label}: ${format(d.value)}`}
                            onMouseEnter={() => setHovered(i)}
                        />
                    );
                })}
            </div>

            {/* First / last axis labels — large and high-contrast. */}
            {data.length > 0 && (
                <div className={`flex justify-between text-[15px] font-semibold mt-2 ${labelClassName}`}>
                    <span>{data[0].label}</span>
                    <span>{data[data.length - 1].label}</span>
                </div>
            )}
        </div>
    );
}
