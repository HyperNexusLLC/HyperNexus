import { defineConfig } from 'vitest/config';

// Root-level vitest config (2026-12-07). Without it, `vitest run` from the
// repo root sweeps archive/** and vendor/** third-party trees — thousands of
// incompatible tests that fail on missing private packages and blow past the
// 400s mark (the "hanging suite" mystery). Per-package runs use their own
// configs; apps/web resolves its @/ path aliases in its own config, so the
// authoritative web suite is:
//     cd apps/web && node ../../node_modules/vitest/vitest.mjs run
// (root `node node_modules/vitest/vitest.mjs run` lacks those aliases and
// reports `Cannot find package '@/lib/...'` — a runner-config artifact, not a
// code failure.)
export default defineConfig({
    test: {
        // agents/maestro tests (and others) use describe/it/expect as
        // globals without importing vitest — the project was authored
        // against a globals:true config that was never committed.
        globals: true,
        // jsdom required: renderer tests (and several others) touch window,
        // document, and DOM APIs. The project was authored against a DOM
        // test environment.
        environment: 'jsdom',
        // jest-dom matchers (toBeInTheDocument, toHaveAttribute, etc.)
        // plus global mocks for window.maestro, lucide-react, ResizeObserver.
        setupFiles: ['agents/maestro/src/__tests__/setup.ts'],
        // Setting exclude REPLACES vitest's defaults, so restate the common
        // ones alongside the archive/vendor exclusions this file exists for.
        exclude: [
            '**/node_modules/**',
            '**/dist/**',
            '**/.next/**',
            '**/.next-dev/**',
            '**/.next-build/**',
            // Stale standalone-build snapshots (`.next-build-locked-*`, left by
            // interrupted temp-dir builds) contain COPIES of test files that
            // fail on unresolvable @/ aliases — vitest must never sweep them.
            '**/.next-build-locked*/**',
            // Same class as .next-build-locked*: deploy-artifacts/ holds a full
            // standalone-build snapshot whose embedded test copies fail on
            // unresolvable @/ aliases — stale build output, never test truth.
            '**/deploy-artifacts/**',
            '**/archive/**',
            '**/vendor/**',
        ],
    },
});
