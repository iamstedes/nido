import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { session } from '../desk/fixtures';
import { whereLabel } from '../desk/pill';
import { birdFor, dress, flock, KEEP, lookOf, meet, parseLooks, pickLook, projectId, setPerProject } from './flock.svelte';
import { SPECIES, TONES } from './species';

const at = (cwd: string, key = 'claude:1') => session(key, [], { cwd, folder: cwd.split(/[\\/]/).pop() });
let saved: Map<string, string>;

beforeEach(() => {
  saved = new Map();
  vi.stubGlobal('localStorage', { getItem: (k: string) => saved.get(k) ?? null, setItem: (k: string, v: string) => void saved.set(k, v) });
  flock.looks = {};
  flock.demo = false;
  flock.perProject = true;
});
afterEach(() => {
  vi.unstubAllGlobals();
  flock.looks = {};
  flock.demo = false;
  flock.perProject = true;
});

describe('a bird for each project', () => {
  it('starts from the usual ones, then gives each project a species of its own', () => {
    const projects = SPECIES.map((_, i) => at(`/dev/p${i}`));
    for (const p of projects) meet([p]);
    expect(lookOf(projects[0])).toEqual({ kind: 'owl', tone: 'natural' });
    expect(new Set(projects.map((p) => lookOf(p)!.kind)).size).toBe(SPECIES.length);
    expect(pickLook('codex', [], []).kind).toBe('bluebird');
  });

  it('keeps the bird: another session, another tool, a restart', () => {
    meet([at('/dev/a'), at('/dev/b')]);
    const before = { ...lookOf(at('/dev/b'))! };
    meet([at('/dev/b', 'codex:9')]);
    expect(lookOf(at('/dev/b', 'codex:9'))).toEqual(before);
    flock.looks = parseLooks(saved.get('nido.birds')!);
    expect(lookOf(at('/dev/b'))).toEqual(before);
  });

  it('gives a bird not on screen before one that is, and a free plumage when it comes round again', () => {
    const near = [{ kind: 'owl', tone: 'natural' }] as const;
    const all = [...near, ...SPECIES.filter((k) => k !== 'owl').flatMap((kind) => [{ kind, tone: 'natural' }, { kind, tone: 'forest' }] as const)];
    const look = pickLook('claude', [...near], all);
    expect(look.kind).not.toBe('owl');
    expect(look.tone).toBe('lagoon');
    const every = SPECIES.flatMap((kind) => TONES.map((tone) => ({ kind, tone })));
    expect(SPECIES).toContain(pickLook('claude', every, every).kind);
  });

  it('knows a folder however it is written, and tells two apart', () => {
    expect(projectId({ cwd: '/dev/a/', folder: 'a' })).toBe(projectId({ cwd: '/dev/a', folder: 'a' }));
    expect(projectId({ cwd: 'C:\\Dev\\Shop', folder: 'Shop' })).toBe(projectId({ cwd: 'c:/dev/shop/', folder: 'shop' }));
    expect(projectId({ cwd: '/dev/A', folder: 'A' })).not.toBe(projectId({ cwd: '/dev/a', folder: 'a' }));
    expect(projectId({ cwd: '/', folder: '/' })).not.toBe('');
    expect(new Set(Array.from({ length: 5000 }, (_, i) => projectId({ cwd: `/dev/project-${i}`, folder: '' }))).size).toBe(5000);
  });

  it('uses the folder name of a paired computer, and the usual bird with no folder at all', () => {
    const remote = session('claude:r', [], { cwd: '', folder: 'shop' }), none = session('codex:n', [], { cwd: '', folder: '' });
    meet([at('/dev/x'), remote, none]);
    expect(lookOf(remote)).toBeDefined();
    expect(lookOf(none)).toBeUndefined();
    expect(birdFor('main', none).kind).toBe('bluebird');
  });
});

describe('what is saved', () => {
  it('never a path', () => {
    meet([at('/home/user/dev/secret-client')]);
    expect(saved.get('nido.birds')).toMatch(/^\[\["p[0-9a-z]+","owl","natural",0\]\]$/);
  });

  it("nothing of the demo's projects, and the real ones come back after it", () => {
    meet([at('/dev/real')]);
    dress(at('/dev/real'), { kind: 'toucan', tone: 'frost' });
    const before = saved.get('nido.birds');
    meet([at('/dev/demo')], true);
    dress(at('/dev/demo'), { kind: 'robin', tone: 'natural' });
    expect(saved.get('nido.birds')).toBe(before);
    meet([at('/dev/real')], false);
    expect(lookOf(at('/dev/real'))).toMatchObject({ kind: 'toucan', tone: 'frost' });
    expect(lookOf(at('/dev/demo'))).toBeUndefined();
  });

  it('a value it cannot read costs nothing', () => {
    for (const bad of [null, '', '{', '{}', '[1,null,["x"]]', '[["p1","dodo","natural",1]]', '[["p1","owl","plaid",1]]', '[["__proto__","owl","natural",1]]'])
      expect(parseLooks(bad)).toEqual({});
    expect(parseLooks('[["p1","dodo","natural",0],["p2","owl","forest",1]]')).toEqual({ p2: { kind: 'owl', tone: 'forest', own: true } });
  });

  it('forgets the oldest projects, never one the person dressed or one on screen', () => {
    dress(at('/dev/mine'), { kind: 'robin', tone: 'cherry' });
    for (let i = 0; i < KEEP + 20; i++) meet([at('/dev/open'), at(`/dev/p${i}`)]);
    expect(Object.keys(flock.looks)).toHaveLength(KEEP);
    expect(lookOf(at('/dev/mine'))).toMatchObject({ kind: 'robin', tone: 'cherry' });
    expect(lookOf(at('/dev/open'))).toBeDefined();
    expect(lookOf(at('/dev/p0'))).toBeUndefined();
  });

  it('works with a storage that refuses', () => {
    vi.stubGlobal('localStorage', { getItem: () => null, setItem: () => { throw new Error('full'); } });
    meet([at('/dev/a')]);
    dress(at('/dev/a'), { kind: 'mallard', tone: 'lemon' });
    expect(lookOf(at('/dev/a'))).toMatchObject({ kind: 'mallard', tone: 'lemon' });
  });
});

describe('who is Claude and who is Codex', () => {
  const claude = at('/dev/a'), codex = at('/dev/a', 'codex:1');
  it('is written while the birds are of the projects', () => {
    meet([claude, codex]);
    expect(birdFor('main', claude)).toBe(birdFor('main', codex));
    expect([whereLabel(claude), whereLabel(codex)]).toEqual(['Claude · a', 'Codex · a']);
  });
  it('is the bird again when the person goes back, and the projects keep theirs for later', () => {
    meet([claude]);
    dress(claude, { kind: 'penguin', tone: 'natural' });
    setPerProject(false);
    expect([birdFor('main', claude).kind, birdFor('main', codex).kind]).toEqual(['owl', 'bluebird']);
    expect(birdFor('coder', claude).key).toBe('chick/coder/');
    expect(whereLabel(claude)).toBe('a');
    expect(saved.get('nido.birds.perProject')).toBe('false');
    setPerProject(true);
    expect(birdFor('main', claude).kind).toBe('penguin');
    expect(birdFor('coder', claude).key).toBe('chick/coder/penguin/natural');
  });
});
