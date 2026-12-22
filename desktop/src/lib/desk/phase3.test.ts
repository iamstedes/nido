import { describe, expect, it, vi } from 'vitest';
import type { JournalEvent } from '$contract/desk-api';
import { DeskStore, FOCUS_PRESS_MS } from './store.svelte';
import type { DeskTransport, Handlers, Settings } from './transport';
import { at, node, session, tree } from './fixtures';
import { noticeFor } from './notices';

const ev = (over: Partial<JournalEvent>): JournalEvent => ({
  seq: 1, at: at(10), kind: 'needs_you', nodeId: 'c:1', sessionKey: 'c:1', harness: 'claude', folder: 'checkout-api',
  agentType: 'general-purpose', role: 'coder', title: 'scrivi il test', ...over,
});

function setup(settings: Partial<Settings> | null = {}) {
  let h!: Handlers;
  const notify = vi.fn(async () => true);
  const t = {
    kind: 'tauri', nativeFocus: true,
    start: async (x: Handlers) => { h = x; },
    decide: vi.fn(), focus: vi.fn(), sendText: vi.fn(async () => ({ status: 'sent' })),
    setView: vi.fn(async () => {}), fit: vi.fn(async () => {}),
    getSettings: async () => (settings ? ({ view: 'expanded', announcements: false, ...settings } as Settings) : null),
    saveSettings: vi.fn(), hide: vi.fn(), copy: vi.fn(async () => {}), notify,
  } as unknown as DeskTransport;
  const store = new DeskStore(t);
  return { store, notify, handlers: () => h };
}

describe('system notifications', () => {
  it('says in Italian who waits and why, and who finished', () => {
    expect(noticeFor(ev({ reason: 'permission', tool: 'Bash', detail: 'npm test' }))).toEqual({
      title: 'checkout-api: ti aspetta', body: 'Vuole eseguire un comando · npm test · scrivi il test',
    });
    expect(noticeFor(ev({ reason: 'question' }))?.body).toBe('Domanda · scrivi il test');
    expect(noticeFor(ev({ kind: 'task_done', durationMs: 65_000 }))).toEqual({ title: 'checkout-api: finito', body: 'scrivi il test · 1 min 05 s' });
    expect(noticeFor(ev({ kind: 'subagent_started' }))).toBeNull();
  });

  it('stay off by default', async () => {
    const { store, notify, handlers } = setup({});
    await store.start();
    handlers().tree(tree([session('c:1', [node('c:1')])]));
    handlers().journal(ev({ reason: 'permission', tool: 'Bash' }));
    expect(notify).not.toHaveBeenCalled();
    store.stop();
  });

  it('when on, notify fresh events only, and the window focus opens the node', async () => {
    const { store, notify, handlers } = setup({ notifications: true });
    store.view = 'expanded';
    await store.start();
    handlers().tree(tree([session('c:1', [node('c:1', { state: 'needs_attention', attention: { kind: 'input', title: '', detail: '', context: '' } })])]));
    handlers().journal(ev({ at: at(-600), seq: 1, reason: 'input' })); // replayed backlog: too old
    expect(notify).not.toHaveBeenCalled();
    handlers().journal(ev({ seq: 2, reason: 'input' }));
    await vi.waitFor(() => expect(notify).toHaveBeenCalledTimes(1));
    handlers().windowFocused?.();
    await vi.waitFor(() => expect(store.selected).toBe('c:1'));
    expect(store.view).toBe('expanded');
    // Only once: a later focus does not reselect.
    store.select(null);
    handlers().windowFocused?.();
    await new Promise((r) => setTimeout(r, FOCUS_PRESS_MS + 50));
    expect(store.selected).toBeNull();
    store.stop();
  });
});

describe('replayed journal (reconnect with Last-Event-ID)', () => {
  const waiting = (requestId?: string) =>
    node('c:1', { state: 'needs_attention', attention: { kind: 'permission', title: 'run this command?', detail: 'npm test', context: '', requestId } });
  const perm = { id: 'pr_1', nodeId: 'c:1', sessionKey: 'c:1', harness: 'claude', tool: 'Bash', title: 't', detail: 'npm test',
    context: '', createdAt: at(0), expiresAt: at(45), state: 'open' } as const;

  it('a needs_you whose request is already closed does not notify', async () => {
    const { store, notify, handlers } = setup({ notifications: true });
    await store.start();
    // The tree comes first: the node no longer waits.
    handlers().tree(tree([session('c:1', [node('c:1')])]));
    handlers().journal(ev({ seq: 7, reason: 'permission', tool: 'Bash', requestId: 'pr_1' }));
    // Still waiting, but on a request that is no longer open.
    handlers().tree(tree([session('c:1', [waiting('pr_1')])]));
    handlers().journal(ev({ seq: 8, reason: 'permission', tool: 'Bash', requestId: 'pr_1' }));
    await new Promise((r) => setTimeout(r, 0));
    expect(notify).not.toHaveBeenCalled();
    store.stop();
  });

  it('a needs_you still open notifies, once even if replayed', async () => {
    const { store, notify, handlers } = setup({ notifications: true });
    await store.start();
    handlers().tree(tree([session('c:1', [waiting('pr_1')])], { permissions: [perm] }));
    handlers().journal(ev({ seq: 9, reason: 'permission', tool: 'Bash', requestId: 'pr_1' }));
    await vi.waitFor(() => expect(notify).toHaveBeenCalledTimes(1));
    handlers().journal(ev({ seq: 9, reason: 'permission', tool: 'Bash', requestId: 'pr_1' }));
    await new Promise((r) => setTimeout(r, 0));
    expect(notify).toHaveBeenCalledTimes(1);
    // A restarted daemon counts from the start again: same seq, a new event.
    handlers().journal(ev({ seq: 9, at: at(11), reason: 'permission', tool: 'Bash', requestId: 'pr_1' }));
    await vi.waitFor(() => expect(notify).toHaveBeenCalledTimes(2));
    store.stop();
  });
});

describe('needs_you before its tree (the daemon emits the journal at once, the tree on its next tick)', () => {
  const waiting = () =>
    node('c:1', { state: 'needs_attention', attention: { kind: 'permission', title: 'run this command?', detail: 'npm test', context: '', requestId: 'pr_2' } });
  const perm = { id: 'pr_2', nodeId: 'c:1', sessionKey: 'c:1', harness: 'claude', tool: 'Bash', title: 't', detail: 'npm test',
    context: '', createdAt: at(0), expiresAt: at(45), state: 'open' } as const;
  const flush = () => new Promise((r) => setTimeout(r, 0));

  it('notifies once the tree that holds it arrives', async () => {
    const { store, notify, handlers } = setup({ notifications: true });
    await store.start();
    handlers().tree(tree([session('c:1', [node('c:1')])]));
    handlers().journal(ev({ seq: 20, reason: 'permission', tool: 'Bash', requestId: 'pr_2' }));
    await flush();
    expect(notify).not.toHaveBeenCalled();
    handlers().tree(tree([session('c:1', [waiting()])], { permissions: [perm] }));
    await vi.waitFor(() => expect(notify).toHaveBeenCalledTimes(1));
    // The same event again (a replay) and more trees: still one.
    handlers().journal(ev({ seq: 20, reason: 'permission', tool: 'Bash', requestId: 'pr_2' }));
    handlers().tree(tree([session('c:1', [waiting()])], { permissions: [perm] }));
    await flush();
    expect(notify).toHaveBeenCalledTimes(1);
    store.stop();
  });

  it('a queued needs_you cleared by attention_cleared does not notify, the new one does', async () => {
    const { store, notify, handlers } = setup({ notifications: true });
    await store.start();
    handlers().tree(tree([session('c:1', [node('c:1')])]));
    handlers().journal(ev({ seq: 30, reason: 'question', title: 'vecchia domanda' }));
    handlers().journal(ev({ seq: 31, kind: 'attention_cleared', reason: 'question' }));
    handlers().journal(ev({ seq: 32, reason: 'question', title: 'nuova domanda' }));
    handlers().tree(tree([session('c:1', [node('c:1', { state: 'needs_attention', attention: { kind: 'question', title: 'nuova domanda', detail: '', context: '' } })])]));
    await vi.waitFor(() => expect(notify).toHaveBeenCalledTimes(1));
    await flush();
    expect(notify).toHaveBeenCalledTimes(1);
    expect((notify.mock.calls[0] as unknown[])[0]).toMatchObject({ body: expect.stringContaining('nuova domanda') });
    store.stop();
  });

  it('a queued needs_you whose request closed does not notify', async () => {
    const { store, notify, handlers } = setup({ notifications: true });
    await store.start();
    handlers().tree(tree([session('c:1', [node('c:1')])]));
    handlers().journal(ev({ seq: 40, reason: 'permission', tool: 'Bash', requestId: 'pr_2' }));
    handlers().journal(ev({ seq: 41, kind: 'permission_closed', reason: 'answered_elsewhere', requestId: 'pr_2' }));
    // Even a tree that (late) still shows it open does not bring it back.
    handlers().tree(tree([session('c:1', [waiting()])], { permissions: [perm] }));
    await flush();
    expect(notify).not.toHaveBeenCalled();
    store.stop();
  });

  it('drops it when no tree confirms it within about 2 s', async () => {
    vi.useFakeTimers({ now: Date.parse(at(10)) });
    try {
      const { store, notify, handlers } = setup({ notifications: true });
      await store.start();
      handlers().tree(tree([session('c:1', [node('c:1')])]));
      handlers().journal(ev({ seq: 21, reason: 'permission', tool: 'Bash', requestId: 'pr_2' }));
      handlers().tree(tree([session('c:1', [node('c:1')])])); // not (yet) waiting
      await vi.advanceTimersByTimeAsync(2500);
      // Too late: the request shows up after the window, nothing is notified.
      handlers().tree(tree([session('c:1', [waiting()])], { permissions: [perm] }));
      await vi.advanceTimersByTimeAsync(10);
      expect(notify).not.toHaveBeenCalled();
      // And the decision sticks: the same event replayed later is not reconsidered.
      handlers().journal(ev({ seq: 21, reason: 'permission', tool: 'Bash', requestId: 'pr_2' }));
      await vi.advanceTimersByTimeAsync(10);
      expect(notify).not.toHaveBeenCalled();
      store.stop();
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('closed sessions', () => {
  it('a draft for a closed session is kept and asks for another recipient', async () => {
    const { store, handlers } = setup();
    await store.start();
    handlers().tree(tree([session('c:1', [node('c:1')]), session('c:2', [node('c:2')])]));
    store.setDraft('c:1', 'example · c:1', 'aggiungi il test');
    expect(store.orphanDraft).toBeNull();
    handlers().tree(tree([session('c:1', [node('c:1')], { ended: true }), session('c:2', [node('c:2')])]));
    expect(store.isEnded('c:1')).toBe(true);
    expect(store.orphanDraft?.text).toBe('aggiungi il test');
    expect(await store.sendDraft()).toEqual({ kind: 'needsTarget' });
    // Not a recipient: neither typing for it nor moving the draft to it.
    store.clearDraft();
    store.setDraft('c:1', 'example · c:1', 'x');
    expect(store.draft).toBeNull();
    store.setDraft('c:2', 'example · c:2', 'y');
    store.retarget('c:1', 'example · c:1');
    expect(store.draft?.nodeId).toBe('c:2');
    store.stop();
  });

  it('takes nativeFocus from the transport after start', async () => {
    const { store } = setup();
    expect(store.nativeFocus).toBe(false);
    await store.start();
    expect(store.nativeFocus).toBe(true);
    store.stop();
  });
});
