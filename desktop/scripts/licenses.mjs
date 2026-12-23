// The licences of the libraries that end up inside the app:
//   npm run licenses              writes src-tauri/DEPENDENCY-LICENSES.txt
//   npm run licenses -- --check   fails if that file is out of date
// Run it after a change to Cargo.lock or package-lock.json. The installer carries the file.
//
// Rust: normal dependencies of the app on Windows, Linux and macOS, dictation included; build
// tools, tests and macros aren't in the program. npm: the modules Vite puts in the bundle.
// Go: agentctl uses only the standard library.
import { execFileSync } from 'node:child_process';
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join, relative, sep } from 'node:path';
import { fileURLToPath } from 'node:url';
import { build } from 'vite';

const root = fileURLToPath(new URL('..', import.meta.url));
const core = join(root, 'src-tauri');
const out = join(core, 'DEPENDENCY-LICENSES.txt');
const TARGETS = ['x86_64-pc-windows-msvc', 'x86_64-unknown-linux-gnu', 'x86_64-apple-darwin', 'aarch64-apple-darwin'];
const FEATURES = 'voice-audio,voice-whisper-rs,voice-download';
const NAMES = /^(licen[cs]e|copying|notice|copyright|unlicense)([-_.].*)?$/i;
const SKIP = new Set(['node_modules', 'target', '.git', 'tests', 'examples', 'benches']);

/** Licence files of a package, vendored C code included (whisper.cpp, for example). */
function licenceFiles(dir, base = dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const path = join(dir, e.name);
    if (e.isDirectory()) return SKIP.has(e.name) ? [] : licenceFiles(path, base);
    return NAMES.test(e.name) && !/\.(rs|spdx|py|sh)$/i.test(e.name) ? [relative(base, path)] : [];
  }).sort();
}

const packages = new Map();
function add(kind, name, version, licence, dir, url) {
  const texts = licenceFiles(dir).map((f) => ({
    file: f.split(sep).join('/'),
    text: readFileSync(join(dir, f), 'utf8').replace(/\r\n?/g, '\n').replace(/[ \t]+$/gm, '').trim(),
  })).filter((t) => t.text);
  packages.set(`${kind} ${name} ${version}`, { kind, name, version, licence, url, texts });
}

for (const target of TARGETS) {
  const meta = JSON.parse(execFileSync('cargo', ['metadata', '--locked', '--format-version', '1', '--features', FEATURES,
    '--filter-platform', target], { cwd: core, encoding: 'utf8', maxBuffer: 1 << 28, stdio: ['ignore', 'pipe', 'inherit'] }));
  const byId = new Map(meta.packages.map((p) => [p.id, p]));
  const nodes = new Map(meta.resolve.nodes.map((n) => [n.id, n]));
  const seen = new Set();
  const walk = (id) => {
    if (seen.has(id)) return;
    seen.add(id);
    const p = byId.get(id);
    if (p.targets.some((t) => t.kind.includes('proc-macro'))) return;
    if (p.source) {
      const licence = p.license ?? (p.license_file && `see ${p.license_file}`);
      if (!licence) throw new Error(`${p.name} ${p.version} declares no licence`);
      add('Rust', p.name, p.version, licence, dirname(p.manifest_path), p.repository);
    }
    for (const d of nodes.get(id).deps) if (d.dep_kinds.some((k) => k.kind === null)) walk(d.pkg);
  };
  walk(meta.resolve.root);
}

const bundle = await build({ root, configFile: join(root, 'vite.config.ts'), logLevel: 'error', build: { write: false } });
for (const id of [bundle].flat().flatMap((b) => b.output).flatMap((c) => Object.keys(c.modules ?? {}))) {
  const m = id.split('\0').join('').split('?')[0].match(/^(.*[\\/]node_modules[\\/](?:@[^\\/]+[\\/])?[^\\/]+)[\\/]/);
  if (!m) continue;
  const p = JSON.parse(readFileSync(join(m[1], 'package.json'), 'utf8'));
  if (!p.license) throw new Error(`${p.name} ${p.version} declares no licence`);
  add('npm', p.name, p.version, p.license, m[1], typeof p.repository === 'string' ? p.repository : p.repository?.url);
}

const goroot = execFileSync('go', ['env', 'GOROOT'], { encoding: 'utf8' }).trim();
const goLicence = readFileSync(join(goroot, 'LICENSE'), 'utf8').replace(/\r\n?/g, '\n').trim();

const list = [...packages.values()].sort((a, b) =>
  a.kind.localeCompare(b.kind, 'en') || a.name.localeCompare(b.name, 'en') || a.version.localeCompare(b.version, 'en', { numeric: true }));
const texts = new Map([[goLicence, ['Go standard library']]]);
for (const p of list) for (const t of p.texts) {
  if (!texts.has(t.text)) texts.set(t.text, []);
  texts.get(t.text).push(`${p.name} ${p.version} (${t.file})`);
}
const line = '='.repeat(80);
const result = [
  'Libraries inside Nidō, and their licences.',
  'Written by desktop/scripts/licenses.mjs: do not edit by hand.',
  '',
  'The list covers every system and dictation: one installer may hold fewer of them.',
  'Code and fonts copied into the repository are in THIRD-PARTY-LICENSES.md.',
  '',
  'Go    standard library | BSD-3-Clause | https://go.dev',
  'Rust  standard library | MIT OR Apache-2.0 | https://github.com/rust-lang/rust',
  ...list.map((p) => `${p.kind.padEnd(5)} ${p.name} ${p.version} | ${p.licence} | ${p.url ?? '-'}${p.texts.length ? '' : ' | no licence file in the package'}`),
  ...[...texts].flatMap(([text, users]) => ['', line, ...users, line, '', text]),
  '',
].join('\n');

if (process.argv.includes('--check')) {
  if (!existsSync(out) || readFileSync(out, 'utf8').replace(/\r\n/g, '\n') !== result) {
    console.error('DEPENDENCY-LICENSES.txt is out of date: run npm run licenses');
    process.exit(1);
  }
  console.log(`DEPENDENCY-LICENSES.txt is up to date (${list.length} libraries)`);
} else {
  writeFileSync(out, result);
  console.log(`${list.length} libraries, ${texts.size} licence texts → ${out}`);
}
