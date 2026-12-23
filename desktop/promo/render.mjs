// node render.mjs en full | node render.mjs en 0.5,2.2,...   (stills). `en`, `it`: the first video; `owls`: the second.
import { createRequire } from 'node:module'; import { execFileSync } from 'node:child_process'; import { mkdirSync, rmSync, readdirSync } from 'node:fs';
import { createServer } from 'vite'; const { chromium } = createRequire(import.meta.url)('playwright');
const [lang = 'en', mode = 'full'] = process.argv.slice(2), here = import.meta.dirname, port = { it: 1462, owls: 1463 }[lang] ?? 1461, url = `http://127.0.0.1:${port}/${lang === 'owls' ? 'owls/' : '?lang=' + lang}`, FPS = 60, stills = mode === 'full' ? null : mode.split(',').map(Number);
const dir = `${here}/out/${stills ? 'stills' : 'f'}-${lang}`; rmSync(dir, { recursive: true, force: true }); mkdirSync(dir, { recursive: true });
const vite = await createServer({ configFile: here + '/vite.config.mjs', cacheDir: here + '/out/.vite-' + lang, server: { port } }); await vite.listen();
const K = stills ? 1 : 4, want = stills && new Set(stills.map((t) => Math.round(t * FPS)));
const b = await chromium.launch({ args: ['--force-color-profile=srgb'] });
async function worker(k) {
  const page = await b.newPage({ viewport: { width: 1080, height: 1920 }, colorScheme: 'dark', locale: lang === 'it' ? 'it-IT' : 'en-US' });
  page.on('pageerror', (e) => console.log('ERR', e.message)); page.on('console', (m) => ['error', 'warning'].includes(m.type()) && console.log(m.text().slice(0, 300)));
  await page.addInitScript({ path: here + '/clock.js' }); await page.goto(url); await page.waitForFunction('window.__go', null, { polling: 100 });
  const meta = await page.evaluate('__meta'), N = Math.round(meta.DUR * FPS), a = Math.floor(N * k / K), z = stills ? Math.max(...want) + 1 : Math.floor(N * (k + 1) / K);
  for (let i = 0; i < z; i++) {
    const t = i / FPS, shot = stills ? want.has(i) : i >= a; const cur = await page.evaluate(`__step(${t}, ${shot}).then(()=>__cursor)`);
    if (cur) await page.mouse.move(...cur); 
    if (meta.clicks.some((c) => Math.round(c * FPS) === i)) { await page.mouse.down(); await page.mouse.up(); }
    if (shot) await page.screenshot({ path: `${dir}/${String(i).padStart(5, '0')}.jpg`, type: 'jpeg', quality: stills ? 80 : 97 });
  }
  if (k === K - 1) console.log(lang, await page.evaluate('__log')); await page.close();
}
const t0 = Date.now(); await Promise.all(Array.from({ length: K }, (_, k) => worker(k))); await b.close(); await vite.close();
console.log('rendered', readdirSync(dir).length, 'in', ((Date.now() - t0) / 1000).toFixed(0) + 's');
if (stills) execFileSync('ffmpeg', ['-v', 'error', '-y', '-pattern_type', 'glob', '-i', dir + '/*.jpg', '-vf', `scale=360:-1,tile=6x${Math.ceil(want.size / 6)}:padding=6`, '-frames:v', '1', `${here}/out/sheet-${lang}.jpg`]);
process.exit(0);
