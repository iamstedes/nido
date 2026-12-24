// Which bird a project has. A project gets one the first time it is seen and keeps it; the person can
// change it in the session's panel, or go back to one bird per tool in the settings.
// Kept in localStorage, with a fingerprint in place of the folder's path: no list of projects on disk.
import type { Harness, Role, SessionTree } from '$contract/desk-api';
import { chick, parent, SPECIES, TONES, type Bird, type Chick, type Look, type Species, type Tone } from './species';

const LOOKS_KEY = 'nido.birds';
const PER_PROJECT_KEY = 'nido.birds.perProject';
/** Projects remembered. Past this the oldest goes, but never one the person dressed. */
export const KEEP = 200;

/** `own`: chosen by the person. */
export type Kept = Look & { own?: boolean };
type Project = Pick<SessionTree, 'cwd' | 'folder' | 'harness'>;

const USUAL: Record<Harness, Species> = { claude: 'owl', codex: 'bluebird' };
const CHICKS: readonly Role[] = ['explore', 'coder', 'reviewer', 'planner'] satisfies Chick[];

function stored(key: string): string | null {
  try {
    return globalThis.localStorage?.getItem(key) ?? null;
  } catch {
    return null;
  }
}
function store(key: string, value: string): void {
  try {
    globalThis.localStorage?.setItem(key, value);
  } catch {
    /* no storage: the choice lasts until the next start */
  }
}

/** What was saved, without what this version does not know. */
export function parseLooks(text: string | null): Record<string, Kept> {
  const looks: Record<string, Kept> = {};
  try {
    const saved: unknown = JSON.parse(text ?? '');
    if (!Array.isArray(saved)) return {};
    for (const row of saved) {
      if (!Array.isArray(row)) continue;
      const [id, kind, tone, own] = row;
      if (typeof id === 'string' && /^p[0-9a-z]+$/.test(id) && SPECIES.includes(kind) && TONES.includes(tone))
        looks[id] = { kind, tone, ...(own ? { own: true } : {}) };
    }
  } catch {
    return {};
  }
  return looks;
}

export const flock = $state({
  perProject: stored(PER_PROJECT_KEY) !== 'false',
  looks: parseLooks(stored(LOOKS_KEY)),
  /** The demo's projects are invented: theirs are forgotten with it. */
  demo: false,
});

function save(): void {
  if (!flock.demo) store(LOOKS_KEY, JSON.stringify(Object.entries(flock.looks).map(([id, l]) => [id, l.kind, l.tone, l.own ? 1 : 0])));
}

/** The project of a session: its folder, or its folder's name for a paired computer, which sends no path. */
export function projectId(s: Pick<SessionTree, 'cwd' | 'folder'>): string {
  let path = (s.cwd || s.folder).trim();
  if (/^([a-z]:|\\\\)/i.test(path)) path = path.replaceAll('\\', '/').toLowerCase(); // Windows: one folder, many spellings
  path = path.replace(/(.)\/+$/, '$1');
  if (!path) return '';
  // cyrb53 (public domain): two 32-bit halves, enough to tell a few hundred folders apart.
  let a = 0xdeadbeef, b = 0x41c6ce57;
  for (let i = 0; i < path.length; i++) {
    const c = path.charCodeAt(i);
    a = Math.imul(a ^ c, 2654435761);
    b = Math.imul(b ^ c, 1597334677);
  }
  a = Math.imul(a ^ (a >>> 16), 2246822507) ^ Math.imul(b ^ (b >>> 13), 3266489909);
  b = Math.imul(b ^ (b >>> 16), 2246822507) ^ Math.imul(a ^ (a >>> 13), 3266489909);
  return 'p' + (4294967296 * (2097151 & b) + (a >>> 0)).toString(36);
}

/** A bird unlike those on screen first, then unlike the others: the tool's usual one if it is free. */
export function pickLook(harness: Harness, near: Look[], all: Look[]): Look {
  const usual = USUAL[harness], other = USUAL[harness === 'claude' ? 'codex' : 'claude'];
  const order = [usual, ...SPECIES.filter((k) => k !== usual && k !== other), other];
  const count = (list: Look[], kind: Species) => list.filter((l) => l.kind === kind).length;
  const kind = order.reduce((best, k) => {
    const d = count(near, k) - count(near, best) || count(all, k) - count(all, best);
    return d < 0 ? k : best;
  });
  const free = (list: Look[]) => TONES.find((tone) => !list.some((l) => l.kind === kind && l.tone === tone));
  return { kind, tone: free(all) ?? free(near) ?? 'natural' };
}

/** Gives a bird to the projects seen for the first time. Call it with every new tree. */
export function meet(sessions: Project[], demo = false): void {
  if (demo !== flock.demo) {
    flock.demo = demo;
    flock.looks = demo ? {} : parseLooks(stored(LOOKS_KEY));
  }
  const ids = new Set(sessions.map(projectId));
  let added = false;
  for (const s of sessions) {
    const id = projectId(s);
    if (!id || flock.looks[id]) continue;
    const near = [...ids].flatMap((x) => flock.looks[x] ?? []);
    flock.looks[id] = pickLook(s.harness, near, Object.values(flock.looks));
    added = true;
  }
  if (!added) return;
  const spare = Object.keys(flock.looks).filter((id) => !flock.looks[id].own && !ids.has(id));
  for (const id of spare.slice(0, Math.max(0, Object.keys(flock.looks).length - KEEP))) delete flock.looks[id];
  save();
}

/** The project's bird; undefined while each tool has its own. */
export function lookOf(s: Project): Look | undefined {
  return flock.perProject ? flock.looks[projectId(s)] : undefined;
}

/** The person dresses a project. */
export function dress(s: Project, look: { kind: Species; tone: Tone }): void {
  const id = projectId(s);
  if (!id) return;
  flock.looks[id] = { ...look, own: true };
  save();
}

export function setPerProject(on: boolean): void {
  flock.perProject = on;
  store(PER_PROJECT_KEY, String(on));
}

export function birdFor(role: Role, s: Project): Bird {
  const look = lookOf(s);
  if (role === 'main') return parent(look ?? { kind: USUAL[s.harness], tone: 'natural' });
  return chick(CHICKS.includes(role) ? (role as Chick) : 'generic', look);
}
