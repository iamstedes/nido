import { describe, expect, it, vi } from 'vitest';
import { DeskStore, FOCUS_PRESS_MS } from './store.svelte';
import { DeskError } from './transport';
import type { DeskTransport, Handlers } from './transport';
import { at, node, session, tree, T0 } from './fixtures';
import type { PermissionRequest } from '$contract/desk-api';
import { capabilities, keepOrder } from './derive';

const perm = (id: string, nodeId: string): PermissionRequest => ({
  id, nodeId, sessionKey: nodeId.split('/')[0], harness: 'claude', tool: 'Bash', title: 'run this command?', detail: 'npm test',
  context: '', createdAt: '2026-12-10T14:34:24Z', expiresAt: '2026-12-10T14:35:09Z', state: 'open',
});

function fake() {
  let h!: Handlers;
  const t = {
    kind: 'tauri',
    nativeFocus: false,
    start: async (handlers: Handlers) => { h = handlers; },
    decide: vi.fn(), focus: vi.fn(), sendText: vi.fn(),
    setView: vi.fn(async () => {}), fit: vi.fn(async () => {}),
    getSettings: async () => null, saveSettings: vi.fn(), hide: vi.fn(),
  } as unknown as DeskTransport & { setView: ReturnType<typeof vi.fn> };
  return { t, handlers: () => h };
}

describe('DeskStore', () => {
  it('collapses from the tray without switching view or dropping the draft', async () => {
    const { t, handlers } = fake();
    const store = new DeskStore(t);
    await store.start();
    try {
      store.setView('pill', false);
      handlers().tree(tree([session('c:1', [node('c:1')])]));
      store.setDraft('c:1', 'session', 'draft');
      handlers().view('pill');
      handlers().view('pill');
      expect(store.collapsePill).toBe(2);
      expect(store.view).toBe('pill');
      expect(store.draft?.text).toBe('draft');
      expect(t.setView).not.toHaveBeenCalled();
    } finally {
      store.stop();
    }
  });

  it('hands every click on the tray icon to the pill, without touching the draft', async () => {
    const { t, handlers } = fake();
    const store = new DeskStore(t);
    await store.start();
    try {
      store.setView('pill', false);
      handlers().tree(tree([session('c:1', [node('c:1')])]));
      store.setDraft('c:1', 'session', 'draft');
      handlers().togglePanel(false);
      const first = store.panelClick;
      handlers().togglePanel(false);
      expect(store.panelClick).toEqual({ openOnly: false });
      expect(store.panelClick).not.toBe(first); // a second click is a new one
      handlers().togglePanel(true);
      expect(store.panelClick).toEqual({ openOnly: true });
      expect(store.draft?.text).toBe('draft');
    } finally {
      store.stop();
    }
  });

  it('reveals an already selected node only on notification navigation in pill mode', async () => {
    const { t, handlers } = fake();
    t.getSettings = async () => ({
      daemonMode: 'mock', transport: 'socket', socketPath: '', httpUrl: '', serveArgs: [],
      view: 'pill', announcements: false, notifications: true,
    });
    t.notify = async () => true;
    const store = new DeskStore(t);
    await store.start();
    try {
      const snapshot = tree([session('c:1', [node('c:1')])]);
      handlers().tree(snapshot);
      store.select('c:1');
      handlers().journal({
        seq: 1, at: snapshot.server.time, kind: 'task_done', nodeId: 'c:1', sessionKey: 'c:1',
        harness: 'claude', folder: 'example', agentType: 'main', role: 'main', title: 'task',
      });
      await Promise.resolve();
      expect(store.pillNoticeUntil).toBe(0);
      handlers().windowFocused?.();
      await vi.waitFor(() => expect(store.pillNoticeUntil).toBeGreaterThan(store.localNow));
      expect(store.view).toBe('pill');
      expect(store.selected).toBe('c:1');
      store.setView('expanded');
      expect(store.pillNoticeUntil).toBe(0);
    } finally {
      store.stop();
    }
  });

  describe('the focus after a notification, in pill mode', () => {
    async function notified(asking: boolean) {
      const { t, handlers } = fake();
      t.getSettings = async () => ({
        daemonMode: 'mock', transport: 'socket', socketPath: '', httpUrl: '', serveArgs: [],
        view: 'pill', announcements: false, notifications: true,
      });
      const notify = vi.fn(async () => true);
      t.notify = notify;
      const store = new DeskStore(t);
      await store.start();
      const n = asking
        ? node('c:1', { state: 'needs_attention', attention: { kind: 'permission', title: 'run?', detail: 'npm test', context: '', requestId: 'pr_1' } })
        : node('c:1');
      const snapshot = tree([session('c:1', [n])], { permissions: asking ? [perm('pr_1', 'c:1')] : [] });
      handlers().tree(snapshot);
      handlers().journal({
        seq: 1, at: snapshot.server.time, nodeId: 'c:1', sessionKey: 'c:1',
        harness: 'claude', folder: 'example', agentType: 'main', role: 'main', title: 'task',
        ...(asking ? { kind: 'needs_you', reason: 'permission', requestId: 'pr_1' } as const : { kind: 'task_done' } as const),
      });
      await vi.waitFor(() => expect(notify).toHaveBeenCalledTimes(1));
      await Promise.resolve();
      return { store, handlers };
    }
    const settle = () => new Promise((r) => setTimeout(r, FOCUS_PRESS_MS + 50));

    it('the focus coming back from the folder window is no click on a notification: the + panel stays', async () => {
      const { store, handlers } = await notified(false);
      try {
        store.newSessionOpen = true;
        let answer!: (path: string | null) => void;
        store.transport.chooseFolder = () => new Promise((res) => { answer = res; });
        const choosing = store.chooseFolder('');
        handlers().windowFocused?.();
        await settle();
        answer(null);
        await choosing;
        handlers().windowFocused?.();
        await settle();
        expect([store.newSessionOpen, store.selected]).toEqual([true, null]);
      } finally {
        store.stop();
      }
    });

    it.each(['before', 'after'])('a press inside Nidō just %s the focus opens nothing, then or later', async (order) => {
      const { store, handlers } = await notified(false);
      try {
        if (order === 'before') store.pressed();
        handlers().windowFocused?.();
        if (order === 'after') store.pressed();
        await settle();
        expect(store.pillNoticeUntil).toBe(0);
        expect(store.selected).toBeNull();
        store.pressed(0);
        handlers().windowFocused?.();
        await settle();
        expect(store.pillNoticeUntil).toBe(0);
      } finally {
        store.stop();
      }
    });

    it('a click on the notification of the request the pill shows leaves its buttons in place', async () => {
      const { store, handlers } = await notified(true);
      try {
        handlers().windowFocused?.();
        await settle();
        expect(store.pillNoticeUntil).toBe(0);
        expect(store.selected).toBeNull();
      } finally {
        store.stop();
      }
    });
  });

  it('keeps the draft and its recipient when the node disappears', async () => {
    const { t, handlers } = fake();
    const store = new DeskStore(t);
    await store.start();
    handlers().tree(tree([session('c:1', [node('c:1')]), session('c:2', [node('c:2')])]));
    store.select('c:2');
    store.setDraft('c:2', 'example · b', 'aggiungi il test del logout');
    handlers().tree(tree([session('c:1', [node('c:1')])]));
    expect(store.selected).toBeNull();
    expect(store.draft).toMatchObject({ nodeId: 'c:2', target: 'example · b', text: 'aggiungi il test del logout' });
    expect(store.orphanDraft?.target).toBe('example · b');
    // It does not move to another node by itself…
    expect(store.draftFor('c:1')).toBe('');
    store.setDraft('c:1', 'example · main', 'x');
    expect(store.draft?.text).toBe('aggiungi il test del logout');
    // …only when the user picks the new recipient.
    store.retarget('c:1', 'example · main');
    expect(store.draftFor('c:1')).toBe('aggiungi il test del logout');
    expect(store.orphanDraft).toBeNull();
    store.stop();
  });

  it('sends a view chosen from the tray to the core (resize and save)', async () => {
    const { t, handlers } = fake();
    const store = new DeskStore(t);
    await store.start();
    handlers().view('expanded');
    expect(store.view).toBe('expanded');
    expect(t.setView).toHaveBeenCalledWith('expanded');
    store.stop();
  });

  it('holds the order of the cards while the pointer is on the list (B8)', async () => {
    const { t, handlers } = fake();
    const store = new DeskStore(t);
    await store.start();
    const a = session('c:a', [node('c:a')]);
    const b = session('c:b', [node('c:b')]);
    handlers().tree(tree([a, b]));
    expect(store.sessions.map((s) => s.key)).toEqual(['c:a', 'c:b']);
    store.holdOrder = true;
    // The daemon now puts b first (more recent): the cards stay where they are.
    handlers().tree(tree([b, a, session('c:new', [node('c:new')])]));
    expect(store.sessions.map((s) => s.key)).toEqual(['c:a', 'c:b', 'c:new']);
    store.holdOrder = false;
    expect(store.sessions.map((s) => s.key)).toEqual(['c:b', 'c:a', 'c:new']);
    store.stop();
  });

  it('holds the order while a permission is open, even without the pointer (B8)', async () => {
    const { t, handlers } = fake();
    const store = new DeskStore(t);
    await store.start();
    const a = session('c:a', [node('c:a', { state: 'needs_attention' })]);
    const b = session('c:b', [node('c:b', { state: 'needs_attention' })]);
    handlers().tree(tree([a, b], { permissions: [perm('pr_a', 'c:a'), perm('pr_b', 'c:b')] }));
    expect(store.sessions.map((s) => s.key)).toEqual(['c:a', 'c:b']);
    // a was approved; the daemon reorders and b is still open: nothing moves.
    handlers().tree(tree([b, { ...a, nodes: [node('c:a')] }], { permissions: [perm('pr_b', 'c:b')] }));
    expect(store.sessions.map((s) => s.key)).toEqual(['c:a', 'c:b']);
    store.stop();
  });

  it('a decision goes to the request id it was given, whatever the tree shows now (B8)', async () => {
    const { t, handlers } = fake();
    const decide = vi.fn(async () => {});
    (t as unknown as { decide: typeof decide }).decide = decide;
    const store = new DeskStore(t);
    await store.start();
    const shown = perm('pr_shown', 'c:a');
    handlers().tree(tree([session('c:a', [node('c:a')])], { permissions: [perm('pr_other', 'c:a')] }));
    await store.decide(shown, 'deny');
    expect(decide).toHaveBeenCalledWith('pr_shown', { decision: 'deny', by: 'deck' });
    store.stop();
  });

  it('keepOrder keeps the shown order and adds new sessions after it', () => {
    const s = (k: string) => session(k, [node(k)]);
    expect(keepOrder(['c:b', 'c:a'], [s('c:a'), s('c:c'), s('c:b')]).map((x) => x.key)).toEqual(['c:b', 'c:a', 'c:c']);
    expect(keepOrder([], [s('c:a'), s('c:b')]).map((x) => x.key)).toEqual(['c:a', 'c:b']);
  });

  it('says the global hooks are missing as "to check", not "partial" (B6)', () => {
    const t = tree([], { server: { version: 't', apiVersion: '1.1', time: '2026-12-10T14:34:34Z', hooksClaude: 'missing', hooksCodex: 'missing', agents: [] } });
    const st = capabilities(t, session('c:1', [node('c:1')]), { nativeFocus: false }).find((c) => c.name === 'status')!;
    expect(st).toEqual({ name: 'status', level: 'unknown', note: 'hooks', params: { hooks: 'missing' } });
  });

  it('copies through the transport and says when it did not (B3)', async () => {
    const { t } = fake();
    const copy = vi.fn(async () => { throw new Error('NotAllowedError'); });
    (t as unknown as { copy: typeof copy }).copy = copy;
    (t as unknown as { sendText: unknown }).sendText = vi.fn(async () => ({ status: 'fallback', fallback: 'clipboard' }));
    const store = new DeskStore(t);
    await store.start();
    store.setDraft('c:1', 'example · c:1', 'ciao');
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
    expect(await store.sendDraft()).toMatchObject({ kind: 'copyFailed' });
    expect(copy).toHaveBeenCalledWith('ciao');
    expect(store.draft?.text).toBe('ciao');
    warn.mockRestore();
    store.stop();
  });

  it('opens the pill once when a run turns silent, and lists it', async () => {
    const { t, handlers } = fake();
    const store = new DeskStore(t);
    await store.start();
    try {
      store.setView('pill', false);
      const run = (id: string, since: string) => ({ id, program: 'claude', cwd: '/home/user/nuova', folder: 'nuova', since });
      // the server clock reads at(10): this run is 1 s old, that one 10 s
      handlers().tree(tree([], { pendingRuns: [run('young', at(9))] }));
      store.noticeSilentRuns();
      expect(store.silentRuns).toEqual([]);
      expect(store.pillNoticeUntil).toBe(0);

      handlers().tree(tree([], { pendingRuns: [run('quiet', T0)] }));
      expect(store.silentRuns.map((r) => r.id)).toEqual(['quiet']);
      store.noticeSilentRuns();
      expect(store.pillNoticeUntil).toBeGreaterThan(Date.now());

      // the same run does not open it again
      store.pillNoticeUntil = 0;
      store.noticeSilentRuns();
      expect(store.pillNoticeUntil).toBe(0);

      // the hook arrived: the run is gone, and nothing is listed
      handlers().tree(tree([session('claude:s1', [node('claude:s1')])]));
      store.noticeSilentRuns();
      expect(store.silentRuns).toEqual([]);
      expect(store.pillNoticeUntil).toBe(0);
    } finally {
      store.stop();
    }
  });

  it('saves only the given settings, and keeps the old ones when the app refuses', async () => {
    const { t } = fake();
    const settings = { daemonMode: 'serve', transport: 'socket', socketPath: '', httpUrl: '', serveArgs: ['serve'], view: 'expanded', announcements: false, notifications: false, whisperModel: 'a.bin' };
    (t as unknown as { getSettings: unknown }).getSettings = async () => settings;
    const save = vi.fn(async (_s: unknown) => {});
    (t as unknown as { saveSettings: unknown }).saveSettings = save;
    const store = new DeskStore(t);
    await store.start();
    try {
      await store.saveSettings({ notifications: true });
      expect(save).toHaveBeenLastCalledWith({ ...settings, notifications: true });
      expect(store.settings?.notifications).toBe(true);
      save.mockRejectedValueOnce(new Error('no'));
      await expect(store.saveSettings({ whisperModel: 'b.bin' })).rejects.toThrow('no');
      expect(store.settings?.whisperModel).toBe('a.bin');
    } finally {
      store.stop();
    }
  });

  describe('overlapping saves of the settings', () => {
    const settings = { daemonMode: 'mock', transport: 'socket', socketPath: '', httpUrl: '', serveArgs: ['serve'], view: 'expanded', announcements: false, notifications: false, whisperModel: '' };
    /** A store whose saves wait: `end` closes the oldest one, well or with an error. */
    async function slow() {
      const { t } = fake();
      const sent: Array<Record<string, unknown>> = [];
      const open: Array<(err?: Error) => void> = [];
      Object.assign(t, {
        getSettings: async () => ({ ...settings }),
        saveSettings: (s: Record<string, unknown>) => new Promise<void>((ok, no) => { sent.push({ ...s }); open.push((e) => (e ? no(e) : ok())); }),
      });
      const store = new DeskStore(t);
      await store.start();
      const settle = () => new Promise((r) => setTimeout(r, 0));
      const end = async (err?: Error) => { await settle(); open.shift()?.(err); await settle(); };
      return { store, sent, end };
    }

    it('the second starts from what the first saved', async () => {
      const { store, sent, end } = await slow();
      try {
        const both = Promise.all([store.saveSettings({ notifications: true }), store.saveSettings({ whisperModel: 'a.bin' }), store.useRealAgents()]);
        await end(); await end(); await end();
        await both;
        expect(sent.at(-1)).toMatchObject({ notifications: true, whisperModel: 'a.bin', daemonMode: 'serve' });
        expect(store.settings).toMatchObject({ notifications: true, whisperModel: 'a.bin', daemonMode: 'serve' });
      } finally {
        store.stop();
      }
    });

    it('one that fails leaves nothing behind and does not stop the next', async () => {
      const { store, sent, end } = await slow();
      try {
        const first = store.saveSettings({ notifications: true }).catch((e: Error) => e.message);
        const second = store.saveSettings({ whisperModel: 'a.bin' });
        await end(new Error('disk full')); await end();
        expect(await first).toBe('disk full');
        await second;
        expect(sent.at(-1)).toMatchObject({ notifications: false, whisperModel: 'a.bin' });
        expect(store.settings).toMatchObject({ notifications: false, whisperModel: 'a.bin' });
      } finally {
        store.stop();
      }
    });

    it('decides that nothing changed only when its turn comes', async () => {
      const { store, sent, end } = await slow();
      try {
        const both = Promise.all([store.saveSettings({ whisperModel: 'a.bin' }, true), store.saveSettings({ whisperModel: '' }, true)]);
        await end(); await end();
        await both;
        expect(store.settings?.whisperModel).toBe('');
        await store.saveSettings({ whisperModel: '' }, true);
        expect(sent).toHaveLength(2);
      } finally {
        store.stop();
      }
    });

    it('keeps a view chosen while it was saving', async () => {
      const { store, end } = await slow();
      try {
        const save = store.saveSettings({ notifications: true });
        await new Promise((r) => setTimeout(r, 0));
        store.setView('pill');
        await end();
        await save;
        expect(store.settings).toMatchObject({ notifications: true, view: 'pill' });
      } finally {
        store.stop();
      }
    });
  });

  it('first start: the demo card, leaving the demo, and «non ora» for good', async () => {
    const { t, handlers } = fake();
    const saved: unknown[] = [];
    const settings = { daemonMode: 'mock', transport: 'socket', socketPath: '', httpUrl: '', serveArgs: ['serve'], view: 'pill', announcements: false };
    (t as unknown as { getSettings: unknown }).getSettings = async () => settings;
    (t as unknown as { saveSettings: unknown }).saveSettings = async (s: unknown) => { saved.push(s); };
    const store = new DeskStore(t);
    await store.start();
    try {
      handlers().tree(tree([]));
      expect(store.firstRun).toEqual({ kind: 'demo' });
      // inside the app the pill opens on the card, and stays a pill
      expect(store.greeting).toBeNull();
      store.openFirstRun();
      expect(store.greeting).toEqual({ step: { kind: 'demo' }, starting: false });
      expect(t.setView).not.toHaveBeenCalled();

      await store.useRealAgents();
      expect(saved).toEqual([{ ...settings, daemonMode: 'serve' }]);
      expect(store.settings?.daemonMode).toBe('serve');
      // a real daemon, Claude found, no hooks: the hooks step
      handlers().tree(tree([], { server: { version: 't', apiVersion: '1.4', time: at(10), hooksClaude: 'missing', hooksCodex: 'missing', agents: [{ harness: 'claude', found: true }, { harness: 'codex', found: false }] } }));
      expect(store.firstRun).toEqual({ kind: 'hooks', tools: ['claude'] });

      store.dismissFirstRun();
      expect(store.firstRun).toBeNull();
    } finally {
      store.stop();
      globalThis.localStorage?.removeItem('nido.firstRun.done');
    }
  });

  it('first start: the install result stays on the card after the hooks show as installed', async () => {
    const { t, handlers } = fake();
    (t as unknown as { installHooks: unknown }).installHooks = vi.fn(async (tool: string, dryRun: boolean) =>
      ({ tool, file: '/home/user/.claude/settings.json', changed: true, written: !dryRun, backup: '/home/user/.claude/settings.json.bak' }));
    const store = new DeskStore(t);
    await store.start();
    try {
      const server = (hooksClaude: string) => ({ version: 't', apiVersion: '1.4', time: at(10), hooksClaude, hooksCodex: 'missing', agents: [{ harness: 'claude', found: true }, { harness: 'codex', found: false }] });
      handlers().tree(tree([], { server: server('missing') as never }));
      expect(store.welcome).toEqual({ kind: 'hooks', tools: ['claude'] });
      await store.installHooks('claude');
      expect(t.installHooks).toHaveBeenCalledWith('claude', false);
      handlers().tree(tree([], { server: server('installed') as never }));
      expect(store.firstRun).toBeNull();
      expect(store.welcome).toEqual({ kind: 'hooks', tools: ['claude'] });
      expect(store.hooksResults.claude?.written).toBe(true);
      store.dismissFirstRun();
      expect(store.welcome).toBeNull();
    } finally {
      store.stop();
    }
  });

  it('asks to replace the hooks of an older version even after the card was closed, until «non ora»', async () => {
    const { t, handlers } = fake();
    (t as unknown as { installHooks: unknown }).installHooks = vi.fn(async (tool: string, dryRun: boolean) =>
      ({ tool, file: '/home/user/.claude/settings.json', changed: true, written: !dryRun }));
    const store = new DeskStore(t);
    await store.start();
    try {
      const send = (hooksClaude: string) => handlers().tree(tree([], { server: { version: 't', apiVersion: '1.4', time: at(10), hooksClaude, hooksCodex: 'missing', agents: [{ harness: 'claude', found: true }, { harness: 'codex', found: false }] } as never }));
      send('missing');
      store.dismissFirstRun();
      expect(store.welcome).toBeNull();
      send('outdated');
      expect(store.welcome).toEqual({ kind: 'hooks', tools: ['claude'] });
      expect(store.hooksToUpdate).toEqual(['claude']);
      // Done: the result shows until the card is closed, and that is no «non ora».
      await store.installHooks('claude');
      send('installed');
      expect(store.welcome).toEqual({ kind: 'hooks', tools: ['claude'] });
      store.dismissFirstRun();
      expect(store.welcome).toBeNull();
      expect(store.hooksUpdateDone).toBe(false);
      store.hooksResults = {};
      send('outdated');
      store.dismissFirstRun();
      expect(store.welcome).toBeNull();
      expect(store.hooksUpdateDone).toBe(true);
    } finally {
      store.stop();
    }
  });

  describe('the first start in the pill', () => {
    const agents = [{ harness: 'claude', found: true }, { harness: 'codex', found: false }];
    const noTools = agents.map((a) => ({ ...a, found: false }));
    const daemon = (hooksClaude: string, found = agents) =>
      tree([], { server: { version: 't', apiVersion: '1.4', time: at(10), hooksClaude, hooksCodex: 'missing', agents: found } as never });
    const demoSettings = { daemonMode: 'mock', transport: 'socket', socketPath: '', httpUrl: '', serveArgs: ['serve'], view: 'pill', announcements: false };

    /** The app as it starts: a pill, with these settings. */
    async function open(mode: 'mock' | 'serve') {
      const { t, handlers } = fake();
      (t as unknown as { getSettings: unknown }).getSettings = async () => ({ ...demoSettings, daemonMode: mode });
      (t as unknown as { saveSettings: unknown }).saveSettings = async () => {};
      (t as unknown as { installHooks: unknown }).installHooks = async (tool: string) =>
        ({ tool, file: '/home/user/.claude/settings.json', changed: true, written: true });
      const store = new DeskStore(t);
      await store.start();
      return { t, store, send: (x: ReturnType<typeof tree>) => handlers().tree(x), conn: (state: 'connecting' | 'connected') => handlers().connection({ state, endpoint: '' }) };
    }

    it('closes with the card, and never changes the view', async () => {
      const { t, store, send } = await open('mock');
      try {
        send(tree([]));
        store.openFirstRun();
        expect(store.greeting).toEqual({ step: { kind: 'demo' }, starting: false });
        store.dismissFirstRun();
        store.openFirstRun(); // the tick
        expect(store.greeting).toBeNull();
        expect(store.view).toBe('pill');
        expect(t.setView).not.toHaveBeenCalled();
      } finally {
        store.stop();
      }
    });

    it('stays open between the steps: demo, real agents, hooks, install result', async () => {
      const { store, send, conn } = await open('mock');
      try {
        send(daemon('installed'));
        store.openFirstRun();
        await store.useRealAgents();
        expect(store.greeting?.starting).toBe(true);
        send(daemon('installed')); // a last tree of the demo says nothing about the real daemon
        expect(store.greeting?.starting).toBe(true);
        conn('connecting');
        conn('connected');
        expect(store.greeting?.starting).toBe(true);
        send(daemon('missing'));
        expect(store.greeting).toEqual({ step: { kind: 'hooks', tools: ['claude'] }, starting: false });
        expect(store.firstRunFinished).toBe(false);
        await store.installHooks('claude');
        send(daemon('installed'));
        expect(store.greeting).toEqual({ step: { kind: 'hooks', tools: ['claude'] }, starting: false }); // the result
        expect(store.firstRunFinished).toBe(true);
      } finally {
        store.stop();
      }
    });

    it('closes when the real daemon needs nothing', async () => {
      const { store, send, conn } = await open('mock');
      try {
        send(tree([]));
        store.openFirstRun();
        await store.useRealAgents();
        conn('connecting');
        send(daemon('installed'));
        expect(store.greeting).toBeNull();
      } finally {
        store.stop();
      }
    });

    it('does not say «starting» for ever when the other daemon never answers', async () => {
      vi.useFakeTimers();
      const { store, send, conn } = await open('mock');
      try {
        send(tree([]));
        store.openFirstRun();
        await store.useRealAgents();
        conn('connecting');
        vi.advanceTimersByTime(10_000);
        expect(store.greeting?.starting).toBe(true);
        vi.advanceTimersByTime(6_000);
        expect(store.greeting).toBeNull();
      } finally {
        store.stop();
        vi.useRealTimers();
      }
    });

    it('no tools found, then the demo', async () => {
      const { store, send, conn } = await open('serve');
      try {
        send(daemon('missing', noTools));
        store.openFirstRun();
        expect(store.greeting).toEqual({ step: { kind: 'noAgents' }, starting: false });
        await store.useDemo();
        expect(store.greeting?.starting).toBe(true);
        conn('connecting');
        send(tree([]));
        expect(store.greeting).toEqual({ step: { kind: 'demo' }, starting: false });
      } finally {
        store.stop();
      }
    });

    it('is not finished while a tool is left, or its note asks for something', async () => {
      const { t, store, send } = await open('serve');
      try {
        send(daemon('missing', agents.map((a) => ({ ...a, found: true }))));
        store.openFirstRun();
        await store.installHooks('claude');
        expect(store.firstRunFinished).toBe(false);
        (t as unknown as { installHooks: unknown }).installHooks = async (tool: string) =>
          ({ tool, file: '/home/user/.codex/config.toml', changed: true, written: true, note: 'trust them in Codex' });
        await store.installHooks('codex');
        expect(store.firstRunFinished).toBe(false);
      } finally {
        store.stop();
      }
    });

    it('hooks to update leave the pill closed; its panel has the card', async () => {
      const { store, send } = await open('serve');
      try {
        send(daemon('outdated'));
        store.openFirstRun();
        expect(store.greeting).toBeNull();
        expect(store.welcome).toEqual({ kind: 'hooks', tools: ['claude'] });
        // Missing hooks still need the person.
        send(daemon('missing'));
        store.openFirstRun();
        expect(store.greeting).toEqual({ step: { kind: 'hooks', tools: ['claude'] }, starting: false });
      } finally {
        store.stop();
      }
    });
  });

  it('the + opens a session only in the app with a real daemon, and passes the choice through', async () => {
    const { t, handlers } = fake();
    const opened: unknown[] = [];
    (t as unknown as { openSession: unknown }).openSession = async (p: string, c: string) => { opened.push([p, c]); };
    let settings: Record<string, unknown> | null = { daemonMode: 'mock', transport: 'socket', socketPath: '', httpUrl: '', serveArgs: ['serve'], view: 'pill', announcements: false };
    (t as unknown as { getSettings: unknown }).getSettings = async () => settings;
    const store = new DeskStore(t);
    await store.start();
    try {
      handlers().tree(tree([]));
      await expect(store.openSession('claude', '/home/user/dev/a')).rejects.toThrow(/demo/i);
      expect(opened).toEqual([]);
      store.settings = { ...(settings as object), daemonMode: 'serve' } as never;
      await store.openSession('claude', '/home/user/dev/a');
      expect(opened).toEqual([['claude', '/home/user/dev/a']]);
    } finally {
      settings = null;
      store.stop();
    }
  });

  it('keeps only the last history answer asked, and says when the daemon is too old', async () => {
    const { t } = fake();
    const answers: Array<(h: unknown) => void> = [];
    (t as unknown as { history: unknown }).history = vi.fn(() => new Promise((res) => answers.push(res)));
    const store = new DeskStore(t);
    await store.start();
    try {
      const a = store.loadHistory({ q: 'ru' });
      const b = store.loadHistory({ q: 'run' });
      const mk = (total: number) => ({ events: [], total, startedAt: T0, firstSeq: 0, complete: true });
      answers[1](mk(2));
      await b;
      answers[0](mk(1)); // the older ask answers late: ignored
      await a;
      expect(store.history?.total).toBe(2);
      expect(store.historyBusy).toBe(false);

      (t as unknown as { history: unknown }).history = vi.fn(async () => { throw new DeskError(404, 'not found'); });
      await store.loadHistory({});
      expect(store.historyError).toContain('più vecchio');
    } finally {
      store.stop();
    }
  });

  it('counts a stretch with the window out of focus as away only from a minute', async () => {
    const { t } = fake();
    const store = new DeskStore(t);
    await store.start();
    try {
      store.leftWindow(1_000);
      store.backInWindow(1_000 + 30_000); // too short
      expect(store.awaySince).toBeNull();
      store.leftWindow(100_000);
      store.leftWindow(110_000); // a second blur does not move the start
      store.backInWindow(100_000 + 120_000);
      expect(store.awaySince).toBe(100_000);
      store.backInWindow(500_000); // coming back without having left changes nothing
      expect(store.awaySince).toBe(100_000);
    } finally {
      store.stop();
    }
  });

  it('asks the summary its own events: since the given time, up to 500, without the panel filters', async () => {
    const { t } = fake();
    const history = vi.fn(async () => ({ events: [], total: 0, startedAt: T0, firstSeq: 0, complete: true }));
    (t as unknown as { history: unknown }).history = history;
    const store = new DeskStore(t);
    await store.start();
    try {
      await store.loadSummary(Date.parse(T0));
      await store.loadSummary(null);
      expect(history).toHaveBeenNthCalledWith(1, { since: new Date(T0).toISOString(), limit: 500 });
      expect(history).toHaveBeenNthCalledWith(2, { since: undefined, limit: 500 });
      expect(store.history).toBeNull(); // the panel's own list is untouched
      expect(store.summaryData?.total).toBe(0);
    } finally {
      store.stop();
    }
  });

  it('answers once with the question as it was shown, and keeps the words when not sent', async () => {
    const { t } = fake();
    let release!: (r: { status: 'sent' }) => void;
    const choose = vi.fn()
      .mockImplementationOnce(() => new Promise((r) => (release = r)))
      .mockResolvedValueOnce({ status: 'not_sent', reason: 'the question changed: look at it again' })
      .mockRejectedValueOnce(new DeskError(404, 'not found'))
      .mockRejectedValueOnce(new DeskError(0, 'daemon unreachable'));
    (t as unknown as { choose: unknown }).choose = choose;
    const store = new DeskStore(t);
    await store.start();
    try {
      const first = store.answerQuestion('claude:s1', 'quale stile?', 'a\nb', { option: 2 });
      expect(store.replies['claude:s1'].status).toBe('sending');
      await store.answerQuestion('claude:s1', 'quale stile?', 'a\nb', { option: 2 }); // a double click
      release({ status: 'sent' });
      await first;
      expect(choose).toHaveBeenCalledTimes(1);
      expect(choose).toHaveBeenCalledWith('claude:s1', { question: 'quale stile?', detail: 'a\nb', option: 2 });

      store.writeReply('claude:s2', 'quale?', 'a', 'verde');
      await store.answerQuestion('claude:s2', 'quale?', 'a', { text: 'verde' });
      expect(choose).toHaveBeenLastCalledWith('claude:s2', { question: 'quale?', detail: 'a', text: 'verde' });
      expect(store.replies['claude:s2']).toMatchObject({ status: 'writing', text: 'verde' });
      expect(store.replies['claude:s2'].error).toContain('changed');
      await store.answerQuestion('claude:s2', 'quale?', 'a', { text: 'verde' }); // a daemon older than 1.6
      expect(store.replies['claude:s2'].error).toContain('più vecchio');
      await store.answerQuestion('claude:s2', 'quale?', 'a', { text: 'verde' });
      expect(store.replies['claude:s2']).toMatchObject({ text: 'verde', error: 'daemon unreachable' });
      expect(choose).toHaveBeenCalledTimes(4); // never retried by itself
    } finally {
      store.stop();
    }
  });

  it('keeps words whose question left, and forgets a sent answer so it can be asked again', async () => {
    const { t, handlers } = fake();
    (t as unknown as { choose: unknown }).choose = vi.fn().mockResolvedValue({ status: 'sent' });
    const store = new DeskStore(t);
    await store.start();
    try {
      const asking = tree([session('claude:s1', [node('claude:s1', { state: 'needs_attention', attention: { kind: 'question', title: 'quale?', detail: 'a', context: '' } })])]);
      const working = tree([session('claude:s1', [node('claude:s1')])]);
      handlers().tree(asking);
      store.writeReply('claude:s1', 'quale?', 'a', 'verde');
      expect(store.strandedReply).toBeNull();
      handlers().tree(working);
      expect(store.strandedReply).toBe('claude:s1');
      expect(store.replies['claude:s1'].text).toBe('verde');
      store.dropReply('claude:s1');
      expect(store.strandedReply).toBeNull();

      handlers().tree(asking);
      await store.answerQuestion('claude:s1', 'quale?', 'a', { option: 1 });
      expect(store.replies['claude:s1'].status).toBe('sent');
      handlers().tree(working);
      expect(store.replies['claude:s1']).toBeUndefined();
    } finally {
      store.stop();
    }
  });
});
