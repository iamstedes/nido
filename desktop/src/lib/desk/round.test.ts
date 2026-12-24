import { describe, expect, it } from 'vitest';
import type { Attention, Node, PermissionRequest, Tree } from '$contract/desk-api';
import { at, node, session, tree } from './fixtures';
import { answered, blockedWhy, currentEntry, hasNext, hasPrev, next, openCount, overWhy, prev, resume, roundItems, startRound, syncRound, type Round } from './round';

const perm = (id: string, nodeId: string, from: number, to: number): PermissionRequest => ({
  id, nodeId, sessionKey: nodeId.split('/')[0], harness: 'claude', tool: 'Bash', title: 'run this command?', detail: `cmd ${id}`,
  context: '', createdAt: at(from), expiresAt: at(to), state: 'open',
});
const asks = (id: string, a: Partial<Attention>, since = 0): Node =>
  node(id, { state: 'needs_attention', stateSince: at(since), attention: { kind: 'permission', title: 'run this command?', detail: '', context: '', ...a } });
const permNode = (id: string, p: PermissionRequest) => asks(id, { requestId: p.id, detail: p.detail });
const question = (id: string, title: string, since: number) => asks(id, { kind: 'question', title, detail: 'A\nB' }, since);

/** Two permissions (p2 expires first) and two questions (q-old waits for longer). */
function four(): Tree {
  const p1 = perm('p1', 'c:1', 0, 45), p2 = perm('p2', 'c:2', 1, 30);
  return tree([
    session('c:1', [permNode('c:1', p1)]), session('c:q', [question('c:q', 'nuova?', 9)]),
    session('c:2', [permNode('c:2', p2)]), session('c:r', [question('c:r', 'vecchia?', 3)]),
  ], { permissions: [p1, p2] });
}
const ids = (r: Round) => r.entries.map((e) => e.item.nodeId);
const without = (t: Tree, key: string): Tree => ({ ...t, sessions: t.sessions.filter((s) => s.key !== key), permissions: t.permissions.filter((p) => p.sessionKey !== key) });
const plus = (t: Tree, n: Node, p?: PermissionRequest): Tree => ({ ...t, sessions: [session(n.id, [n]), ...t.sessions], permissions: p ? [...t.permissions, p] : t.permissions });

describe('order and start', () => {
  it('nearest deadline first, then the oldest', () => {
    expect(roundItems(four()).map((i) => i.nodeId)).toEqual(['c:2', 'c:1', 'c:r', 'c:q']);
  });
  it('needs two requests', () => {
    expect(startRound([])).toBeNull();
    expect(startRound(roundItems(four()).slice(0, 1))).toBeNull();
    expect(startRound(roundItems(four()))!.at).toBe(0);
  });
  it('leaves out a question already answered from here and closed sessions', () => {
    const t = four();
    t.sessions[0].ended = true;
    const out = roundItems(t, { 'c:q': { question: 'nuova?', detail: 'A\nB', status: 'sent' }, 'c:r': { question: 'altra', detail: '', status: 'sent' } });
    expect(out.map((i) => i.nodeId)).toEqual(['c:2', 'c:r']);
  });
  it('counts two open requests of one node, each on its own', () => {
    const a = perm('a', 'c:1', 0, 45), b = perm('b', 'c:1', 0, 40);
    const items = roundItems(tree([session('c:1', [permNode('c:1', b)])], { permissions: [a, b] }));
    expect(items.map((i) => i.requestId)).toEqual(['b', 'a']);
  });
});

describe('moving', () => {
  it('goes forward and back, and ends after the last one without answering anything', () => {
    let r = startRound(roundItems(four()))!;
    expect([hasPrev(r), hasNext(r)]).toEqual([false, true]);
    r = next(next(next(r)));
    expect([r.at, hasNext(r)]).toEqual([3, false]);
    expect(prev(r).at).toBe(2);
    r = next(r);
    expect(currentEntry(r)).toBeNull();
    expect(openCount(r)).toBe(4);
    expect(resume(r)).toMatchObject({ at: 0, done: false });
  });
  it('after an answer it goes to the next one and never back onto an answered one', () => {
    let r = startRound(roundItems(four()))!;
    r = answered(r, currentEntry(r)!.id);
    expect(r.at).toBe(1);
    expect(r.entries).toHaveLength(4); // «2 di 4»
    expect(hasPrev(r)).toBe(false);
    expect(prev(r)).toBe(r);
  });
  it('an answer that lands after the person moved on does not move the round', () => {
    const r = startRound(roundItems(four()))!;
    const late = answered(next(r), r.entries[0].id);
    expect(late.at).toBe(1);
    expect(late.entries[0].status).toBe('answered');
  });
  it('skipped requests stay open at the end', () => {
    let r = next(startRound(roundItems(four()))!);
    for (let i = 0; i < 3; i++) r = answered(r, currentEntry(r)!.id);
    expect(r.done).toBe(true);
    expect(openCount(r)).toBe(1);
    expect(currentEntry(resume(r))!.item.nodeId).toBe('c:2');
  });
});

describe('a new tree never changes the request on screen', () => {
  it('a more urgent request joins after it', () => {
    const r = startRound(roundItems(four()))!;
    const p = perm('p0', 'c:0', 5, 12);
    const s = syncRound(r, roundItems(plus(four(), permNode('c:0', p), p)));
    expect(currentEntry(s)!.item.nodeId).toBe('c:2');
    expect(ids(s)).toEqual(['c:2', 'c:0', 'c:1', 'c:r', 'c:q']);
  });
  it('and after everything already seen, so seen positions hold', () => {
    const r = prev(next(next(startRound(roundItems(four()))!)));
    const p = perm('p0', 'c:0', 5, 12);
    const s = syncRound(r, roundItems(plus(four(), permNode('c:0', p), p)));
    expect(ids(s)).toEqual(['c:2', 'c:1', 'c:r', 'c:0', 'c:q']);
    expect(s.at).toBe(1);
  });
  it('one that closed elsewhere stays on screen and says so; the person moves on', () => {
    const r = startRound(roundItems(four()))!;
    const s = syncRound(r, roundItems(without(four(), 'c:2')), { p2: { state: 'answered_elsewhere' } });
    expect(s.at).toBe(0);
    expect(currentEntry(s)!.item.detail).toBe('cmd p2');
    expect(overWhy(currentEntry(s)!)).toBe('answered_elsewhere');
    expect(next(s).at).toBe(1);
    expect(hasPrev(next(s))).toBe(false);
  });
  it('one not on screen that closed is passed over', () => {
    const r = syncRound(startRound(roundItems(four()))!, roundItems(without(four(), 'c:1')));
    expect(next(r).at).toBe(2);
  });
  it('another question from the same agent is a new request, never the one on screen', () => {
    let r = startRound(roundItems(four()))!;
    r = next(next(r));
    const t = four();
    t.sessions[3] = session('c:r', [question('c:r', 'un\'altra?', 20)]);
    const s = syncRound(r, roundItems(t));
    expect(currentEntry(s)!.item.title).toBe('vecchia?');
    expect(overWhy(currentEntry(s)!)).toBe('gone');
    expect(s.entries).toHaveLength(5);
  });
  it('an expired permission stays the same entry: with its id in the tree (mock) and without (daemon)', () => {
    for (const requestId of ['p2', undefined]) {
      const t = four();
      t.permissions = t.permissions.filter((p) => p.id !== 'p2');
      t.sessions[2] = session('c:2', [asks('c:2', { requestId, detail: 'cmd p2' }, 1)]);
      const s = syncRound(startRound(roundItems(four()))!, roundItems(t), { p2: { state: 'expired' } });
      expect(s.entries).toHaveLength(4);
      expect(overWhy(currentEntry(s)!)).toBe('expired');
      expect(currentEntry(s)!.item.requestId).toBeUndefined();
    }
  });
  it('an expired permission keeps its title in every tree that follows', () => {
    for (const requestId of ['p2', undefined]) {
      const t = four();
      t.permissions = t.permissions.filter((p) => p.id !== 'p2');
      t.sessions[2] = session('c:2', [asks('c:2', { requestId, detail: 'cmd p2' }, 1)]);
      let r = startRound(roundItems(four()))!;
      const { title } = currentEntry(r)!.item;
      for (let i = 0; i < 2; i++) {
        r = syncRound(r, roundItems(t));
        expect(currentEntry(r)!.item.title).toBe(title);
      }
      r = syncRound(r, []);
      expect(overWhy(currentEntry(r)!)).toBe('gone');
      expect(currentEntry(r)!.item.title).toBe(title);
    }
  });
  it('an answered question that is still in the tree does not come back', () => {
    let r = startRound(roundItems(four()))!;
    r = answered(next(next(r)), r.entries[2].id);
    expect(syncRound(r, roundItems(four())).entries[2].status).toBe('answered');
  });
  it('a request that arrives on the closing line waits for the person', () => {
    let r = startRound(roundItems(four()))!;
    while (!r.done) r = answered(r, currentEntry(r)!.id);
    const s = syncRound(r, roundItems(plus(tree([]), question('c:9', 'ancora?', 30))));
    expect(s.done).toBe(true);
    expect(openCount(s)).toBe(1);
  });
});

describe('what Nidō cannot answer says why', () => {
  const caps = (over: object) => ({ capabilities: { status: true, answer: false, focus: true, copy: true, send: false, choose: false, ...over } });
  it('for each kind', () => {
    const q = question('c:q', 'quale?', 0);
    const s = session('c:q', [q], caps({}));
    const [item] = roundItems(tree([s]));
    expect(blockedWhy(item, s, false)).toBe('question');
    expect(blockedWhy(item, session('c:q', [q], caps({ sendBlock: 'waiting' })), true)).toBe('waiting');
    expect(blockedWhy(item, session('c:q', [q], caps({ choose: true })), false)).toBeNull();
    for (const kind of ['input', 'error', 'permission'] as const) {
      const n = session('c:x', [asks('c:x', { kind })], caps({ choose: true }));
      expect(blockedWhy(roundItems(tree([n]))[0], n, false)).toBe(kind);
    }
    const p = perm('p', 'c:p', 0, 9);
    const ps = session('c:p', [permNode('c:p', p)]);
    expect(blockedWhy(roundItems(tree([ps], { permissions: [p] }))[0], ps, true)).toBeNull();
  });
});
