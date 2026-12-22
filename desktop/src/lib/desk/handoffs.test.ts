import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { JournalEvent, SessionTree } from '$contract/desk-api';
import { FakeVoice } from '$lib/voice/fake-voice';
import { answer, at, node, session, tree } from './fixtures';
import { armBlock, byteLength, keepTargets, MAX_TEXT_BYTES, targetsFor } from './handoff';
import { DeskStore } from './store.svelte';
import { DeskError, type DeskTransport, type Handlers } from './transport';

const caps = { status: true, answer: true, focus: true, copy: true, send: true, choose: false };
const back = (over: Partial<SessionTree> = {}) => session('c:back', [node('c:back', { state: 'completed' }), node('c:back/1', { state: 'completed' })], { folder: 'backend', capabilities: caps, ...over });
const front = (over: Partial<SessionTree> = {}) => session('c:front', [node('c:front', { state: 'idle' })], { folder: 'frontend', capabilities: caps, ...over });
const docs = () => session('c:docs', [node('c:docs', { state: 'idle' })], { folder: 'docs', capabilities: caps });

let h: Handlers;
let store: DeskStore;
let transport: DeskTransport;
let voice: FakeVoice;
beforeEach(async () => {
  transport = {
    kind: 'browser', nativeFocus: false, start: async (x: Handlers) => { h = x; },
    sendText: vi.fn(async () => ({ status: 'sent' })), copy: vi.fn(async () => {}),
    answer: vi.fn(async (id: string) => answer(id, { text: `risposta di ${id}` })),
    setView: vi.fn(async () => {}), getSettings: async () => null,
  } as unknown as DeskTransport;
  voice = new FakeVoice({ sendText: (id, req) => transport.sendText(id, req) });
  store = new DeskStore(transport, voice);
  await store.start();
  h.tree(tree([back(), front(), docs()]));
});
afterEach(() => store.stop());

describe('a handoff by hand', () => {
  it('opens the draft for the recipient and sends nothing until asked, then once', async () => {
    await store.handoffs.pass('c:back', 'c:front');
    expect(store.draft).toMatchObject({ nodeId: 'c:front', handoffs: [{ sessionKey: 'c:back', preview: false, cut: false }] });
    expect(store.draft!.text).toContain('risposta di c:back');
    expect(store.selected).toBe('c:front');
    expect(store.handoffs.count).toBe(0);
    expect(transport.sendText).not.toHaveBeenCalled();
    store.setDraft('c:front', 'frontend', `${store.draft!.text}Adegua il client.`);
    expect(store.draft!.handoffs).toHaveLength(1);
    expect(await store.sendDraft()).toMatchObject({ kind: 'sent' });
    expect(transport.sendText).toHaveBeenCalledTimes(1);
    expect(vi.mocked(transport.sendText).mock.calls[0]).toMatchObject(['c:front', { text: expect.stringContaining('Adegua il client.') }]);
    expect(store.draft).toBeNull();
  });

  it('never replaces a draft: it waits in sight, and is added only if asked', async () => {
    store.setDraft('c:front', 'frontend', 'le mie parole');
    await store.handoffs.pass('c:back', 'c:front');
    expect(store.draft!.text).toBe('le mie parole');
    const [ready] = store.handoffs.ready;
    expect(store.handoffs.blockOf(ready)).toBe('draftHere');
    expect(store.handoffs.open(ready.id)).toBe(false);
    expect(store.handoffs.open(ready.id, true)).toBe(true);
    expect(store.draft!.text).toMatch(/^le mie parole\n\nLa sessione «backend/);
    expect(store.handoffs.ready).toEqual([]);
  });

  it('a draft for someone else blocks it too, and is not appended to', async () => {
    store.setDraft('c:docs', 'docs', 'altro');
    await store.handoffs.pass('c:back', 'c:front');
    const [ready] = store.handoffs.ready;
    expect(store.handoffs.blockOf(ready)).toBe('draftElsewhere');
    expect(store.handoffs.open(ready.id, true)).toBe(false);
    expect(store.draft).toMatchObject({ nodeId: 'c:docs', text: 'altro' });
    store.clearDraft();
    expect(store.handoffs.open(ready.id)).toBe(true);
    expect(store.draft!.nodeId).toBe('c:front');
  });

  it('a draft written while the answer is loading is safe', async () => {
    let give!: (a: ReturnType<typeof answer>) => void;
    transport.answer = () => new Promise((r) => (give = r));
    const passing = store.handoffs.pass('c:back', 'c:front');
    store.setDraft('c:front', 'frontend', 'scritto intanto');
    give(answer('c:back'));
    await passing;
    expect(store.draft!.text).toBe('scritto intanto');
    expect(store.handoffs.ready).toHaveLength(1);
  });

  it('stays within the byte limit when added to a draft, and says when there is no room', async () => {
    transport.answer = async (id) => answer(id, { text: 'è lunga '.repeat(2000) });
    store.setDraft('c:front', 'frontend', 'x'.repeat(1500));
    await store.handoffs.pass('c:back', 'c:front');
    expect(store.handoffs.open(store.handoffs.ready[0].id, true)).toBe(true);
    expect(byteLength(store.draft!.text)).toBeLessThanOrEqual(MAX_TEXT_BYTES);
    expect(store.draft!.handoffs![0].cut).toBe(true);
    await store.handoffs.pass('c:docs', 'c:front');
    expect(store.handoffs.open(store.handoffs.ready[0].id, true)).toBe(false);
    expect(store.handoffs.ready).toHaveLength(1);
    expect(store.handoffs.notes[0].text).toContain('non c\'è abbastanza posto');
  });

  it('falls back to a labelled preview when the answer cannot be read', async () => {
    transport.answer = async () => { throw new DeskError(404, 'no'); };
    h.tree(tree([back({ nodes: [node('c:back', { state: 'completed', lastMessage: 'inizio della rispo' })] }), front()]));
    await store.handoffs.pass('c:back', 'c:front');
    expect(store.draft!.handoffs![0].preview).toBe(true);
    expect(store.draft!.text).toContain('INIZIO ANTEPRIMA RIPORTATA');
  });

  it('says it when there is nothing to hand over, and makes no draft', async () => {
    transport.answer = async (id) => answer(id, { text: '', source: 'none', complete: false });
    await store.handoffs.pass('c:back', 'c:front');
    expect(store.draft).toBeNull();
    expect(store.handoffs.ready).toEqual([]);
    expect(store.handoffs.notes[0].text).toContain('non ha ancora una risposta');
  });

  it('refuses the same session, also through a subagent', async () => {
    await store.handoffs.pass('c:back/1', 'c:back');
    expect(store.draft).toBeNull();
    expect(transport.answer).not.toHaveBeenCalled();
  });

  it('keeps a handoff whose recipient left, until another is picked', async () => {
    store.setDraft('c:docs', 'docs', 'altro');
    await store.handoffs.pass('c:back', 'c:front');
    store.clearDraft();
    h.tree(tree([back(), docs()]));
    const { id } = store.handoffs.ready[0];
    expect(store.handoffs.blockOf(store.handoffs.ready[0])).toBe('gone');
    expect(store.handoffs.open(id)).toBe(false);
    store.handoffs.redirect(id, 'c:back'); // its own source: refused
    expect(store.handoffs.ready[0].to).toBe('c:front');
    store.handoffs.redirect(id, 'c:docs');
    expect(store.handoffs.open(id)).toBe(true);
    expect(store.draft!.nodeId).toBe('c:docs');
  });

  it('a draft whose recipient left stays, and never goes back to its source', async () => {
    await store.handoffs.pass('c:back', 'c:front');
    const { text } = store.draft!;
    h.tree(tree([back(), docs()]));
    expect(store.orphanDraft?.text).toBe(text);
    store.retarget('c:back', 'backend');
    expect(store.draft!.nodeId).toBe('c:front');
    store.retarget('c:docs', 'docs');
    expect(store.draft).toMatchObject({ nodeId: 'c:docs', text });
  });

  it('is not called dictated when the core hands the draft back after a 404', async () => {
    await store.handoffs.pass('c:back', 'c:front');
    transport.sendText = async () => { throw new DeskError(404, 'gone'); };
    expect(await store.sendDraft()).toEqual({ kind: 'needsTarget' });
    expect(store.draft).toMatchObject({ needsTarget: true, dictated: false, handoffs: [{ sessionKey: 'c:back' }] });
  });
});

describe('what the round of answers makes room for', () => {
  it('a handoff asked for that could not open, not one that opened as a draft', async () => {
    await store.handoffs.pass('c:back', 'c:front');
    expect(store.draft).not.toBeNull();
    expect(store.handoffs.revealed).toBe(0);
    await store.handoffs.pass('c:docs', 'c:front');
    expect(store.handoffs.revealed).toBe(1);
  });
});

describe('dragging', () => {
  it('drops on the recipient that was highlighted, or does nothing', async () => {
    const pass = vi.spyOn(store.handoffs, 'pass').mockResolvedValue();
    store.handoffs.startDrag('c:back');
    expect(store.holdOrder).toBe(true);
    store.handoffs.dragOver('c:back/1');
    expect(store.handoffs.drag!.target).toBeNull();
    store.handoffs.dragOver('c:front');
    store.handoffs.drop('c:docs'); // the birds moved under the pointer
    expect(pass).not.toHaveBeenCalled();
    expect(store.holdOrder).toBe(false);
    store.handoffs.startDrag('c:back');
    store.handoffs.dragOver('c:front');
    store.handoffs.drop('c:front');
    expect(pass).toHaveBeenCalledExactlyOnceWith('c:back', 'c:front');
    expect(store.handoffs.drag).toBeNull();
  });
});

describe('when it finishes', () => {
  const working = () => back({ nodes: [node('c:back', { state: 'working' })] });
  const event = (seq: number, s: number, over: Partial<JournalEvent> = {}): JournalEvent => ({
    seq, at: at(s), kind: 'task_done', nodeId: 'c:back', sessionKey: 'c:back', harness: 'claude', folder: 'backend',
    agentType: 'main', role: 'main', title: '', ...over,
  });
  const settle = () => vi.waitFor(() => expect(store.handoffs.count).toBeGreaterThan(0));
  const quiet = () => new Promise((r) => setTimeout(r, 20));
  beforeEach(() => h.tree(tree([working(), front(), docs()], { journalSeq: 5 })));

  it('prepares one handoff, opens and sends nothing, even if the event comes again', async () => {
    expect(store.handoffs.arm('c:back', 'c:front')).toBe(true);
    expect(store.handoffs.arm('c:back', 'c:front')).toBe(true);
    expect(store.handoffs.armed).toHaveLength(1);
    h.journal(event(6, 30));
    h.journal(event(6, 30));
    expect(transport.answer).not.toHaveBeenCalled(); // the tree does not show it yet
    h.tree(tree([back(), front(), docs()], { journalSeq: 6 }));
    await settle();
    h.journal(event(6, 30)); // a reconnect repeats it
    h.tree(tree([back(), front(), docs()], { journalSeq: 6 }));
    await quiet();
    expect(store.handoffs.ready).toHaveLength(1);
    expect(store.handoffs.armed).toEqual([]);
    expect(store.draft).toBeNull();
    expect(store.selected).toBeNull();
    expect(store.handoffs.revealed).toBe(0); // it does not interrupt a round of answers either
    expect(store.pillNoticeUntil).toBe(0);
    expect(transport.sendText).not.toHaveBeenCalled();
    expect(store.handoffs.open(store.handoffs.ready[0].id)).toBe(true);
    expect(store.draft!.text).toContain('ha finito');
  });

  it('an old event repeated after the arming does not count, seen before or not', async () => {
    h.journal(event(4, 1));
    store.handoffs.arm('c:back', 'c:front');
    h.journal(event(4, 1));
    h.journal(event(5, 2));
    await quiet();
    expect(store.handoffs.armed).toHaveLength(1);
    expect(store.handoffs.ready).toEqual([]);
  });

  it('counts an event of a restarted daemon, whose numbers start again', async () => {
    store.handoffs.arm('c:back', 'c:front');
    h.journal(event(1, 500));
    h.tree(tree([back(), front()], { journalSeq: 1 }));
    await settle();
    expect(store.handoffs.ready).toHaveLength(1);
  });

  it('ignores another session, a subagent and a cancelled one', async () => {
    store.handoffs.arm('c:back', 'c:front');
    h.journal(event(6, 30, { sessionKey: 'c:docs', nodeId: 'c:docs' }));
    h.journal(event(7, 31, { kind: 'subagent_done', nodeId: 'c:back/1' }));
    expect(store.handoffs.armed).toHaveLength(1);
    store.handoffs.disarm(store.handoffs.armed[0].id);
    h.journal(event(8, 32));
    h.tree(tree([back(), front()], { journalSeq: 8 }));
    await quiet();
    expect(store.handoffs.count).toBe(0);
  });

  it('says it when the session closes before finishing', () => {
    store.handoffs.arm('c:back', 'c:front');
    h.journal(event(6, 30, { kind: 'session_ended' }));
    expect(store.handoffs.armed).toEqual([]);
    expect(store.handoffs.notes[0].text).toContain('si è chiusa prima di finire');
  });

  it('leaves a draft alone and keeps the handoff if the recipient left meanwhile', async () => {
    store.handoffs.arm('c:back', 'c:front');
    store.setDraft('c:front', 'frontend', 'le mie parole');
    h.journal(event(6, 30));
    h.tree(tree([back(), docs()], { journalSeq: 6 }));
    await settle();
    expect(store.draft!.text).toBe('le mie parole');
    expect(store.handoffs.blockOf(store.handoffs.ready[0])).toBe('gone');
  });

  it('marks an answer older than the arming', async () => {
    transport.answer = async (id) => answer(id, { at: at(-60) });
    store.handoffs.arm('c:back', 'c:front');
    h.journal(event(6, 30));
    h.tree(tree([back(), front()], { journalSeq: 6 }));
    await settle();
    expect(store.handoffs.ready[0].older).toBe(true);
  });

  it('is offered only where the end of the turn arrives', () => {
    expect(armBlock(working())).toBeNull();
    expect(armBlock(back())).toBe('idle');
    expect(armBlock({ ...working(), surface: 'cloud' })).toBe('noEnd');
    expect(armBlock({ ...working(), tracking: 'seen' })).toBe('noEnd');
    h.tree(tree([back(), front()]));
    expect(store.handoffs.arm('c:back', 'c:front')).toBe(false);
  });
});

describe('choosing a recipient while the sessions work', () => {
  it('the list keeps its order: the daemon puts first who worked last', () => {
    const ids = (sessions: SessionTree[], shown: string[]) => keepTargets(shown, targetsFor(tree(sessions), 'c:back')).map((h) => h.nodeId);
    const shown = ids([back(), front(), docs()], []);
    expect(shown).toEqual(['c:front', 'c:docs']);
    expect(ids([docs(), back(), front()], shown)).toEqual(['c:front', 'c:docs']);
    const fresh = session('c:new', [node('c:new')]);
    expect(ids([fresh, docs(), front()], shown)).toEqual(['c:front', 'c:docs', 'c:new']);
  });
});

describe('a dictation while a draft is there', () => {
  const dictate = (text: string, nodeId = 'c:docs') => voice.dictate({ text, nodeId, target: null, needsTarget: false });

  it('a handoff comes back with its origin, for its own recipient', async () => {
    await store.handoffs.pass('c:back', 'c:front');
    const text = store.draft!.text;
    dictate('dettata');
    expect(store.draft).toMatchObject({ nodeId: 'c:docs', text: 'dettata', dictated: true });
    expect(store.returnedQueued).toMatchObject([{ nodeId: 'c:front', text, reason: 'replaced', handoffs: [{ sessionKey: 'c:back' }] }]);
    await store.sendDraft();
    expect(store.editQueued(store.returnedQueued[0].id)).toBe(true);
    expect(store.draft).toMatchObject({ nodeId: 'c:front', text, needsTarget: false, handoffs: [{ sessionKey: 'c:back' }] });
    await store.sendDraft();
    expect(vi.mocked(transport.sendText).mock.calls.map((c) => [c[0], c[1].text])).toEqual([['c:docs', 'dettata'], ['c:front', text]]);
  });

  it('written words and a corrected dictation come back; one just heard is replaced', () => {
    store.setDraft('c:front', 'frontend', 'scritta a mano');
    dictate('prima');
    dictate('seconda');
    expect(store.returnedQueued.map((m) => m.text)).toEqual(['scritta a mano']);
    store.setDraft('c:docs', 'docs', 'seconda, corretta');
    dictate('terza');
    expect(store.returnedQueued.map((m) => m.text)).toEqual(['scritta a mano', 'seconda, corretta']);
    expect(store.draft!.text).toBe('terza');
  });

  it('during a send: kept only if it did not go, and marked when it may have', async () => {
    let answerSend!: (r: object) => void;
    vi.mocked(transport.sendText).mockImplementation(() => new Promise((r) => (answerSend = r as never)));
    for (const [result, left] of [[{ status: 'sent' }, []], [{ status: 'fallback', fallback: 'check' }, ['check']]] as const) {
      store.clearDraft();
      store.setDraft('c:front', 'frontend', 'in viaggio');
      const sending = store.sendDraft();
      await vi.waitFor(() => expect(transport.sendText).toHaveBeenCalled());
      dictate('nuova');
      answerSend(result);
      await sending;
      expect(store.draft!.text).toBe('nuova');
      expect(store.returnedQueued.map((m) => m.reason)).toEqual(left);
      vi.mocked(transport.sendText).mockClear();
    }
  });

  it('shows over the «+» panel', () => {
    store.newSessionOpen = true;
    dictate('dettata');
    expect(store.newSessionOpen).toBe(false);
  });
});

it('a bird in the strip opens its panel, over «Oggi» and «+» too', () => {
  store.todayOpen = store.newSessionOpen = true;
  store.show('c:front');
  expect([store.selected, store.todayOpen, store.newSessionOpen, store.settingsOpen]).toEqual(['c:front', false, false, false]);
});
