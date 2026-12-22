// Builds agentctl (backend/) into src-tauri/binaries/ under the name Tauri's
// externalBin expects: agentctl-<target triple>[.exe].
//
//   node scripts/build-sidecar.mjs                 # this machine's triple (rustc -vV)
//   node scripts/build-sidecar.mjs --target aarch64-apple-darwin
//   node scripts/build-sidecar.mjs --all           # every triple below
//
// It is Nidō's own agentctl (backend/cmd/nido/agentctl, docs/BACKEND-NOSTRO.md).
// tauri dev and tauri build
// don't run this script: run it first, and they take what it built.
//
// agentctl is pure Go (no cgo), so every target cross-compiles from any OS.
import { execFileSync } from 'node:child_process';
import { mkdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { join } from 'node:path';

const TRIPLES = {
  'x86_64-pc-windows-msvc': ['windows', 'amd64'],
  'aarch64-pc-windows-msvc': ['windows', 'arm64'],
  'aarch64-apple-darwin': ['darwin', 'arm64'],
  'x86_64-apple-darwin': ['darwin', 'amd64'],
  'x86_64-unknown-linux-gnu': ['linux', 'amd64'],
  'aarch64-unknown-linux-gnu': ['linux', 'arm64'],
};

const root = fileURLToPath(new URL('..', import.meta.url));
const backend = join(root, '..', 'backend');
const source = './cmd/nido/agentctl';
const out = join(root, 'src-tauri', 'binaries');

function hostTriple() {
  const v = execFileSync('rustc', ['-vV'], { encoding: 'utf8' });
  const m = v.match(/^host: (\S+)$/m);
  if (!m) throw new Error('rustc -vV: no host triple');
  return m[1];
}

const args = process.argv.slice(2);
let targets;
if (args.includes('--all')) targets = Object.keys(TRIPLES);
else if (args.includes('--target')) targets = [args[args.indexOf('--target') + 1]];
else targets = [process.env.TAURI_ENV_TARGET_TRIPLE || hostTriple()];

mkdirSync(out, { recursive: true });
for (const triple of targets) {
  const goos = TRIPLES[triple];
  if (!goos) {
    console.error(`unknown target ${triple}; known: ${Object.keys(TRIPLES).join(', ')}`);
    process.exit(2);
  }
  const [GOOS, GOARCH] = goos;
  const file = join(out, `agentctl-${triple}${GOOS === 'windows' ? '.exe' : ''}`);
  console.log(`agentctl (${source}) → ${file}`);
  execFileSync('go', ['build', '-trimpath', '-ldflags', '-s -w', '-o', file, source], {
    cwd: backend,
    stdio: 'inherit',
    env: { ...process.env, GOOS, GOARCH, CGO_ENABLED: '0' },
  });
}
