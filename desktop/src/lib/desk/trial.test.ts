import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { PermissionRequest, SessionTree, Tree } from '$contract/desk-api';
import { node, session, tree } from './fixtures';
import { DeskStore } from './store.svelte';
import type { DeskTransport, Handlers } from './transport';
import { cleanVersion, parseResults, readSystem, report, STEPS } from './trial';

// Work data that must never leave the screen: one canary per field that holds some.
const SECRET = 'SEGRETO';
const caps = { status: true, answer: false, focus: true, copy: true, send: true, choose: true };
const secretSession = (n: number, over: Partial<SessionTree> = {}) => {
  const id = `claude:${SECRET}-id${n}`;
  return session(id, [node(id, { title: `${SECRET} task`, lastMessage: `${SECRET} risposta`, activity: { tool: `${SECRET} tool`, detail: `${SECRET} rm` } })], {
    folder: `${SECRET}-cartella${n}`, cwd: `/home/${SECRET}/lavoro`, title: `${SECRET} titolo`, surface: 'editor', agentVersion: '2.1.353', capabilities: caps, ...over,
  });
};
const A = secretSession(1);
const B = secretSession(2);
const server = { version: `0.3.0-${SECRET}`, apiVersion: '1.13', time: '2026-12-10T14:34:34Z', hooksClaude: 'installed', hooksCodex: 'missing', agentctl: `/home/${SECRET}/agentctl`, agents: [] } as Tree['server'];
const treeOf = (...s: SessionTree[]) => tree(s, { server });
const asking = (s: SessionTree, choose = true): SessionTree => ({
  ...s, capabilities: { ...caps, choose },
  nodes: [{ ...s.nodes[0], state: 'needs_attention', attention: { kind: 'question', title: `${SECRET} quale?`, detail: `${SECRET} a\n${SECRET} b`, context: SECRET } }],
});
const closed = (over: Partial<PermissionRequest> = {}): PermissionRequest => ({
  id: `pr_${SECRET}`, nodeId: A.key, sessionKey: A.key, harness: 'claude', tool: `${SECRET} tool`, title: SECRET, detail: `${SECRET} rm -rf`, context: SECRET,
  createdAt: '2026-12-10T14:34:24Z', expiresAt: '2026-12-10T14:35:09Z', state: 'allowed', decidedBy: 'deck', ...over,
});

let disk: Map<string, string>;
let store: DeskStore;
let h: Handlers;
let transport: Record<'decide' | 'focus' | 'sendText' | 'choose' | 'openSession' | 'copy', ReturnType<typeof vi.fn>>;

async function boot() {
  transport = {
    decide: vi.fn(), focus: vi.fn(), openSession: vi.fn(), copy: vi.fn(async () => {}),
    sendText: vi.fn(async () => ({ status: 'sent' })), choose: vi.fn(async () => ({ status: 'sent' })),
  };
  store = new DeskStore({
    ...transport, kind: 'browser', nativeFocus: false, start: async (x: Handlers) => { h = x; }, getSettings: async () => null, setView: async () => {},
  } as unknown as DeskTransport);
  await store.start();
}
beforeEach(async () => {
  disk = new Map();
  vi.stubGlobal('localStorage', { getItem: (k: string) => disk.get(k) ?? null, setItem: (k: string, v: string) => disk.set(k, v), removeItem: (k: string) => disk.delete(k) });
  await boot();
});
afterEach(() => {
  store.stop();
  vi.unstubAllGlobals();
});

const trial = () => store.trial;
/** Opens the trial at a step, by skipping the ones before. */
async function at(step: (typeof STEPS)[number]) {
  await trial().start();
  while (trial().step !== step) trial().skip();
}
async function send(leave = true) {
  store.setDraft(A.key, `${SECRET} destinatario`, `${SECRET} messaggio`);
  if (leave) store.leftWindow();
  await store.sendDraft();
}

describe('the whole trial', () => {
  it('goes through the five steps, and never acts by itself', async () => {
    h.tree(treeOf(B));
    expect(trial().open).toBe(false);
    await trial().start();
    h.tree(treeOf(A, B));
    expect(trial().ask).toBe('yours');
    trial().answer('yours');
    h.permission(closed());
    trial().answer('didIt');
    h.tree(treeOf(asking(A), B));
    expect(trial().ask).toBeNull();
    expect(Object.values(transport).every((f) => f.mock.calls.length === 0)).toBe(true);
    const a = asking(A).nodes[0].attention!;
    await store.answerQuestion(A.key, a.title, a.detail, { option: 1 });
    expect(trial().note).toBe('answerSent');
    h.tree(treeOf(A, B));
    trial().answer('rightAnswer');
    await send();
    trial().answer('once');
    trial().answer('otherNone');
    expect(trial().step).toBe('focus');
    trial().window('windowRight');
    expect(trial().step).toBeNull();
    expect(STEPS.map((s) => trial().results[s]?.outcome)).toEqual(['ok', 'ok', 'ok', 'ok', 'ok']);
    // Only the person's own answer and message went out, once each.
    expect(transport.choose).toHaveBeenCalledTimes(1);
    expect(transport.sendText).toHaveBeenCalledTimes(1);
    expect(transport.decide).not.toHaveBeenCalled();
    expect(transport.focus).not.toHaveBeenCalled();
  });
});

describe('no work data in the summary or on disk', () => {
  it('whatever happens in each step', async () => {
    const check = () => {
      expect(trial().report).not.toContain(SECRET);
      expect([...disk.values()].join()).not.toContain(SECRET);
      expect(trial().report).not.toMatch(/[/\\]home|claude:|pr_/);
    };
    h.tree(treeOf(B));
    await trial().start();
    h.tree(treeOf(A, B));
    trial().answer('wrongKind');
    check();
    h.permission(closed({ state: 'expired', decidedBy: 'timeout' }));
    trial().problem('noEffect');
    check();
    h.tree(treeOf(asking(A, false), B));
    h.tree(treeOf(A, B));
    trial().answer('sameOptions');
    check();
    transport.sendText.mockResolvedValue({ status: 'fallback', fallback: 'clipboard', reason: `${SECRET} motivo` });
    await send();
    expect(trial().ask).toBe('copied');
    trial().answer('noteLimit');
    store.selected = A.key;
    trial().window('windowOther');
    check();
    expect(trial().report).toContain('plugin nell\'editor');
    expect(trial().report).toContain('Claude Code: 2.1.353');
    expect(trial().report).toContain('daemon 0.3.0');
    // Every code has its words.
    expect(trial().report).not.toMatch(/trial\./);
    // The only strings on disk are codes and versions.
    const strings: string[] = [];
    JSON.parse([...disk.values()][0], (_, v) => { if (typeof v === 'string') strings.push(v); return v; });
    expect(strings.filter((s) => !/^[A-Za-z0-9_]*$/.test(s) && !/^\d+\.\d+\.\d+$/.test(s))).toEqual([]);
  });
  it('a file changed by hand brings nothing in', () => {
    const bad = JSON.stringify({ see: { outcome: 'ok', why: SECRET, facts: [SECRET, 'appeared'], said: SECRET, surface: SECRET, env: { app: `1.0 ${SECRET}`, daemon: SECRET, claude: '192.0.2.1', hooks: SECRET, system: SECRET, demo: SECRET }, note: SECRET }, permission: { outcome: SECRET }, [SECRET]: { outcome: 'ok' } });
    const r = parseResults(bad);
    expect(Object.keys(r)).toEqual(['see']);
    expect(JSON.stringify(r) + report(r)).not.toContain(SECRET);
    expect(r.see?.facts).toEqual(['appeared']);
    expect(r.see?.env.claude).toBe('');
    for (const broken of ['', 'null', '[]', '{', '3', '{"see":null}']) expect(parseResults(broken)).toEqual({});
  });
  it('versions are numbers only', () => {
    expect(['2.1.353', 'v0.3.0', '0.3.0-4-gabc', 'dev', 'ramo-di-prova', '192.0.2.1', 'C:\\1.2.3'].map(cleanVersion)).toEqual(['2.1.353', '0.3.0', '0.3.0', 'dev', '', '', '']);
  });
});

describe('sent is not arrived', () => {
  it('asks the person, and only then says how it went', async () => {
    await at('send');
    h.tree(treeOf(A, B));
    await send();
    expect(trial().ask).toBe('arrived');
    expect(trial().results.send).toBeUndefined();
    trial().answer('never');
    expect(trial().results.send).toMatchObject({ outcome: 'failed', why: 'never', facts: ['twoOpen', 'switchedSeen', 'accepted', 'viaRun'] });
  });
  it('the other session got it too: failed', async () => {
    await at('send');
    h.tree(treeOf(A, B));
    await send();
    trial().answer('once');
    trial().answer('otherGot');
    expect(trial().results.send).toMatchObject({ outcome: 'failed', why: 'otherGot' });
  });
  it('one open session proves nothing', async () => {
    await at('send');
    h.tree(treeOf(A, { ...B, ended: true }));
    await send();
    expect(trial().ask).toBeNull();
    expect(trial().note).toBe('oneOpen');
  });
  it('asks about the other window when it did not see it', async () => {
    await at('send');
    h.tree(treeOf(A, B));
    await send(false);
    trial().answer('once');
    trial().answer('otherNone');
    expect(trial().ask).toBe('switched');
    trial().answer('notSwitched');
    expect(trial().results.send).toMatchObject({ outcome: 'incomplete', why: 'notSwitched' });
  });
  it('a draft thrown away does not count as the one ready when the window changed', async () => {
    await at('send');
    h.tree(treeOf(A, B));
    store.setDraft(A.key, 'x', 'uno');
    store.leftWindow();
    store.clearDraft();
    h.tree(treeOf(A, B));
    store.backInWindow();
    await send(false);
    expect(trial().ask).toBe('arrived');
    trial().answer('once');
    trial().answer('otherNone');
    expect(trial().ask).toBe('switched');
  });
  it('not confirmed by the daemon: never «riuscita»', async () => {
    transport.sendText.mockResolvedValue({ status: 'fallback', fallback: 'check' });
    await at('send');
    h.tree(treeOf(A, B));
    await send();
    trial().answer('once');
    trial().answer('otherNone');
    expect(trial().results.send).toMatchObject({ outcome: 'incomplete', why: 'unconfirmed' });
  });
});

describe('only what Nidō can tell', () => {
  it('a session that was already there is not a new one', async () => {
    h.tree(treeOf(A));
    await trial().start();
    h.tree(treeOf(A));
    expect(trial().ask).toBeNull();
    h.tree(treeOf(A, B));
    trial().answer('notYours');
    h.tree(treeOf(A, B));
    expect(trial().ask).toBeNull();
    expect(trial().step).toBe('see');
  });
  it('the kind of session and its hooks can come after it', async () => {
    h.tree(treeOf(B));
    await trial().start();
    h.tree(treeOf({ ...A, surface: 'cli', tracking: 'seen' }, B));
    h.tree(treeOf(A, B));
    expect(trial().foundSurface).toBe('editor');
    trial().answer('yours');
    expect(trial().results.see).toMatchObject({ surface: 'editor', facts: ['appeared', 'withHooks'] });
  });
  it('a permission answered elsewhere or expired does not count', async () => {
    await at('permission');
    h.tree(treeOf(A));
    h.permission(closed({ state: 'answered_elsewhere', decidedBy: 'app' }));
    expect(trial().note).toBe('permissionElsewhere');
    h.permission(closed({ state: 'expired', decidedBy: 'timeout' }));
    expect(trial().note).toBe('expired');
    expect(trial().ask).toBeNull();
    h.permission(closed({ state: 'denied' }));
    expect(trial().ask).toBe('permission');
    trial().answer('didNot');
    expect(trial().results.permission).toMatchObject({ outcome: 'failed', facts: ['deniedHere'] });
  });
  it('a question closed in Claude, though Nidō could answer it, does not count', async () => {
    await at('question');
    h.tree(treeOf(asking(A)));
    h.tree(treeOf(A));
    expect(trial().ask).toBeNull();
    expect(trial().note).toBe('questionElsewhere');
  });
  it('the outcome of an answer can come after the question left', async () => {
    let done!: (r: unknown) => void;
    transport.choose.mockReturnValue(new Promise((r) => (done = r)));
    await at('question');
    h.tree(treeOf(asking(A)));
    const a = asking(A).nodes[0].attention!;
    const going = store.answerQuestion(A.key, a.title, a.detail, { option: 1 });
    h.tree(treeOf(A));
    done({ status: 'sent' });
    await going;
    expect(trial().ask).toBe('answer');
  });
  it('Codex does not count: the trial is about Claude Code', async () => {
    const c = session('codex:1', [node('codex:1')]);
    h.tree(treeOf());
    await trial().start();
    h.tree(treeOf(c));
    expect(trial().ask).toBeNull();
  });
  it('the last step names the session that was open, though its panel is closed by then', async () => {
    await at('focus');
    h.tree(treeOf(A, B));
    store.selected = A.key;
    trial().look();
    store.selected = null;
    trial().window('windowRight');
    expect(trial().results.focus).toMatchObject({ outcome: 'ok', surface: 'editor', facts: [], said: ['windowRight'] });
  });
  it('watches nothing while closed', async () => {
    await at('permission');
    h.tree(treeOf(A));
    trial().exit();
    h.permission(closed());
    expect(trial().ask).toBeNull();
    expect(trial().results.permission).toBeUndefined();
  });
});

describe('the daemon changes in the middle of a step', () => {
  const on = (demo: boolean, ...s: SessionTree[]) => tree(s, { server: { ...server, version: demo ? 'mock' : '0.3.0' } });
  const mode = (demo: boolean) => { store.settings = { daemonMode: demo ? 'mock' : 'serve' } as DeskStore['settings']; };
  const C = secretSession(3);

  describe.each([[true, 'demo → real'], [false, 'real → demo']])('%s: %s', (demo) => {
    beforeEach(() => mode(demo));

    it('drops the question that waited, keeps the finished steps', async () => {
      await at('permission');
      h.tree(on(demo, A));
      h.permission(closed());
      expect(trial().ask).toBe('permission');
      const see = trial().results.see;
      // The settings change first: what was seen still belongs to the old daemon.
      mode(!demo);
      trial().look();
      expect(trial().ask).toBe('permission');
      expect(trial().demo).toBe(demo);
      h.tree(on(!demo, C));
      expect(trial().ask).toBeNull();
      expect(trial().note).toBe('daemonChanged');
      expect(trial().step).toBe('permission');
      expect(trial().results).toEqual({ see });
      h.permission(closed({ nodeId: C.key, sessionKey: C.key }));
      trial().answer('didIt');
      expect(trial().results.permission).toMatchObject({ outcome: 'ok', env: { demo: !demo } });
    });
    it('answered before the new daemon shows up: it counts for the old one', async () => {
      await at('permission');
      h.tree(on(demo, A));
      h.permission(closed());
      mode(!demo);
      trial().answer('didIt');
      expect(trial().results.permission?.env.demo).toBe(demo);
    });
    it('the sessions of the new daemon\'s first tree are not new', async () => {
      h.tree(on(demo, A));
      await trial().start();
      h.tree(on(demo, A, B));
      expect(trial().ask).toBe('yours');
      h.tree(on(!demo, C));
      h.tree(on(!demo, C));
      expect(trial().ask).toBeNull();
      h.tree(on(!demo, C, B));
      expect(trial().ask).toBe('yours');
    });
    it('forgets questions seen and the window left', async () => {
      await at('question');
      h.tree(on(demo, asking(A, false)));
      h.tree(on(!demo, A));
      expect(trial().ask).toBeNull();
      trial().skip();
      h.tree(on(!demo, A, B));
      store.setDraft(A.key, 'x', 'uno');
      store.leftWindow();
      h.tree(on(demo, A, B));
      await store.sendDraft();
      trial().answer('once');
      trial().answer('otherNone');
      expect(trial().ask).toBe('switched');
    });
    it('a restart of the same daemon loses nothing', async () => {
      await at('permission');
      h.tree(on(demo, A));
      h.permission(closed());
      h.connection({ state: 'disconnected' });
      h.connection({ state: 'connected' });
      h.tree(on(demo));
      h.tree(on(demo, A));
      expect(trial().ask).toBe('permission');
      trial().answer('didIt');
      expect(trial().results.permission?.outcome).toBe('ok');
    });
  });
});

describe('leaving and coming back', () => {
  it('keeps the finished steps after a restart, and does not open by itself', async () => {
    await at('question');
    trial().exit();
    store.stop();
    await boot();
    h.tree(treeOf(A));
    expect(trial().open).toBe(false);
    expect(trial().step).toBe('question');
    await trial().start();
    expect(trial().step).toBe('question');
    await trial().start(true);
    expect(trial().step).toBe('see');
    expect(disk.size).toBe(0);
  });
  it('one step can be tried again from the summary', async () => {
    await at('focus');
    trial().skip();
    trial().redo('focus');
    trial().window('windowUnsure');
    expect(trial().step).toBeNull();
    expect(trial().results.focus?.outcome).toBe('limit');
  });
});

describe('the summary', () => {
  it('says apart what Nidō checked and what the person said, and calls a demo a demo', async () => {
    await at('send');
    h.tree(treeOf(A, B));
    await send();
    trial().answer('once');
    trial().answer('otherNone');
    expect(trial().report).toMatch(/Verificato da Nidō: .*almeno due sessioni.*\n   Detto da te: arrivato una volta sola/);
    expect(trial().report).toContain('daemon vero');
    h.tree(tree([A, B], { server: { ...server, version: 'mock' } }));
    trial().window('windowNone');
    expect(trial().report).toContain('MISTA');
    expect(trial().report).toContain('Motivo (detto da te): non si è mosso niente');
  });
  it('the system is a name', async () => {
    const win = (v?: string) => readSystem({ userAgent: 'Windows NT 10.0', userAgentData: { getHighEntropyValues: async () => ({ platformVersion: v }) } });
    expect([await win('15.0.0'), await win('10.0.0'), await win(), await readSystem({ userAgent: 'Macintosh; Intel Mac OS X' }), await readSystem({ userAgent: 'X11; Linux' })])
      .toEqual(['windows11', 'windows10', 'windows', 'macos', 'linux']);
  });
});
