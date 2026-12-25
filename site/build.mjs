// Puts the public page together: `node site/build.mjs [folder]`, _site by default. Node 22.18 or later, no packages.
// The page keeps no copy of what the repository already has: the download links come from README.md,
// the birds from the app's own code, the pictures and the font from the app's folders.
import { cpSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { stripTypeScriptTypes } from 'node:module';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const site = dirname(fileURLToPath(import.meta.url));
const root = dirname(site);
const out = resolve(process.argv[2] ?? join(root, '_site'));
if (root.startsWith(out) || site.startsWith(out)) throw new Error(`${out} would delete the repository`);

const readme = readFileSync(join(root, 'README.md'), 'utf8');
function link(name, pattern) {
  const found = [...new Set(readme.match(pattern) ?? [])];
  if (found.length !== 1) throw new Error(`README.md: ${found.length} links for ${name}, expected one`);
  return found[0];
}
const base = String.raw`https://github\.com/tinyoddthings/nido/releases/`;
const values = {
  windows: link('Windows', new RegExp(base + String.raw`download/[^)\s]+_x64-setup\.exe`, 'g')),
  macArm: link('Apple Silicon', new RegExp(base + String.raw`download/[^)\s]+_macos-apple-silicon\.dmg`, 'g')),
  macIntel: link('Mac with Intel', new RegExp(base + String.raw`download/[^)\s]+_macos-intel\.dmg`, 'g')),
  release: link('the release page', new RegExp(base + String.raw`tag/[^)\s]+`, 'g')),
};
values.version = /desktop-v(\d+\.\d+\.\d+)/.exec(values.release)[1];
const tag = values.release.split('/').pop();
for (const [name, url] of Object.entries(values))
  if (name !== 'version' && !url.includes(`/${tag}`)) throw new Error(`README.md: ${name} isn't from ${tag}`);

rmSync(out, { recursive: true, force: true });
mkdirSync(out, { recursive: true });
const page = readFileSync(join(site, 'index.html'), 'utf8').replace(/\{\{(\w+)\}\}/g, (_, key) => {
  if (!(key in values)) throw new Error(`index.html: unknown {{${key}}}`);
  return values[key];
});
writeFileSync(join(out, 'index.html'), page);
for (const file of ['page.css', 'page.js', 'hero-still.webp', 'share.png']) cpSync(join(site, file), join(out, file));
for (const file of ['birds', 'species'])
  writeFileSync(join(out, `${file}.js`), stripTypeScriptTypes(readFileSync(join(root, `desktop/src/lib/pixel/${file}.ts`), 'utf8')));
for (const file of ['hero', 'sessions', 'question', 'follow-up'])
  cpSync(join(root, `desktop/docs/screenshots/readme/${file}.webp`), join(out, `${file}.webp`));
for (const file of ['Inter.woff2', 'OFL-inter.txt'])
  cpSync(join(root, 'desktop/src/assets/fonts', file), join(out, file));
cpSync(join(root, 'desktop/src-tauri/icons/128x128.png'), join(out, 'icon.png'));
console.log(`${out}: Nidō ${values.version}`);
