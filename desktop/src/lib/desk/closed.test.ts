import { describe, expect, it, vi } from 'vitest';
import { render } from 'svelte/server';
import type { Attention, SessionTree } from '$contract/desk-api';
import SessionCard from '../../components/SessionCard.svelte';
import Inspector from '../../components/Inspector.svelte';
import PillStrip from '../../components/PillStrip.svelte';
import { keepRead } from './closed';
import { pendingQuestion, summarize } from './derive';
import { at, node, session, tree } from './fixtures';
import { roundItems } from './round';
import { DeskStore } from './store.svelte';
import { DeskError, type DeskTransport, type Handlers } from './transport';

const why: Attention = { kind: 'error', title: 'the turn failed', detail: 'no such model', context: 'claude · ~/dev/example' };
const failed = (id = 'c:1', attention: Attention | null = why, endedAt = at(0)): SessionTree =>
  session(id, [node(id, { state: 'completed', attention, endedAt })], {
    ended: true, capabilities: { status: false, answer: false, focus: false, copy: true, send: false, choose: false, sendBlock: 'ended' } });
const open = (attention: Attention | null) =>
  session('c:1', [node('c:1', attention ? { state: 'needs_attention', attention } : {})]);

async function started(seen: () => Promise<void> = async () => {}) {
  let h!: Handlers;
  const t = { kind: 'tauri', nativeFocus: false, start: async (x: Handlers) => { h = x; }, getSettings: async () => null, seen: vi.fn(seen) };
  const store = new DeskStore(t as unknown as DeskTransport);
  await store.start();
  store.stop();
  return { store, seen: t.seen, show: (...s: SessionTree[]) => h.tree(tree(s)) };
}
const html = (store: DeskStore, c: typeof SessionCard) => render(c, { props: { store, session: store.tree!.sessions[0] } }).body;
const settle = () => new Promise((r) => setTimeout(r));

describe('a session closed on an error', () => {
  it('stays in the list, closed, with its reason, and nothing to answer', async () => {
    const { store, show } = await started();
    show(failed());
    const row = html(store, SessionCard);
    for (const s of ['example', 'chiusa dopo un errore', 'Il turno non è riuscito', 'no such model', 'Segna come letto']) expect(row).toContain(s);
    for (const s of ['needs_attention', 'Approva', 'Nega', 'ti aspetta']) expect(row).not.toContain(s);
    expect(store.waiting).toEqual([]);
    expect(pendingQuestion(store.tree)).toBeNull();
    expect(roundItems(store.tree, {})).toEqual([]);
    expect(summarize([], store.tree).lines).toEqual([]);
    expect(store.finishes).toBe(0);
  });

  it('has a mark of its own in the pill, said in words', async () => {
    const { store, show } = await started();
    const strip = () => render(PillStrip, { props: { store, open() {}, close() {}, expanded: false } }).body;
    show(failed(), failed('c:2'));
    expect(strip()).toContain('Chiuse dopo un errore, da leggere: 2');
    expect(strip()).not.toContain('class="critter');
    show(failed('c:1', null));
    expect(strip()).not.toContain('Chiuse dopo un errore');
  });

  it('is read by opening it: the details keep the reason, the list and the pill drop it', async () => {
    const { store, seen, show } = await started();
    show(failed());
    store.select('c:1');
    expect(seen).toHaveBeenCalledExactlyOnceWith('c:1');
    expect(store.closedErrors).toEqual([]);
    show(failed('c:1', null)); // the daemon let it go
    const panel = render(Inspector, { props: { store, node: store.tree!.sessions[0].nodes[0], session: store.tree!.sessions[0] } }).body;
    expect(panel).toContain('no such model');
    expect(panel).toContain('chiusa dopo un errore');
    expect(panel).not.toContain('<textarea');
    expect(html(store, SessionCard)).not.toContain('no such model');
  });

  it('is not read by details that were already open', async () => {
    const { store, seen, show } = await started();
    show(open(null));
    store.select('c:1');
    show(open(why));
    show(failed());
    expect(seen).not.toHaveBeenCalled();
    expect(store.closedErrors).toHaveLength(1);
  });

  it('read while open, it leaves nothing when it closes', async () => {
    const { store, seen, show } = await started();
    show(open(why));
    store.select('c:1');
    expect(seen).toHaveBeenCalledOnce();
    show(open(why));
    show(failed()); // another computer's daemon doesn't know it was read
    expect(store.closedErrors).toEqual([]);
  });

  it('comes back when the daemon could not be told, not when it is an older or a paired one', async () => {
    for (const [status, left] of [[404, 0], [0, 1], [502, 1]]) {
      const { store, show } = await started(async () => { throw new DeskError(status, 'x'); });
      show(failed());
      store.readError(store.tree!.sessions[0].nodes[0]);
      expect(store.closedErrors).toEqual([]);
      await settle();
      expect(store.closedErrors, `status ${status}`).toHaveLength(left);
    }
  });
});

describe('what was read', () => {
  const read = { 'c:1': { attention: why, endedAt: at(0) } };
  it('lasts as long as its session', () => {
    expect(keepRead(read, [failed()])).toEqual(read);
    expect(keepRead(read, [failed('c:1', null)])).toEqual(read);
    expect(keepRead(read, [])).toEqual({});
  });
  it('says nothing of a session that went on, or failed again', () => {
    expect(keepRead(read, [open(null)])).toEqual({});
    expect(keepRead(read, [open(why)])).toEqual({});
    expect(keepRead(read, [failed('c:1', why, at(60))])).toEqual({});
    expect(keepRead(read, [failed('c:1', { ...why, detail: 'another' })])).toEqual({});
  });
});
