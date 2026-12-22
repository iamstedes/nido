import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { fileURLToPath } from 'node:url';

// In a browser (npm run dev) the UI talks to the daemon over HTTP: /desk/v1
// is proxied to the loopback listener of `agentctl desk-mock` (or of the
// real daemon), so the page stays same-origin. Inside Tauri the Rust core
// talks to the daemon over its unix socket and none of this is used.
const daemon = process.env.DESK_HTTP ?? 'http://127.0.0.1:7351';

export default defineConfig({
  plugins: [svelte()],
  clearScreen: false,
  resolve: {
    alias: {
      $contract: fileURLToPath(new URL('./contract', import.meta.url)),
      $lib: fileURLToPath(new URL('./src/lib', import.meta.url)),
    },
  },
  server: {
    port: 1420,
    strictPort: true,
    host: '127.0.0.1',
    proxy: { '/desk/v1': { target: daemon, changeOrigin: true }, '/hooks/v1': { target: daemon, changeOrigin: true } },
    watch: { ignored: ['**/src-tauri/**'] },
  },
  build: { target: 'es2022', outDir: 'dist', emptyOutDir: true },
  test: { include: ['src/**/*.test.ts'], environment: 'node', setupFiles: ['src/test-language.ts'] },
});
