// The images of the root README, into docs/screenshots/readme/:
//   AGENTCTL=path/to/agentctl node scripts/readme-media.mjs
// The real UI served by Vite, with the synthetic sessions of `agentctl desk-mock`,
// on a drawn background. Needs Playwright with Chromium, and ffmpeg with libwebp.
import { spawn, execFileSync } from 'node:child_process';
import { createRequire } from 'node:module';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { fileURLToPath } from 'node:url';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const root = fileURLToPath(new URL('..', import.meta.url));
const out = join(root, 'docs', 'screenshots', 'readme');
const tmp = mkdtempSync(join(tmpdir(), 'nido-readme-'));
mkdirSync(out, { recursive: true });
if (!process.env.AGENTCTL) throw new Error('set AGENTCTL to a built agentctl');

const MOCK = 'http://127.0.0.1:7362';
process.env.DESK_HTTP = MOCK;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

let mock;
async function startMock(...flags) {
  if (mock) {
    const gone = new Promise((r) => mock.once('exit', r));
    mock.kill();
    await gone;
  }
  mock = spawn(process.env.AGENTCTL, ['desk-mock', '--socket', join(tmp, 'm.sock'), '--addr', '127.0.0.1:7362', ...flags], { stdio: 'ignore', env: { ...process.env, NIDO_LANG: 'en' } });
  for (let i = 0; i < 50; i++) {
    if (await fetch(`${MOCK}/desk/v1/tree`).then((r) => r.ok, () => false)) return;
    await sleep(100);
  }
  throw new Error('the mock did not start');
}
async function until(pred, what) {
  for (let i = 0; i < 200; i++) {
    if (pred(await (await fetch(`${MOCK}/desk/v1/tree`)).json())) return;
    await sleep(100);
  }
  throw new Error(`timed out waiting for ${what}`);
}

const { createServer } = await import('vite');
const vite = await createServer({ root, configFile: join(root, 'vite.config.ts'), server: { port: 1441, strictPort: true }, logLevel: 'warn' });
await vite.listen();
const browser = await chromium.launch();

async function open(width, height, scale, editor) {
  const page = await browser.newPage({ viewport: { width, height }, deviceScaleFactor: scale, colorScheme: 'dark', locale: 'en-US' });
  await page.goto('http://127.0.0.1:1441/?view=pill');
  await page.waitForSelector('.critter');
  await page.evaluate((editor) => {
    const css = document.createElement('style');
    css.textContent = `
      html { background: linear-gradient(160deg, #23304d 0%, #5b4a6e 52%, #d98a62 100%) !important; }
      body, #app { background: transparent !important; }
      #app { padding-top: 18px; box-sizing: border-box; position: relative; z-index: 1; }
      #bg { position: fixed; left: 50%; top: 96px; width: 760px; height: 420px; margin-left: -380px; border-radius: 14px;
        background: #14161dd9; box-shadow: 0 24px 60px #0006; padding: 52px 40px; box-sizing: border-box; }
      #bg::before { content: ''; position: absolute; left: 18px; top: 17px; width: 11px; height: 11px; border-radius: 50%;
        background: #ffffff2e; box-shadow: 19px 0 #ffffff2e, 38px 0 #ffffff2e; }
      #bg i { display: block; height: 8px; border-radius: 4px; margin-bottom: 15px; opacity: .3; }
      #cursor { position: fixed; z-index: 9; left: 0; top: 0; pointer-events: none; opacity: 0; transition: opacity .2s; }`;
    document.head.append(css);
    if (!editor) return;
    const bg = document.createElement('div');
    bg.id = 'bg';
    const line = (x, w, c) => `<i style="margin-left:${x}px;width:${w}px;background:${c}"></i>`;
    bg.innerHTML = [[0, 210, '#a6d9ff'], [0, 320, '#bec6d2'], [28, 260, '#ffb078'], [28, 390, '#bec6d2'], [56, 300, '#84e7be'], [56, 230, '#bec6d2'],
      [28, 120, '#ffb078'], [0, 40, '#bec6d2'], [0, 280, '#a6d9ff'], [28, 340, '#bec6d2'], [28, 180, '#84e7be']].map((l) => line(...l)).join('');
    document.body.append(bg);
    const cur = document.createElement('div');
    cur.id = 'cursor';
    cur.innerHTML = '<svg width="20" height="24" viewBox="0 0 20 24"><path d="M2 2v17l4.6-4.2 3 6.7 3-1.3-3-6.5H16z" fill="#111" stroke="#fff" stroke-width="1.6"/></svg>';
    document.body.append(cur);
    addEventListener('pointermove', (e) => { cur.style.opacity = '1'; cur.style.transform = `translate(${e.clientX}px,${e.clientY}px)`; }, true);
  }, editor);
  return page;
}
const still = async (page, name) => {
  await sleep(900); // the opening spring and the sprites
  const png = join(tmp, 'still.png');
  await page.screenshot({ path: png });
  execFileSync('ffmpeg', ['-v', 'error', '-y', '-i', png, '-c:v', 'libwebp', '-quality', '90', join(out, name)]);
  await page.close();
  console.log(name);
};

try {
  // A permission arrives, gets approved, and the pill closes again.
  await startMock();
  let page = await open(880, 330, 1.5, true);
  await until((t) => t.sessions[0].nodes.length >= 4, 'three subagents');
  await sleep(3000);
  const frames = [];
  let recording = true;
  const recorder = (async () => {
    while (recording) {
      const file = join(tmp, `f${String(frames.length).padStart(4, '0')}.png`);
      frames.push({ file, at: Date.now() });
      await page.screenshot({ path: file });
      await sleep(Math.max(0, 66 - (Date.now() - frames.at(-1).at)));
    }
  })();
  const allow = page.locator('.perm .allow');
  await allow.waitFor();
  await sleep(1300);
  const box = await allow.boundingBox();
  await page.mouse.move(640, 290);
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2, { steps: 24 });
  await sleep(350);
  await page.mouse.down();
  await page.mouse.up();
  await sleep(600);
  await page.mouse.move(700, 300, { steps: 16 });
  await sleep(1800);
  recording = false;
  await recorder;
  await page.close();
  const list = frames.map((f, i) => `file '${f.file}'\nduration ${(((frames[i + 1]?.at ?? f.at + 900) - f.at) / 1000).toFixed(3)}`).join('\n');
  writeFileSync(join(tmp, 'list.txt'), `${list}\nfile '${frames.at(-1).file}'\n`);
  execFileSync('ffmpeg', ['-v', 'error', '-y', '-f', 'concat', '-safe', '0', '-i', join(tmp, 'list.txt'), '-vf', 'fps=15',
    '-c:v', 'libwebp_anim', '-quality', '82', '-compression_level', '6', '-loop', '0', join(out, 'hero.webp')]);
  console.log(`hero.webp, from ${frames.length} frames`);

  // The list of sessions, and a follow-up for one of them.
  await startMock();
  page = await open(460, 580, 2, false);
  await until((t) => t.sessions[0].nodes.length >= 4, 'three subagents');
  await page.locator('.all').click();
  await still(page, 'sessions.webp');
  page = await open(460, 580, 2, false);
  await page.locator('.critter').first().click();
  await page.locator('textarea').first().fill('When you are done, open the pull request');
  await still(page, 'follow-up.webp');

  // The bird of a project: the toucan chosen, so the picture has more than the two usual ones.
  page = await open(460, 580, 2, false);
  await page.locator('.critter').first().click();
  await page.getByRole('button', { name: 'More actions' }).click();
  await page.getByRole('button', { name: 'Change the bird' }).click();
  await page.locator('.picker label', { hasText: 'Toucan' }).click();
  await page.locator('.picker h3').hover(); // off the choices, but still in the pill: outside it would close
  await still(page, 'birds.webp');

  // A question with its options.
  await startMock('--question');
  page = await open(460, 316, 2, false);
  await page.getByText(/^Red/).waitFor();
  await still(page, 'question.webp');
} finally {
  await browser.close();
  await vite.close();
  mock?.kill();
  rmSync(tmp, { recursive: true, force: true });
}
