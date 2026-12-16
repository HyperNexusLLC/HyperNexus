import { resolve } from 'node:path';
import { createRequire } from 'node:module';
import { defineConfig, type PluginOption } from 'vite';
import libAssetsPlugin from '@laynezh/vite-plugin-lib-assets';
import makeManifestPlugin from './utils/plugins/make-manifest-plugin.js';
import { watchPublicPlugin, watchRebuildPlugin } from '@extension/hmr';
import { watchOption } from '@extension/vite-config';
import env, { IS_DEV, IS_PROD } from '@extension/env';
import { nodePolyfills } from 'vite-plugin-node-polyfills';

const rootDir = resolve(import.meta.dirname);

// vite-plugin-node-polyfills rewrites Node builtin imports in bundled modules
// to its shim specifiers (e.g. 'vite-plugin-node-polyfills/shims/buffer').
// When the importing module lives in a pnpm store path where the plugin
// package is not reachable by node resolution -- serialize-error, a
// webext-bridge dependency, is exactly that case -- Rollup fails to resolve
// the shim. Pin the shims to this package's own copy of the plugin (a direct
// dependency of chrome-extension) so resolution always succeeds.
const polyfillsPackageDir = resolve(createRequire(import.meta.url).resolve('vite-plugin-node-polyfills'), '..', '..');
const nodePolyfillShimAliases = ['buffer', 'process', 'global'].map(name => ({
  find: new RegExp(`^vite-plugin-node-polyfills/shims/${name}/?$`),
  replacement: resolve(polyfillsPackageDir, 'shims', name, 'dist', 'index.js'),
}));
const srcDir = resolve(rootDir, 'src');

const outDir = resolve(rootDir, '..', 'dist');
export default defineConfig({
  define: {
    'process.env': env,
  },
  envPrefix: ['VITE_', 'CEB_'],
  resolve: {
    alias: [
      ...nodePolyfillShimAliases,
      { find: '@root', replacement: rootDir },
      { find: '@src', replacement: srcDir },
      { find: '@assets', replacement: resolve(srcDir, 'assets') },
    ],
  },
  plugins: [
    libAssetsPlugin({
      outputPath: outDir,
    }) as PluginOption,
    watchPublicPlugin(),
    makeManifestPlugin({ outDir }),
    IS_DEV && watchRebuildPlugin({ reload: true, id: 'chrome-extension-hmr' }),
    nodePolyfills(),
  ],
  publicDir: resolve(rootDir, 'public'),
  build: {
    lib: {
      name: 'BackgroundScript',
      fileName: 'background',
      formats: ['es'],
      entry: resolve(srcDir, 'background', 'index.ts'),
    },
    outDir,
    emptyOutDir: false,
    sourcemap: IS_DEV,
    minify: IS_PROD,
    reportCompressedSize: IS_PROD,
    watch: watchOption,
    rollupOptions: {
      external: ['chrome'],
    },
  },
});
