"use client";
import { Sheet, SheetContent, SheetTrigger } from "@hypernexus/ui";
import { Button, StreamStatus } from "@hypernexus/ui";
import { Menu } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { productBrand } from "../lib/product-brand";

interface NavigationProps {
    versionLabel?: string;
}

// Primary dashboard surfaces, one flat list on a single surface (no
// tiered/advanced split): every standalone screen the operator needs
// daily, including the Dec 15, 2026 pages (knowledge, council,
// director, squads) and the Dec 18, 2026 pages (config, symbols,
// vault, workflow). The full route index lives in the dashboard
// home's surface directory; this bar carries the primary set.
const NAV_LINKS: Array<{ href: string; label: string }> = [
    { href: "/dashboard", label: "Dashboard" },
    { href: "/dashboard/swarm", label: "Swarm" },
    { href: "/dashboard/mcp", label: "MCP" },
    { href: "/dashboard/knowledge", label: "Knowledge" },
    { href: "/dashboard/council", label: "Council" },
    { href: "/dashboard/director", label: "Director" },
    { href: "/dashboard/squads", label: "Squads" },
    { href: "/dashboard/config", label: "Config" },
    { href: "/dashboard/symbols", label: "Symbols" },
    { href: "/dashboard/vault", label: "Vault" },
    { href: "/dashboard/workflow", label: "Workflow" },
    { href: "/dashboard/memory", label: "Memory" },
    { href: "/dashboard/account", label: "Account" },
    { href: "/dashboard/settings", label: "Settings" },
];

export function Navigation({ versionLabel = 'dev' }: NavigationProps) {
    const [open, setOpen] = useState(false);
    const isCloud = typeof window !== 'undefined' && (window.location.hostname.includes('hypernexus') || window.location.search.includes('brand=hypernexus'));

    return (
        <nav className="w-full bg-white dark:bg-zinc-900 border-b border-zinc-200 dark:border-zinc-800 px-6 py-4 flex items-center justify-between sticky top-0 z-50">
            <div className="flex items-center gap-6 min-w-0">
                <div className={`text-xl font-bold ${isCloud ? "bg-gradient-to-r from-blue-600 to-cyan-500" : "bg-gradient-to-r from-blue-500 to-purple-500"} bg-clip-text text-transparent`}>
                    {productBrand.name.toUpperCase()}
                    {isCloud ? "HYPERNEXUS" : "TORMENTNEXUS"}
                </div>
                {/* Desktop route links */}
                <div className="hidden lg:flex items-center gap-4 overflow-x-auto whitespace-nowrap">
                    {NAV_LINKS.map((link) => (
                        <Link
                            key={link.href}
                            href={link.href}
                            className="text-sm text-zinc-600 dark:text-zinc-400 hover:text-zinc-900 dark:hover:text-zinc-100 transition-colors"
                        >
                            {link.label}
                        </Link>
                    ))}
                </div>
            </div>

            {/* Mobile Navigation */}
            <div className="lg:hidden">
                <Sheet open={open} onOpenChange={setOpen}>
                    <SheetTrigger asChild>
                        <Button variant="ghost" size="icon">
                            <Menu className="h-6 w-6" />
                        </Button>
                    </SheetTrigger>
                    <SheetContent side="left" className="w-[300px] sm:w-[400px]">
                        <div className="flex flex-col gap-4 mt-8 h-full justify-between">
                            <div className="space-y-8 overflow-y-auto">
                                <div>
                                    <h3 className="text-sm font-semibold uppercase text-zinc-500 mb-4">NAVIGATION</h3>
                                    <div className="flex flex-col gap-1">
                                        {NAV_LINKS.map((link) => (
                                            <Link
                                                key={link.href}
                                                href={link.href}
                                                onClick={() => setOpen(false)}
                                                className="rounded-md px-2 py-1.5 text-sm text-zinc-700 dark:text-zinc-300 hover:bg-zinc-100 dark:hover:bg-zinc-800"
                                            >
                                                {link.label}
                                            </Link>
                                        ))}
                                    </div>
                                </div>
                                <div>
                                    <h3 className="text-sm font-semibold uppercase text-zinc-500 mb-4">SYSTEM STATUS</h3>
                                    <StreamStatus />
                                </div>
                            </div>
                            <div className="pt-8 border-t border-zinc-200 dark:border-zinc-800">
                                <span className="text-xs text-zinc-400">v{versionLabel}</span>
                            </div>
                        </div>
                    </SheetContent>
                </Sheet>
            </div>

            <div className="hidden md:flex items-center gap-4">
                <StreamStatus />
                <div className="text-xs text-zinc-400 border-l border-zinc-800 pl-4">
                    v{versionLabel}
                </div>
            </div>
        </nav>
    );
}
