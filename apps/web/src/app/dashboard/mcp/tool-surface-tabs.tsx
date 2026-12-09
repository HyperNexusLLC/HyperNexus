"use client";

/**
 * ToolSurfaceTabs composes the four MCP tool surfaces (catalog, AI tools,
 * always-on, inspector) onto the unified dashboard page as one compact tab
 * group.
 *
 * WHY: these views were orphaned by the middleware's route rewrite - every
 * legacy /dashboard/mcp/* route landed on the mcp-registry section with no
 * way to reach them (TODO P2 route drift, closed 2026-02-08). Mounting them
 * as tabs (rather than four stacked panels) keeps the unified page compact
 * per the UI-consolidation mandate while never regressing an advanced
 * surface: every view stays reachable one click away.
 *
 * ORDERING (frequency of use / task criticality): Catalog first (browse +
 * execute tools - the daily driver), then AI Tools (tool composition),
 * Always-On (resident servers), and Inspector last (admin/debug - the
 * directive's "secondary drawer" tier).
 *
 * QUERIES: tabs are lazy-mounted (only the active view renders), so switching
 * a tab fires only that view's tRPC queries instead of all four at once. The
 * old bare <CatalogDashboard /> mount fired one query; this keeps the same
 * cold cost.
 */

import { useState } from "react";
import CatalogDashboard from "./catalog/view";
import AIToolsDashboard from "./ai-tools/view";
import AlwaysOnToolsPage from "./always-on/view";
import InspectorDashboard from "./inspector/view";
import { isFeatureVisible } from "@/lib/ui-mode";

type ToolSurfaceId = "catalog" | "ai-tools" | "always-on" | "inspector";

const SURFACES: Array<{
  id: ToolSurfaceId;
  label: string;
  /** Zero-ambiguity affordance: what the tab contains and when to use it. */
  tip: string;
  render: () => React.ReactNode;
}> = [
  {
    id: "catalog",
    label: "📚 Catalog",
    tip: "Browse, search, and execute every tool advertised by the connected MCP servers - start here",
    render: () => <CatalogDashboard />,
  },
  {
    id: "ai-tools",
    label: "🤖 AI Tools",
    tip: "Tool composition surface: wire tools into agent capabilities and prompt pipelines",
    render: () => <AIToolsDashboard />,
  },
  {
    id: "always-on",
    label: "📌 Always-On",
    tip: "Resident always-on servers kept warm for zero cold-start latency - manage which stay connected",
    render: () => <AlwaysOnToolsPage />,
  },
  {
    id: "inspector",
    label: "🔬 Inspector",
    tip: "Admin/debug: inspect raw tool schemas, JSON-RPC traffic, and parity-gate evidence",
    render: () => <InspectorDashboard />,
  },
];

export function ToolSurfaceTabs() {
  // The whole group is an 'mcp'-class surface (competitor-equivalent tool
  // management), so it respects the parity/advanced mode switch as one unit.
  // Unknown feature ids are hidden by isFeatureVisible, so this returns false
  // only if 'mcp' is ever reclassified out of the visible set.
  const mcpVisible = isFeatureVisible("mcp");
  const [activeId, setActiveId] = useState<ToolSurfaceId>("catalog");
  const active = SURFACES.find((s) => s.id === activeId) ?? SURFACES[0];

  if (!mcpVisible) return null;

  return (
    <section
      aria-label="MCP tool surfaces"
      className="rounded-2xl border border-slate-800 bg-slate-900/70 p-4 space-y-3"
    >
      <div
        role="tablist"
        aria-label="MCP tool surfaces"
        className="flex flex-wrap items-center gap-1 border-b border-slate-800 pb-2"
      >
        {SURFACES.map((surface) => {
          const isActive = surface.id === active.id;
          return (
            <button
              key={surface.id}
              type="button"
              role="tab"
              aria-selected={isActive}
              title={surface.tip}
              onClick={() => setActiveId(surface.id)}
              className={`rounded px-3 py-1.5 text-xs font-mono transition-colors border ${
                isActive
                  ? "border-cyan-500/40 bg-cyan-500/10 text-white font-semibold"
                  : "border-slate-800 bg-zinc-950/60 text-slate-400 hover:text-slate-200"
              }`}
            >
              {surface.label}
            </button>
          );
        })}
      </div>
      <div role="tabpanel" aria-label={active.tip}>
        {active.render()}
      </div>
    </section>
  );
}
