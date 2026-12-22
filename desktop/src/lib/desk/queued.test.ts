import { describe, expect, it, vi } from 'vitest';
import type { JournalEvent, JournalKind, SessionTree, TextRequest, TextResult, Tree } from '$contract/desk-api';
import { answer, at, node, session, tree } from './fixtures';
import { canQueue, QueuedMessages, STOPPED_GRACE_MS, type QueuedMessage } from './queued';
import { DeskStore } from './store.svelte';
import { DeskError, type DeskTransport, type Handlers } from './transport';
import { FakeVoice } from '$lib/voice/fake-voice';

const caps = (over = {}) => ({ status: true, answer: true, focus: true, copy: true, send: true, choose: false, ...over });
const sess = (key: string, state: 'working' | 'completed' | 'idle' = 'working', over: Partial<SessionTree> = {}, n = {}) =>
  session(key, [node(key, { state, ...n })], { capabilities: caps(), ...over });
const ev = (seq: number, key = 'c:1', kind: JournalKind = 'task_done') =>
  ({ seq, at: at(seq), kind, nodeId: key, sessionKey: key, harness: 'claude', folder: 'example', agentType: 'main', role: 'main', title: '' }) as JournalEvent;
const flush = async () => { for (let i = 0; i < 12; i++) await Promise.resolve(); };
const asking = { state: 'needs_attention' as const, attention: { kind: 'question' as const, title: 'quale?', detail: '', context: '' } };
const failed = { state: 'needs_attention' as const, attention: { kind: 'error' as const, title: 'x', detail: '', context: '' } };

function setup(sessions: SessionTree[] = [sess('c:1'), sess('c:2')], seq = 10) {
  const w = {
    /** What the daemon answers to a read. */
    now: tree(sessions, { journalSeq: seq }) as Tree,
    list: [] as QueuedMessage[],
    set(s: SessionTree[], journalSeq: number, over: Partial<Tree> = {}) { w.now = tree(s, { journalSeq, ...over }); return w.now; },
  };
  const readTree = vi.fn(async () => w.now);
  const sendText = vi.fn(async (_id: string, _r: TextRequest): Promise<TextResult> => ({ status: 'sent' }));
  const sent = vi.fn();
  const returned = vi.fn();
  const q = new QueuedMessages({ readTree, sendText, sent, returned, changed: (l) => (w.list = l) });
  const add = (key = 'c:1', text = 'poi lancia i test') => q.add({ sessionKey: key, nodeId: key, target: `example · ${key}`, text });
  q.onTree(w.now, 0);
  return { w, q, add, readTree, sendText, sent, returned };
}

describe('a message that waits for the end of the turn', () => {
  it('goes once, to its own session, when that session finishes', async () => {
    const { w, q, add, sendText, sent } = setup();
    expect(await add()).toBe('queued');
    expect(w.list).toMatchObject([{ status: 'waiting', nodeId: 'c:1' }]);
    // The other candidate finishes first: nothing moves.
    q.onTree(w.set([sess('c:1'), sess('c:2', 'completed')], 11), 0);
    q.onJournal(ev(11, 'c:2'));
    await flush();
    expect(sendText).not.toHaveBeenCalled();
    w.set([sess('c:1', 'completed'), sess('c:2', 'completed')], 12);
    q.onJournal(ev(12));
    await flush();
    expect(sendText.mock.calls).toEqual([['c:1', { text: 'poi lancia i test', submit: true }]]);
    expect(sent).toHaveBeenCalledTimes(1);
    expect(w.list).toEqual([]);
  });

  it('two sessions hold one each, and each gets its own', async () => {
    const { w, q, add, sendText } = setup();
    await add('c:1', 'uno');
    await add('c:2', 'due');
    w.set([sess('c:1', 'completed'), sess('c:2', 'completed')], 12);
    q.onJournal(ev(11, 'c:2'));
    q.onJournal(ev(12, 'c:1'));
    await flush();
    expect(sendText.mock.calls.map(([id, r]) => [id, r.text])).toEqual([['c:2', 'due'], ['c:1', 'uno']]);
  });

  it('one per session: a second one is refused, also with two quick clicks', async () => {
    const { w, add } = setup();
    expect((await Promise.all([add(), add('c:1', 'altro')])).sort()).toEqual(['full', 'queued']);
    expect(await add('c:1', 'altro')).toBe('full');
    expect(w.list).toHaveLength(1);
  });

  it('a duplicated or replayed task_done sends nothing more', async () => {
    const { w, q, add, sendText } = setup();
    await add();
    w.set([sess('c:1', 'completed')], 11);
    q.onJournal(ev(11));
    q.onJournal(ev(11));
    await flush();
    q.onTree(w.now, 0);
    q.onJournal(ev(11));
    await flush();
    expect(sendText).toHaveBeenCalledTimes(1);
    // A new message, written in the next turn: the old end replayed again is not its end.
    w.set([sess('c:1')], 11);
    await add('c:1', 'secondo');
    q.onJournal(ev(11));
    await flush();
    expect(sendText).toHaveBeenCalledTimes(1);
    expect(w.list).toMatchObject([{ status: 'waiting', text: 'secondo' }]);
  });

  it('a task_done that came before the confirmation, but arrives after it, does not count', async () => {
    const { q, add, readTree } = setup([sess('c:1')], 20);
    await add();
    q.onJournal(ev(20));
    q.onJournal(ev(19));
    await flush();
    expect(readTree).toHaveBeenCalledTimes(1); // only the read at the confirmation
  });

  it('a task_done that arrives while the confirmation reads the tree is not lost', async () => {
    const { w, q, add, readTree, sendText } = setup();
    let give!: (t: Tree) => void;
    readTree.mockImplementationOnce(() => new Promise<Tree>((r) => (give = r)));
    const p = add();
    q.onJournal(ev(11));
    const before = w.now;
    w.set([sess('c:1', 'completed')], 11);
    give(before);
    expect(await p).toBe('queued');
    await flush();
    expect(sendText).toHaveBeenCalledTimes(1);
  });

  it('after a reconnection the replayed end that was missed delivers it, once', async () => {
    const { w, q, add, sendText } = setup();
    await add();
    // The tree comes first, then the journal is replayed.
    q.onTree(w.set([sess('c:1', 'completed')], 14), 1000);
    q.tick(1000 + STOPPED_GRACE_MS - 1);
    q.onJournal(ev(9));
    q.onJournal(ev(12));
    q.onJournal(ev(12));
    q.tick(1000 + STOPPED_GRACE_MS * 2);
    await flush();
    expect(sendText).toHaveBeenCalledTimes(1);
    expect(w.list).toEqual([]);
  });

  it('subagents still at work: not the end, it waits for the next task_done', async () => {
    const { w, q, add, sendText } = setup();
    await add();
    const busy = session('c:1', [node('c:1', { state: 'completed' }), node('c:1/a')], { capabilities: caps() });
    w.set([busy], 11);
    q.onJournal(ev(11));
    await flush();
    expect(sendText).not.toHaveBeenCalled();
    expect(w.list[0].status).toBe('waiting');
    w.set([sess('c:1', 'completed')], 12);
    q.onJournal(ev(12));
    await flush();
    expect(sendText).toHaveBeenCalledTimes(1);
  });

  it('a second end that arrives during the check is not lost', async () => {
    const { w, q, add, readTree, sendText } = setup();
    await add();
    let give!: (t: Tree) => void;
    readTree.mockImplementationOnce(() => new Promise<Tree>((r) => (give = r)));
    q.onJournal(ev(11));
    const again = w.set([sess('c:1')], 11); // the person typed in the terminal meanwhile
    q.onJournal(ev(12));
    w.set([sess('c:1', 'completed')], 12);
    give(again);
    await flush();
    expect(sendText).toHaveBeenCalledTimes(1);
  });
});

describe('what the stream shows while a tree is being read', () => {
  // The daemon sends a tree only when something changes: one that is ignored may never come again.
  const deferred = (readTree: ReturnType<typeof setup>['readTree']) => {
    let give!: (t: Tree) => void;
    readTree.mockImplementationOnce(() => new Promise<Tree>((r) => (give = r)));
    return (t: Tree) => give(t);
  };

  it('interrupted during the check: given back after the grace, not left for a later turn', async () => {
    const { w, q, add, readTree, sendText } = setup();
    await add();
    const give = deferred(readTree);
    q.onJournal(ev(11));
    const busy = w.set([sess('c:1')], 11);
    q.onTree(w.set([sess('c:1', 'idle')], 11), 1000);
    give(busy);
    await flush();
    expect(w.list[0].status).toBe('waiting');
    q.tick(1000 + STOPPED_GRACE_MS);
    expect(w.list).toMatchObject([{ status: 'returned', reason: 'stopped' }]);
    expect(sendText).not.toHaveBeenCalled();
  });

  it('interrupted while the confirmation reads the tree', async () => {
    const { w, q, add, readTree } = setup();
    const give = deferred(readTree);
    const p = add();
    const busy = w.now;
    q.onTree(w.set([sess('c:1', 'idle')], 10), 1000);
    give(busy);
    expect(await p).toBe('queued');
    q.tick(1000 + STOPPED_GRACE_MS);
    expect(w.list).toMatchObject([{ status: 'returned', reason: 'stopped' }]);
  });

  it('closed during the check', async () => {
    const { w, q, add, readTree } = setup();
    await add();
    const give = deferred(readTree);
    q.onJournal(ev(11));
    const busy = w.set([sess('c:1')], 11);
    q.onTree(w.set([sess('c:1', 'completed', { ended: true })], 12), 0);
    give(busy);
    await flush();
    expect(w.list).toMatchObject([{ status: 'returned', reason: 'ended' }]);
  });

  it('a daemon that restarts during the check or the confirmation', async () => {
    const { w, q, add, readTree } = setup();
    await add();
    let give = deferred(readTree);
    q.onJournal(ev(11));
    const busy = w.set([sess('c:1'), sess('c:2')], 11);
    q.onTree(w.set([sess('c:1'), sess('c:2')], 2), 0);
    give(busy);
    await flush();
    expect(w.list).toMatchObject([{ status: 'returned', reason: 'restarted' }]);
    give = deferred(readTree);
    const p = add('c:2');
    q.onTree(tree([sess('c:2')], { journalSeq: 1 }), 0);
    give(busy);
    expect(await p).toBe('unreachable');
  });
});

describe('a session that asks something', () => {
  it('keeps waiting while a question or an approval is open, though send is false meanwhile', async () => {
    const { w, q, add, sendText, returned } = setup();
    await add();
    const ask = sess('c:1', 'working', { capabilities: caps({ send: false, sendBlock: 'waiting' }) }, asking);
    q.onTree(w.set([ask], 11), 0);
    q.tick(60_000);
    expect(w.list[0].status).toBe('waiting');
    // Even with a task_done: an open request is not the end of the turn.
    q.onJournal(ev(12));
    await flush();
    const p = { id: 'pr_1', nodeId: 'c:1', sessionKey: 'c:1', state: 'open' } as Tree['permissions'][number];
    q.onTree(w.set([sess('c:1', 'completed')], 13, { permissions: [p] }), 0);
    q.onJournal(ev(13));
    await flush();
    expect(sendText).not.toHaveBeenCalled();
    expect(returned).not.toHaveBeenCalled();
    w.set([sess('c:1', 'completed')], 14);
    q.onJournal(ev(14));
    await flush();
    expect(sendText).toHaveBeenCalledTimes(1);
  });
});

describe('what makes it a draft again, unsent', () => {
  const cases: [string, SessionTree[], string][] = [
    ['an error', [sess('c:1', 'working', {}, failed)], 'error'],
    ['a closed session', [sess('c:1', 'completed', { ended: true })], 'ended'],
    ['a session gone', [sess('c:2')], 'gone'],
    ['a lost send', [sess('c:1', 'working', { capabilities: caps({ send: false, sendBlock: 'two_runs' }) })], 'noSend'],
  ];
  for (const [name, after, reason] of cases) {
    it(`${name}, seen in a tree`, async () => {
      const { w, q, add, sendText, returned } = setup();
      await add();
      q.onTree(w.set(after, 11), 0);
      expect(w.list).toMatchObject([{ status: 'returned', reason, text: 'poi lancia i test' }]);
      expect(returned).toHaveBeenCalledTimes(1);
      q.onJournal(ev(12));
      await flush();
      expect(sendText).not.toHaveBeenCalled();
    });
    it(`${name}, seen only in the tree read right before sending`, async () => {
      const { w, q, add, sendText } = setup();
      await add();
      w.set(after, 11);
      q.onJournal(ev(11));
      await flush();
      expect(sendText).not.toHaveBeenCalled();
      expect(w.list).toMatchObject([{ status: 'returned', reason }]);
    });
  }

  it('a turn that stops without a task_done (interrupted)', async () => {
    const { w, q, add, sendText } = setup();
    await add();
    q.onTree(w.set([sess('c:1', 'idle')], 10), 1000);
    q.tick(1000 + STOPPED_GRACE_MS - 1);
    expect(w.list[0].status).toBe('waiting');
    q.tick(1000 + STOPPED_GRACE_MS);
    expect(w.list).toMatchObject([{ status: 'returned', reason: 'stopped' }]);
    expect(sendText).not.toHaveBeenCalled();
  });

  it('a daemon that restarted: its journal starts over', async () => {
    const { w, q, add } = setup();
    await add();
    q.onTree(w.set([sess('c:1')], 2), 0);
    expect(w.list).toMatchObject([{ status: 'returned', reason: 'restarted' }]);
  });

  it('a tree older than the confirmation says nothing', async () => {
    const { w, q, add } = setup([sess('c:1')], 10);
    w.set([sess('c:1')], 12); // the read is ahead of the stream
    await add();
    q.onTree(tree([sess('c:2')], { journalSeq: 11 }), 0);
    expect(w.list[0].status).toBe('waiting');
  });

  it('a check that could not read the daemon', async () => {
    const { w, q, add, readTree, sendText } = setup();
    await add();
    readTree.mockRejectedValueOnce(new DeskError(0, 'down'));
    q.onJournal(ev(11));
    await flush();
    expect(w.list).toMatchObject([{ status: 'returned', reason: 'unreachable' }]);
    expect(sendText).not.toHaveBeenCalled();
  });
});

describe('the outcome of the one send', () => {
  const run = async (answer: () => Promise<TextResult>) => {
    const s = setup();
    s.sendText.mockImplementation(answer);
    await s.add();
    s.w.set([sess('c:1', 'completed')], 11);
    s.q.onJournal(ev(11));
    await flush();
    // Whatever comes later, there is no second try.
    s.w.set([sess('c:1', 'completed')], 13);
    s.q.onJournal(ev(12));
    s.q.onJournal(ev(13));
    s.q.tick(1e9);
    await flush();
    expect(s.sendText).toHaveBeenCalledTimes(1);
    expect(s.sent).not.toHaveBeenCalled();
    return s;
  };
  it('clipboard: not sent, a draft again', async () => {
    const { w } = await run(async () => ({ status: 'fallback', fallback: 'clipboard' }));
    expect(w.list).toMatchObject([{ status: 'returned', reason: 'notSent' }]);
  });
  it('check: it may have arrived', async () => {
    const { w } = await run(async () => ({ status: 'fallback', fallback: 'check' }));
    expect(w.list).toMatchObject([{ status: 'returned', reason: 'check' }]);
  });
  it('a fallback this app does not know, or none: treated like check', async () => {
    const { w } = await run(async () => ({ status: 'fallback' }));
    expect(w.list).toMatchObject([{ reason: 'check' }]);
  });
  it('a timeout or a server error: it may have arrived', async () => {
    expect((await run(async () => { throw new DeskError(0, 'timeout'); })).w.list).toMatchObject([{ reason: 'check' }]);
    expect((await run(async () => { throw new DeskError(502, 'x'); })).w.list).toMatchObject([{ reason: 'check' }]);
  });
  it('404: the recipient is gone; 400: refused, with why', async () => {
    expect((await run(async () => { throw new DeskError(404, 'x'); })).w.list).toMatchObject([{ reason: 'gone' }]);
    expect((await run(async () => { throw new DeskError(400, 'perché') })).w.list).toMatchObject([{ reason: 'failed', error: 'perché' }]);
  });
});

describe('taking it back', () => {
  it('while it waits', async () => {
    const { w, q, add, sendText } = setup();
    await add();
    expect(q.take(w.list[0].id)?.text).toBe('poi lancia i test');
    w.set([sess('c:1', 'completed')], 11);
    q.onJournal(ev(11));
    await flush();
    expect(sendText).not.toHaveBeenCalled();
  });

  it('at the last moment, while the tree is being read again', async () => {
    const { w, q, add, readTree, sendText, returned } = setup();
    await add();
    let give!: (t: Tree) => void;
    readTree.mockImplementationOnce(() => new Promise<Tree>((r) => (give = r)));
    q.onJournal(ev(11));
    expect(w.list[0].status).toBe('checking');
    expect(q.take(w.list[0].id)).not.toBeNull();
    give(w.set([sess('c:1', 'completed')], 11));
    await flush();
    expect(sendText).not.toHaveBeenCalled();
    expect(returned).not.toHaveBeenCalled();
    expect(w.list).toEqual([]);
  });

  it('not once it is on its way', async () => {
    const { w, q, add, sendText } = setup();
    let done!: (r: TextResult) => void;
    sendText.mockImplementationOnce(() => new Promise<TextResult>((r) => (done = r)));
    await add();
    w.set([sess('c:1', 'completed')], 11);
    q.onJournal(ev(11));
    await flush();
    expect(w.list[0].status).toBe('sending');
    expect(q.take(w.list[0].id)).toBeNull();
    done({ status: 'sent' });
    await flush();
    expect(w.list).toEqual([]);
  });
});

describe('who can hold a message', () => {
  it('a session at work that takes text and has hooks', () => {
    expect(canQueue(sess('c:1'))).toBe(true);
    expect(canQueue(sess('c:1', 'idle'))).toBe(false);
    expect(canQueue(sess('c:1', 'working', { capabilities: caps({ send: false }) }))).toBe(false);
    expect(canQueue(sess('c:1', 'working', { tracking: 'seen' }))).toBe(false);
    expect(canQueue(sess('c:1', 'working', { ended: true }))).toBe(false);
  });
  it('the daemon has the last word at the confirmation', async () => {
    const { w, add, readTree } = setup();
    w.set([sess('c:1', 'completed')], 11);
    expect(await add()).toBe('notWorking');
    readTree.mockRejectedValueOnce(new Error('down'));
    expect(await add()).toBe('unreachable');
    expect(await add('c:1', 'è'.repeat(2001))).toBe('tooLong');
    expect(w.list).toEqual([]);
  });
});

describe('in the store', () => {
  function app() {
    let h!: Handlers;
    let now = tree([sess('c:1'), sess('c:2')], { journalSeq: 1 });
    const sendText = vi.fn(async (_id: string, _r: TextRequest): Promise<TextResult> => ({ status: 'sent' }));
    const copy = vi.fn(async (_t: string) => {});
    const t = {
      kind: 'tauri', nativeFocus: false, start: async (x: Handlers) => { h = x; }, tree: async () => now, sendText,
      answer: async (id: string) => answer(id, { text: `risposta di ${id}` }),
      setView: vi.fn(async () => {}), getSettings: async () => null, copy, notify: vi.fn(async () => false),
    } as unknown as DeskTransport;
    const voice = new FakeVoice({ sendText });
    const store = new DeskStore(t, voice);
    const show = (s: SessionTree[], seq: number) => { now = tree(s, { journalSeq: seq }); h.tree(now); };
    return { store, voice, sendText, copy, show, journal: (e: JournalEvent) => h.journal(e), init: async () => { await store.start(); h.tree(now); } };
  }

  it('a dictated draft waits only after the confirmation, and leaves the draft box free', async () => {
    const { store, voice, sendText, show, journal, init } = app();
    await init();
    voice.dictate({ text: 'poi lancia i test', nodeId: 'c:1', target: null, needsTarget: false });
    show([sess('c:1', 'completed'), sess('c:2')], 2);
    journal(ev(2));
    await flush();
    expect(sendText).not.toHaveBeenCalled(); // dictated, never confirmed
    show([sess('c:1'), sess('c:2')], 3);
    expect(await store.queueDraft()).toBe('queued');
    expect(store.draft).toBeNull();
    await vi.waitFor(() => expect(voice.draft).toBeNull());
    // Writing to, or selecting, another session does not move it.
    store.select('c:2');
    store.setDraft('c:2', 'example · c:2', 'altro');
    show([sess('c:1', 'completed'), sess('c:2')], 4);
    journal(ev(4));
    await vi.waitFor(() => expect(sendText).toHaveBeenCalledTimes(1));
    expect(sendText.mock.calls[0]).toEqual(['c:1', { text: 'poi lancia i test', submit: true }]);
    expect(store.draft?.text).toBe('altro');
    store.stop();
  });

  it('«Modifica» gives the draft back and stops the wait; never over another draft', async () => {
    const { store, voice, sendText, show, journal, init } = app();
    await init();
    store.setDraft('c:1', 'example · c:1', 'primo');
    await store.queueDraft();
    store.setDraft('c:2', 'example · c:2', 'altro');
    expect(store.editQueued(store.queued[0].id)).toBe(false);
    expect(store.queued).toHaveLength(1);
    store.clearDraft();
    expect(store.editQueued(store.queued[0].id)).toBe(true);
    expect(store.draft).toMatchObject({ nodeId: 'c:1', text: 'primo', needsTarget: false });
    await vi.waitFor(() => expect(voice.draft).toMatchObject({ nodeId: 'c:1', text: 'primo' }));
    show([sess('c:1', 'completed'), sess('c:2')], 2);
    journal(ev(2));
    await flush();
    expect(sendText).not.toHaveBeenCalled();
    store.stop();
  });

  it('the clipboard is never written at the end of a turn, whatever the answer', async () => {
    for (const [fallback, reason] of [['clipboard', 'notSent'], ['check', 'check']] as const) {
      const { store, sendText, copy, show, journal, init } = app();
      await init();
      sendText.mockResolvedValue({ status: 'fallback', fallback });
      store.setDraft('c:1', 'example · c:1', 'primo');
      await store.queueDraft();
      show([sess('c:1', 'completed'), sess('c:2')], 2);
      journal(ev(2));
      await vi.waitFor(() => expect(store.returnedQueued).toMatchObject([{ reason }]));
      expect(copy).not.toHaveBeenCalled();
      // «Modifica» gives the text back.
      expect(store.editQueued(store.returnedQueued[0].id)).toBe(true);
      expect(store.draft?.text).toBe('primo');
      expect(copy).not.toHaveBeenCalled();
      store.stop();
    }
  });

  it('back from a session that is gone: a draft that asks for a recipient', async () => {
    const { store, show, init } = app();
    await init();
    store.setDraft('c:1', 'example · c:1', 'primo');
    await store.queueDraft();
    show([sess('c:2')], 2);
    expect(store.returnedQueued).toMatchObject([{ reason: 'gone' }]);
    store.editQueued(store.returnedQueued[0].id);
    expect(store.orphanDraft).toMatchObject({ text: 'primo', needsTarget: true });
    expect((await store.sendDraft()).kind).toBe('needsTarget');
    store.stop();
  });

  it('one draft box: a handoff and «Modifica» never replace each other, and nothing is lost', async () => {
    const { store, sendText, show, journal, init } = app();
    await init();
    const three = (state: 'working' | 'completed') => [sess('c:1', state), sess('c:2'), sess('c:3')];
    show(three('working'), 2);
    store.setDraft('c:1', 'example · c:1', 'primo');
    await store.queueDraft();
    // The handoff has the box: «Modifica» waits.
    await store.handoffs.pass('c:2', 'c:3');
    const reported = store.draft!.text;
    expect(store.draft).toMatchObject({ nodeId: 'c:3', handoffs: [{ sessionKey: 'c:2' }] });
    expect(store.canEditQueued).toBe(false);
    expect(store.editQueued(store.queued[0].id)).toBe(false);
    expect(store.draft!.text).toBe(reported);
    expect(store.queuedFor('c:1')?.text).toBe('primo');
    // The other way round: the message is in the box, a new handoff waits in sight.
    store.clearDraft();
    expect(store.editQueued(store.queued[0].id)).toBe(true);
    await store.handoffs.pass('c:2', 'c:3');
    expect(store.draft).toMatchObject({ nodeId: 'c:1', text: 'primo' });
    expect(store.draft!.handoffs).toBeUndefined();
    expect(store.handoffs.ready).toHaveLength(1);
    // Put to wait again, the box is free and the handoff opens; the message still goes on its own.
    expect(await store.queueDraft()).toBe('queued');
    expect(store.handoffs.open(store.handoffs.ready[0].id)).toBe(true);
    show(three('completed'), 3);
    journal(ev(3));
    await vi.waitFor(() => expect(sendText).toHaveBeenCalledTimes(1));
    expect(sendText.mock.calls[0]).toEqual(['c:1', { text: 'primo', submit: true }]);
    expect(store.draft!.text).toBe(reported);
    store.stop();
  });

  it('a handoff put to wait comes back still knowing whose words it reports', async () => {
    const { store, show, init } = app();
    await init();
    await store.handoffs.pass('c:2', 'c:1');
    expect(await store.queueDraft()).toBe('queued');
    show([sess('c:2')], 2); // its recipient goes away
    expect(store.editQueued(store.returnedQueued[0].id)).toBe(true);
    expect(store.draft).toMatchObject({ needsTarget: true, handoffs: [{ sessionKey: 'c:2' }] });
    // It can't be turned back to the session it comes from.
    store.retarget('c:2', 'example · c:2');
    expect(store.draft).toMatchObject({ nodeId: 'c:1', needsTarget: true });
    store.stop();
  });
});
