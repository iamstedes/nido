// Screenshots of the UI served by Vite and connected over HTTP to
// `agentctl desk-mock`, into docs/screenshots/:
//   node scripts/screenshots.mjs            (AGENTCTL=path/to/agentctl to pick the binary)
// It starts its own mock (speed 2, port 7352) and Vite (port 1431), so it
// does not clash with `npm run dev`.
import { spawn, execFileSync } from 'node:child_process';
import { createRequire } from 'node:module';
import { existsSync, mkdirSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { fileURLToPath } from 'node:url';
import { join } from 'node:path';

const require = createRequire(import.meta.url);
const { chromium } = require('playwright');
const root = fileURLToPath(new URL('..', import.meta.url));
const out = join(root, 'docs', 'screenshots');
mkdirSync(out, { recursive: true });

const MOCK = 'http://127.0.0.1:7352';
process.env.DESK_HTTP = MOCK;

function agentctl() {
  if (process.env.AGENTCTL) return process.env.AGENTCTL;
  const host = execFileSync('rustc', ['-vV'], { encoding: 'utf8' }).match(/^host: (\S+)$/m)[1];
  const p = join(root, 'src-tauri', 'binaries', `agentctl-${host}${process.platform === 'win32' ? '.exe' : ''}`);
  if (!existsSync(p)) throw new Error(`${p} missing: run npm run sidecar, or set AGENTCTL`);
  return p;
}

const sock = join(tmpdir(), `nido-shots-${process.pid}.sock`);
const mock = spawn(agentctl(), ['desk-mock', '--speed', '2', '--socket', sock, '--addr', '127.0.0.1:7352'], { stdio: 'ignore' });
const { createServer } = await import('vite');
const vite = await createServer({ root, configFile: join(root, 'vite.config.ts'), server: { port: 1431, strictPort: true }, logLevel: 'warn' });
await vite.listen();

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
async function tree() {
  try {
    return await (await fetch(`${MOCK}/desk/v1/tree`)).json();
  } catch {
    return null;
  }
}
async function until(pred, what, ms = 60000) {
  const end = Date.now() + ms;
  while (Date.now() < end) {
    const t = await tree();
    if (t && pred(t)) return t;
    await sleep(250);
  }
  throw new Error(`timed out waiting for ${what}`);
}

const browser = await chromium.launch();
const shots = [];
try {
  const ctx = await browser.newContext({ viewport: { width: 400, height: 600 }, deviceScaleFactor: 2, colorScheme: 'dark' });
  const page = await ctx.newPage();
  page.on('pageerror', (e) => console.error('pageerror', e.message));
  const shoot = async (name, sel = '.deck') => {
    await page.locator(sel).first().screenshot({ path: join(out, name), animations: 'disabled' });
    shots.push(name);
    console.log(name);
  };

  // 1. Expanded, three subagents working (before the permission request).
  await until((t) => t.sessions[0]?.nodes.length >= 4 && t.permissions.length === 0, 'three subagents');
  await page.goto('http://127.0.0.1:1431/?view=expanded');
  await page.waitForSelector('[data-node]');
  await sleep(600);
  await shoot('estesa.png');

  // 2. Compact: avatars with their state.
  await page.goto('http://127.0.0.1:1431/?view=compact');
  await page.waitForSelector('.compact [data-node]');
  await sleep(600);
  await shoot('compatta.png');

  // 3. A permission request open: inline, then in the inspector.
  await until((t) => t.permissions.some((p) => p.state === 'open'), 'a permission request');
  await page.goto('http://127.0.0.1:1431/?view=expanded');
  await page.waitForSelector('.node.needs_attention');
  await sleep(600);
  await shoot('permesso-aperto.png');
  await page.goto('http://127.0.0.1:1431/?view=compact');
  await page.waitForSelector('.compact .pet.needs_attention');
  await sleep(400);
  await shoot('compatta-permesso.png');
  await page.goto('http://127.0.0.1:1431/?view=expanded&select=waiting');
  await page.waitForSelector('.inspector .perm');
  await sleep(600);
  await shoot('inspector-permesso.png');

  // 4. The voice layer speaking for the parent (voice://speaking, simulated).
  const rootId = (await tree()).sessions[0].nodes[0].id;
  await page.evaluate((id) => window.deskDebug.speak(id, 10000), rootId);
  await sleep(500);
  await shoot('voce.png');

  // 5. Deny from the inspector: the outcome shows.
  await page.locator('.inspector button.deny').click();
  await page.waitForSelector('.note.denied', { timeout: 5000 }).catch(() => {});
  await sleep(300);
  await shoot('permesso-negato.png');

  // 6. A finished subagent in the inspector: tokens, cost, duration.
  const t = await until((x) => x.sessions[0].nodes.some((n) => n.role === 'explore' && n.endedAt), 'a finished subagent');
  const done = t.sessions[0].nodes.find((n) => n.role === 'explore' && n.endedAt);
  await page.goto(`http://127.0.0.1:1431/?view=expanded&select=${encodeURIComponent(done.id)}`);
  await page.waitForSelector('.inspector');
  await sleep(600);
  await shoot('inspector-finito.png');
} finally {
  await browser.close();
  await vite.close();
  mock.kill();
  rmSync(sock, { force: true });
}
console.log(`${shots.length} screenshots in ${out}`);
