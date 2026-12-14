import { defineConfig } from 'vitest/config';
import react from '@vitejs/plugin-react-swc';
import { resolve } from 'path';

export default defineConfig({
    plugins: [react()],
    test: {
        environment: 'jsdom',
        setupFiles: [resolve(__dirname, 'src/setupTests.ts')],
        globals: true,
        // Stale standalone-build snapshots hold COPIES of these tests that
        // fail on unresolvable paths — same class as root vitest.config.ts.
        exclude: [
            '**/node_modules/**',
            '**/dist/**',
            '**/.next/**',
            '**/.next-dev/**',
            '**/.next-build/**',
            '**/.next-build-locked*/**',
            '**/deploy-artifacts/**',
        ],
    },
    resolve: {
        alias: {
            '@src': resolve(__dirname, 'src'),
        },
    },
});
