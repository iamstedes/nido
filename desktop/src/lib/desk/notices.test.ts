import { describe, expect, it, vi } from 'vitest';
import { render } from 'svelte/server';
import type { JournalEvent } from '$contract/desk-api';
import NoticeKinds from '../../components/NoticeKinds.svelte';
import { at, node, session, tree } from './fixtures';
import { chosenKinds, NOTICE_KINDS } from './notices';
import { DeskStore } from './store.svelte';
import type { DeskTransport, Handlers, Settings } from './transport';

const ev = (over: Partial<JournalEvent>): JournalEvent => ({
  seq: 1, at: at(10), kind: 'needs_you', nodeId: 'c:1', sessionKey: 'c:1', harness: 'claude', folder: 'checkout-api',
  agentType: 'main', role: 'main', title: 'scrivi il test', ...over,
});

const perm = { id: 'pr_1', nodeId: 'c:1', sessionKey: 'c:1', harness: 'claude', tool: 'Bash', title: 't', detail: 'npm test',
  context: '', createdAt: at(0), expiresAt: at(45), state: 'open' } as const;

/** Four sessions, each waiting for its reason, and one that has finished. */
const REASONS = ['permission', 'question', 'input', 'error'] as const;
const everything = () => tree([
  ...REASONS.map((kind, i) => session(`c:${i + 1}`, [node(`c:${i + 1}`, {
    state: 'needs_attention', attention: { kind, title: kind, detail: '', context: '', ...(kind === 'permission' ? { requestId: 'pr_1' } : {}) },
  })])),
  session('c:5', [node('c:5', { state: 'idle' })]),
], { permissions: [perm] });

function setup(settings: Partial<Settings>) {
  let h!: Handlers;
  const notify = vi.fn(async (_n: { title: string; body: string }) => true);
  const decide = vi.fn(async () => {});
  const save = vi.fn(async (_s: Settings) => {});
  const store = new DeskStore({
    kind: 'tauri', nativeFocus: true, start: async (x: Handlers) => { h = x; }, decide,
    setView: async () => {}, saveSettings: save, notify,
    getSettings: async () => ({ view: 'pill', announcements: false, ...settings }) as Settings,
  } as unknown as DeskTransport);
  return { store, notify, decide, save, handlers: () => h };
}

/** Which of the five events notified, by their folder. */
async function notified(settings: Partial<Settings>): Promise<string[]> {
  const { store, notify, handlers } = setup(settings);
  await store.start();
  handlers().tree(everything());
  REASONS.forEach((reason, i) => handlers().journal(ev({ seq: i + 1, nodeId: `c:${i + 1}`, folder: reason, reason, ...(reason === 'permission' ? { requestId: 'pr_1' } : {}) })));
  handlers().journal(ev({ seq: 5, kind: 'task_done', nodeId: 'c:5', folder: 'done' }));
  await new Promise((r) => setTimeout(r, 0));
  store.stop();
  return notify.mock.calls.map(([n]) => n.title.split(':')[0]);
}

const NONE = { notifyPermissions: false, notifyErrors: false, notifyCompletions: false };
const ALL = ['permission', 'question', 'input', 'error', 'done'];

describe('which events notify', () => {
  it('none while the notifications are off, whatever is chosen', async () => {
    expect(await notified({})).toEqual([]);
    expect(await notified({ notifications: false, notifyPermissions: true, notifyErrors: true, notifyCompletions: true })).toEqual([]);
  });

  it('all of them for who had the notifications on before the choice existed', async () => {
    expect(await notified({ notifications: true })).toEqual(ALL);
  });

  it.each([
    ['notifyPermissions', ['permission', 'question', 'input']],
    ['notifyErrors', ['error']],
    ['notifyCompletions', ['done']],
  ] as const)('%s, alone and as the only one missing', async (kind, events) => {
    expect(await notified({ notifications: true, ...NONE, [kind]: true })).toEqual(events);
    expect(await notified({ notifications: true, [kind]: false })).toEqual(ALL.filter((e) => !(events as readonly string[]).includes(e)));
  });

  it('none of them, with the notifications on', async () => {
    expect(await notified({ notifications: true, ...NONE })).toEqual([]);
  });

  it('a kind silenced while its event waits for the tree does not notify, not even later', async () => {
    const { store, notify, handlers } = setup({ notifications: true });
    await store.start();
    handlers().tree(tree([session('c:1', [node('c:1')])]));
    const e = ev({ reason: 'permission', requestId: 'pr_1' });
    handlers().journal(e);
    await store.saveSettings({ notifyPermissions: false });
    handlers().tree(everything());
    await store.saveSettings({ notifyPermissions: true });
    handlers().journal(e); // replayed by a reconnect
    await new Promise((r) => setTimeout(r, 0));
    expect(notify).not.toHaveBeenCalled();
    store.stop();
  });
});

it('a silenced permission stays in the list, in the count and in the journal, undecided until the person answers', async () => {
  const { store, notify, decide, handlers } = setup({ notifications: true, ...NONE });
  await store.start();
  handlers().tree(everything());
  handlers().journal(ev({ reason: 'permission', requestId: 'pr_1' }));
  await new Promise((r) => setTimeout(r, 0));
  expect(notify).not.toHaveBeenCalled();
  expect(decide).not.toHaveBeenCalled();
  expect(store.waiting.map((n) => n.id)).toContain('c:1');
  expect(store.permissionOf(store.waiting.find((n) => n.id === 'c:1')!)?.state).toBe('open');
  expect(store.journal).toHaveLength(1);
  expect(await store.decide(perm, 'allow')).toEqual({ ok: true });
  expect(decide).toHaveBeenCalledExactlyOnceWith('pr_1', { decision: 'allow', by: 'deck' });
  store.stop();
});

describe('the choice in the settings', () => {
  const html = (s: Partial<Settings>) => {
    const settings = s as Settings;
    return render(NoticeKinds, { props: { store: {} as DeskStore, settings } }).body.replace(/<!--.*?-->/g, '');
  };
  const now = (s: Partial<Settings>) => /class="now[^>]*>([^<]*)/.exec(html(s))?.[1];

  it('the closed line says how it is now', () => {
    expect(now({})).toBe('Le notifiche di sistema sono spente');
    expect(now({ notifications: true })).toBe('Tutti');
    expect(now({ notifications: true, notifyErrors: false })).toBe('Permessi e domande · Completamenti');
    expect(now({ notifications: true, ...NONE })).toBe('Nessuno: non arriva nessuna notifica');
  });

  it('ticks what is chosen, all of them at the start', () => {
    const ticked = (s: Partial<Settings>) => html(s).match(/<input[^>]*checked/g)?.length ?? 0;
    expect(ticked({})).toBe(3);
    expect(ticked({ notifyErrors: false })).toBe(2);
    expect(ticked(NONE)).toBe(0);
  });

  it('two quick clicks both stay', async () => {
    const { store, save } = setup({ notifications: true });
    await store.start();
    await Promise.all([store.saveSettings({ notifyPermissions: false }, true), store.saveSettings({ notifyErrors: false }, true)]);
    expect(chosenKinds(store.settings!)).toEqual(['notifyCompletions']);
    expect(save).toHaveBeenLastCalledWith(expect.objectContaining({ notifications: true, notifyPermissions: false, notifyErrors: false }));
    // Asking for what is already there saves nothing: the app would read it as «reconnect».
    save.mockClear();
    await store.saveSettings({ notifyErrors: false }, true);
    expect(save).not.toHaveBeenCalled();
    store.stop();
  });

  it('names every kind', () => {
    expect(NOTICE_KINDS).toHaveLength(3);
    for (const name of ['Permessi e domande', 'Errori e blocchi', 'Completamenti']) expect(html({})).toContain(name);
  });
});
