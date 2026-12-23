import { describe, expect, it } from 'vitest';
import type { Node, SessionTree } from '$contract/desk-api';
import { finishChanges } from './finish';
import { at, node, session, tree } from './fixtures';
import { DeskStore } from './store.svelte';
import type { DeskTransport, Handlers, Settings } from './transport';

const one = (state: Node['state'], over: Partial<SessionTree> = {}, stateSince = at(0)) =>
  [session('c:1', [node('c:1', { state, stateSince })], over)];
/** What finishes when the session goes through these trees. */
const last = (...trees: SessionTree[][]) => {
  let r = finishChanges(new Map(), [], []);
  for (const t of trees) r = finishChanges(r.next, r.lit, t);
  return r;
};

describe('finishChanges', () => {
  it('says nothing of a session seen for the first time', () => {
    expect(last(one('completed'))).toMatchObject({ finished: [], lit: [] });
  });
  it('lights a session that gives its final answer, once', () => {
    expect(last(one('working'), one('completed'))).toMatchObject({ finished: ['c:1'], lit: ['c:1'] });
    expect(last(one('working'), one('completed'), one('completed'))).toMatchObject({ finished: [], lit: ['c:1'] });
  });
  it('stays lit when the daemon puts it to rest, until it works or asks again, or closes', () => {
    const done = [one('working'), one('completed'), one('idle')];
    expect(last(...done).lit).toEqual(['c:1']);
    expect(last(...done, one('working')).lit).toEqual([]);
    expect(last(...done, one('needs_attention')).lit).toEqual([]);
    expect(last(...done, one('idle', { ended: true })).lit).toEqual([]);
    expect(last(...done, []).lit).toEqual([]);
  });
  it('sees a turn that began and ended between two trees', () => {
    expect(last(one('completed'), one('completed', {}, at(9))).finished).toEqual(['c:1']);
  });
  it('says nothing for a step: a subagent that finishes, a question', () => {
    const sub = (state: Node['state']) => [session('c:1', [node('c:1'), node('c:1/a', { state })])];
    expect(last(sub('working'), sub('completed'))).toMatchObject({ finished: [], lit: [] });
    expect(last(one('working'), one('needs_attention')).finished).toEqual([]);
  });
  it('takes rest for an answer only without hooks, never in the cloud', () => {
    expect(last(one('working', { tracking: 'seen' }), one('idle', { tracking: 'seen' })).finished).toEqual(['c:1']);
    expect(last(one('working'), one('idle')).finished).toEqual([]);
    expect(last(one('working', { surface: 'cloud' }), one('idle', { surface: 'cloud' })).finished).toEqual([]);
  });
});

describe('the store', () => {
  it('counts the finishes and puts out the mark of a session the person opens', async () => {
    let h!: Handlers;
    const store = new DeskStore({
      kind: 'browser', nativeFocus: false, start: async (x: Handlers) => { h = x; },
      getSettings: async () => ({ view: 'pill' }) as Settings,
    } as unknown as DeskTransport);
    await store.start();
    const two = (state: Node['state']) => tree([session('c:1', [node('c:1', { state }), node('c:1/a')]), session('c:2', [node('c:2', { state })])]);
    h.tree(two('working'));
    expect(store.finishes).toBe(0);
    h.tree(two('completed'));
    expect(store.finishes).toBe(1);
    expect(store.unopened).toEqual(['c:1', 'c:2']);
    store.opened('c:1/a');
    expect(store.unopened).toEqual(['c:2']);
    h.tree(two('completed'));
    expect([store.finishes, store.unopened]).toEqual([1, ['c:2']]);
  });
});
