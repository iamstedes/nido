import { svelte } from '@sveltejs/vite-plugin-svelte';
import { resolve } from 'node:path';
const D = resolve(import.meta.dirname, '..');
export default { root: import.meta.dirname, plugins: [svelte({ configFile: false })], logLevel: 'warn', cacheDir: import.meta.dirname + '/out/.vite',
  resolve: { alias: { $contract: D + '/contract', $lib: D + '/src/lib', $app: D + '/src' } },
  server: { port: 1461, strictPort: true, host: '127.0.0.1', hmr: false, fs: { strict: false } } };
