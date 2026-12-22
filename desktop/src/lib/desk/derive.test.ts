import { describe, expect, it } from 'vitest';
import {
  clockOf, elapsedMs, findNode, formatDuration, formatTokens, orderNodes, orderSessions,
  pendingQuestion, permissionFor, secondsLeft, serverNow, sessionState, silentRuns, SILENT_AFTER_MS, waitingNodes, agentCapabilities, questionView, summarize, summarySpeech, SPEECH_MAX, type SummaryLine, firstRunStep, historyNote, historyRows, historySessionOptions, maskHookToken, newSessionAgents, newSessionBlock, recentFolders,
  sendHelp,
} from './derive';
import { at, node, session, tree, T0 } from './fixtures';
import { t } from '$lib/i18n';
import type { JournalEvent } from '$contract/desk-api';

describe('timer', () => {
  it('runs from server.time, advanced by the local clock', () => {
    const t = tree([], { server: { version: 't', apiVersion: '1.0', time: at(30), hooksClaude: 'installed', hooksCodex: 'missing', agents: [] } });
    // this computer's clock is 1 hour off: it must not matter
    const local = Date.parse(T0) + 3_600_000;
    const clock = clockOf(t, local);
    expect(serverNow(clock, local)).toBe(Date.parse(at(30)));
    expect(serverNow(clock, local + 2500)).toBe(Date.parse(at(32.5)));
    expect(elapsedMs(node('s'), serverNow(clock, local + 2500))).toBe(32_500);
  });

  it('never goes backwards when the local clock does', () => {
    const clock = { serverMs: 1000, localMs: 5000 };
    expect(serverNow(clock, 4000)).toBe(1000);
  });

  it('shows the final duration once the node has ended', () => {
    const n = node('s/a', { startedAt: at(3), endedAt: at(14) });
    expect(elapsedMs(n, Date.parse(at(500)))).toBe(11_000);
  });

  it('is never negative', () => {
    expect(elapsedMs(node('s', { startedAt: at(20) }), Date.parse(at(10)))).toBe(0);
    expect(elapsedMs(node('s', { startedAt: 'garbage' }), 0)).toBe(0);
  });

  it('formats durations', () => {
    expect(formatDuration(0)).toBe('0 s');
    expect(formatDuration(42_900)).toBe('42 s');
    expect(formatDuration(185_000)).toBe('3 min 05 s');
    expect(formatDuration(4_320_000)).toBe('1 h 12 min');
  });

  it('counts down to expiresAt', () => {
    const p = { expiresAt: at(45) };
    expect(secondsLeft(p, Date.parse(at(11)))).toBe(34);
    expect(secondsLeft(p, Date.parse(at(44.2)))).toBe(1);
    expect(secondsLeft(p, Date.parse(at(46)))).toBe(0);
  });
});

describe('tokens', () => {
  it('formats tokens', () => {
    expect(formatTokens(950)).toBe('950');
    expect(formatTokens(1590)).toBe('1,6k');
    expect(formatTokens(67_200)).toBe('67,2k');
    expect(formatTokens(250_000)).toBe('250k');
    expect(formatTokens(1_200_000)).toBe('1,2M');
  });
});

describe('order', () => {
  it('puts the parent first and each subagent after its own parent', () => {
    const nodes = [
      node('c:1/b', { startedAt: at(4) }),
      node('c:1/a/x', { startedAt: at(6) }),
      node('c:1', {}),
      node('c:1/a', { startedAt: at(3) }),
      node('c:1/c', { startedAt: at(5) }),
    ];
    const out = orderNodes(nodes);
    expect(out.map((n) => n.id)).toEqual(['c:1', 'c:1/a', 'c:1/a/x', 'c:1/b', 'c:1/c']);
    expect(out.map((n) => n.depth)).toEqual([0, 1, 2, 1, 1]);
  });

  it('keeps the daemon order for siblings started together', () => {
    const out = orderNodes([node('c:1'), node('c:1/z'), node('c:1/a')]);
    expect(out.map((n) => n.id)).toEqual(['c:1', 'c:1/z', 'c:1/a']);
  });

  it('hangs orphans off the root and survives cycles', () => {
    const out = orderNodes([
      node('c:1'),
      node('c:1/a', { parentId: 'c:1/gone' }),
      node('c:1/p', { parentId: 'c:1/q' }),
      node('c:1/q', { parentId: 'c:1/p' }),
    ]);
    expect(out.map((n) => n.id).sort()).toEqual(['c:1', 'c:1/a', 'c:1/p', 'c:1/q']);
    expect(out[0].id).toBe('c:1');
    expect(out.find((n) => n.id === 'c:1/a')!.depth).toBe(1);
  });

  it('puts sessions that need you first, otherwise keeps the daemon order', () => {
    const a = session('c:a', [node('c:a', { state: 'idle' })]);
    const b = session('c:b', [node('c:b', { state: 'working' }), node('c:b/x', { state: 'needs_attention' })]);
    const c = session('c:c', [node('c:c', { state: 'completed' })]);
    expect(orderSessions([a, b, c]).map((s) => s.key)).toEqual(['c:b', 'c:a', 'c:c']);
    expect(orderSessions([a, c]).map((s) => s.key)).toEqual(['c:a', 'c:c']);
  });

  it('gives a session its most urgent state', () => {
    expect(sessionState(session('c:1', [node('c:1', { state: 'completed' }), node('c:1/a', { state: 'working' })]))).toBe('working');
    expect(sessionState(session('c:1', [node('c:1', { state: 'idle' })]))).toBe('idle');
  });
});

describe('attention', () => {
  const waiting = node('c:1/a', {
    state: 'needs_attention',
    attention: { kind: 'permission', title: 'eseguire?', detail: 'npm test', context: 'bash', requestId: 'pr_1' },
  });
  const t = tree([session('c:1', [node('c:1'), waiting])], {
    permissions: [{
      id: 'pr_1', nodeId: 'c:1/a', sessionKey: 'c:1', harness: 'claude', tool: 'Bash', title: 'eseguire?',
      detail: 'npm test', context: 'bash', createdAt: at(11), expiresAt: at(56), state: 'open',
    }],
  });

  it('lists the nodes waiting for you', () => {
    expect(waitingNodes(t).map((n) => n.id)).toEqual(['c:1/a']);
    expect(waitingNodes(null)).toEqual([]);
  });

  it('finds the first node asking a question, and ignores permissions and free input', () => {
    expect(pendingQuestion(t)).toBeNull();
    expect(pendingQuestion(null)).toBeNull();
    const input = node('c:2', { state: 'needs_attention', attention: { kind: 'input', title: 'serve una risposta', detail: '', context: '' } });
    const ask = node('c:3', { state: 'needs_attention', attention: { kind: 'question', title: 'quale file?', detail: 'a.ts\nb.ts', context: '' } });
    const q = tree([session('c:2', [input]), session('c:3', [ask])]);
    expect(pendingQuestion(q)?.node.id).toBe('c:3');
    expect(pendingQuestion(q)?.session.key).toBe('c:3');
    // answered since: the node no longer needs you
    expect(pendingQuestion(tree([session('c:3', [{ ...ask, state: 'working', attention: null }])]))).toBeNull();
  });

  it('finds the open request for a node', () => {
    expect(permissionFor(t, waiting)?.id).toBe('pr_1');
    expect(permissionFor(t, node('c:1'))).toBeUndefined();
    const closed = { ...t, permissions: [{ ...t.permissions[0], state: 'expired' as const }] };
    expect(permissionFor(closed, waiting)).toBeUndefined();
  });

  it('finds a node by id', () => {
    expect(findNode(t, 'c:1/a')?.session.key).toBe('c:1');
    expect(findNode(t, 'nope')).toBeNull();
  });
});

import { capabilities } from './derive';

describe('capabilities', () => {
  const t = tree([]);
  const levels = (s: ReturnType<typeof session>, nativeFocus: boolean) =>
    Object.fromEntries(capabilities(t, s, { nativeFocus }).map((c) => [c.name, c.level]));

  it('follows the daemon (contract 1.1): copy is never send, focus only where the process is known', () => {
    const s = session('claude:1', [node('claude:1', { lastMessage: 'fatto' })], {
      surface: 'desktop',
      capabilities: { status: true, answer: true, focus: false, copy: true, send: false, choose: false },
    });
    expect(levels(s, true)).toEqual({ detect: 'yes', status: 'yes', read: 'yes', focus: 'no', copy: 'yes', send: 'no' });
  });
  it('says yes to send only when the daemon does', () => {
    const s = session('codex:1', [node('codex:1')], {
      surface: 'cli',
      capabilities: { status: true, answer: false, focus: true, copy: true, send: true, choose: false },
    });
    const caps = levels(s, true);
    expect(caps.send).toBe('yes');
    expect(caps.status).toBe('unknown'); // hooksCodex is "missing" in the fixture: global hooks only
    expect(caps.read).toBe('no');
    expect(caps.focus).toBe('unknown');
  });
  it('shows a session seen without hooks as having a partial status', () => {
    const s = session('claude:2', [node('claude:2')], { tracking: 'seen' });
    expect(capabilities(t, s, { nativeFocus: true }).find((c) => c.name === 'status')).toEqual({
      name: 'status',
      level: 'partial',
      note: 'seen',
    });
  });
  it('shows a cloud session (1.9): partial status, no focus, no send', () => {
    const s = session('claude:served:session_01Example', [node('claude:served:session_01Example')], {
      surface: 'cloud',
      capabilities: { status: true, answer: false, focus: false, copy: true, send: false, choose: false, sendBlock: 'cloud' },
    });
    const caps = capabilities(t, s, { nativeFocus: true });
    expect(Object.fromEntries(caps.map((c) => [c.name, c.level]))).toEqual({
      detect: 'yes', status: 'partial', read: 'no', focus: 'no', copy: 'yes', send: 'no',
    });
    expect(caps.find((c) => c.name === 'send')?.note).toBe('cloudSend');
    expect(sendHelp(tree([]), s)).toEqual({ key: 'cloud' });
  });
  it('falls back to deriving them from a 1.0 daemon, never claiming send for the desktop app', () => {
    const s = session('claude:1', [node('claude:1', { lastMessage: 'fatto' })], { surface: 'desktop' });
    delete (s as Partial<typeof s>).capabilities;
    expect(levels(s, false)).toEqual({ detect: 'yes', status: 'yes', read: 'partial', focus: 'no', copy: 'yes', send: 'no' });
    const cli = session('codex:1', [node('codex:1')], { surface: 'cli' });
    delete (cli as Partial<typeof cli>).capabilities;
    expect(levels(cli, true).send).toBe('unknown');
  });
});

describe('why a session cannot be sent to', () => {
  const caps = (sendBlock?: string) =>
    ({ status: true, answer: true, focus: true, copy: true, send: !sendBlock, choose: false, sendBlock }) as never;
  const tree = { server: { agentctl: '/Applications/Nidō.app/Contents/MacOS/agentctl' } } as never;
  const one = (sendBlock: string | undefined, extra: Record<string, unknown> = {}) =>
    session('claude:ab12-cd34', [node('claude:ab12-cd34')], { capabilities: caps(sendBlock), surface: 'cli', cwd: '/home/u/app', ...extra });

  it('says nothing when it can send, when it has ended, or to an older daemon', () => {
    expect(sendHelp(tree, one(undefined))).toBeNull();
    expect(sendHelp(tree, one('ended'))).toBeNull();
    expect(sendHelp(tree, one(undefined, { capabilities: { send: false } }))).toBeNull();
  });

  it('says what a send through the inbox does not do', () => {
    const inbox = one(undefined, { capabilities: { send: true, sendVia: 'inbox' } });
    expect(sendHelp(tree, inbox)).toEqual({ key: 'inbox' });
    expect(sendHelp(tree, one('bypass'))).toEqual({ key: 'bypass' });
  });

  it('gives no terminal commands for the plugin in an editor (1.12)', () => {
    const s = one('not_run', { surface: 'editor' });
    expect(sendHelp(tree, s)).toEqual({ key: 'editor' });
    expect(capabilities(tree, s, { nativeFocus: true }).find((c) => c.name === 'send')?.note).toBe('editorCopy');
  });

  it('gives the commands for a session opened without the deck', () => {
    expect(sendHelp(tree, one('not_run'))).toEqual({
      key: 'not_run',
      resume: "cd /home/u/app && '/Applications/Nidō.app/Contents/MacOS/agentctl' run claude --resume ab12-cd34",
      install: "'/Applications/Nidō.app/Contents/MacOS/agentctl' install-shell",
    });
  });

  it('quotes a folder name so it stays a name', () => {
    const h = sendHelp(null, one('not_run', { cwd: "/tmp/it's; rm -rf x" }));
    expect(h?.resume).toBe("cd '/tmp/it'\\''s; rm -rf x' && agentctl run claude --resume ab12-cd34");
    expect(sendHelp(null, one('not_run', { cwd: '/tmp/a\nb' }))).toEqual({ key: 'not_run_other' });
  });

  it('writes a PowerShell line on Windows, with no install command', () => {
    const win = { server: { agentctl: 'C:\\Program Files\\Nido\\agentctl.exe' } } as never;
    expect(sendHelp(win, one('not_run', { cwd: 'C:\\dev\\app' }))).toEqual({
      key: 'not_run',
      resume: "cd C:\\dev\\app; & 'C:\\Program Files\\Nido\\agentctl.exe' run claude --resume ab12-cd34",
    });
  });

  it('keeps the other reasons apart, and offers no command for the desktop app or Codex', () => {
    for (const b of ['waiting', 'two_runs', 'connecting', 'restarted']) expect(sendHelp(tree, one(b))).toEqual({ key: b });
    expect(sendHelp(tree, one('not_run', { surface: 'desktop' }))).toEqual({ key: 'desktop' });
    expect(sendHelp(tree, one('not_run', { harness: 'codex' }))).toEqual({ key: 'not_run_other' });
    for (const k of ['not_run', 'not_run_other', 'desktop', 'waiting', 'two_runs', 'connecting', 'restarted'])
      expect(t(`sendHelp.${k}`)).not.toBe(`sendHelp.${k}`);
  });
});

describe('silent runs', () => {
  const run = (id: string, since: string) => ({ id, program: 'claude', cwd: '/home/user/nuova', folder: 'nuova', since });
  const base = Date.parse(T0);

  it('lists a run only once it has been quiet for the threshold', () => {
    const t = tree([], { pendingRuns: [run('a', T0)] });
    expect(silentRuns(t, base + SILENT_AFTER_MS - 1)).toEqual([]);
    expect(silentRuns(t, base + SILENT_AFTER_MS).map((r) => r.id)).toEqual(['a']);
  });

  it('keeps the daemon order and drops only the young ones', () => {
    const t = tree([], { pendingRuns: [run('old', T0), run('young', at(9))] });
    expect(silentRuns(t, base + 9_500).map((r) => r.id)).toEqual(['old']);
    expect(silentRuns(t, base + 60_000).map((r) => r.id)).toEqual(['old', 'young']);
  });

  it('is empty without a tree, with a daemon older than 1.3, or with an unreadable time', () => {
    expect(silentRuns(null, base)).toEqual([]);
    const old = tree([]) as unknown as Record<string, unknown>;
    delete old.pendingRuns;
    expect(silentRuns(old as never, base + 99_000)).toEqual([]);
    expect(silentRuns(tree([], { pendingRuns: [run('x', 'not a time')] }), base + 99_000)).toEqual([]);
  });
});

describe('agent capabilities', () => {
  const server = (over: object) => ({
    server: { version: 't', apiVersion: '1.4', time: at(10), hooksClaude: 'installed', hooksCodex: 'installed',
      agents: [{ harness: 'claude', found: true }, { harness: 'codex', found: true }], ...over },
  }) as never;
  const by = (caps: ReturnType<typeof agentCapabilities>, name: string) => caps.find((c) => c.name === name)!;
  const here = { nativeFocus: true };

  it('Claude found with hooks: status and reading are yes, sending only from the deck', () => {
    const c = agentCapabilities(server({}), 'claude', here);
    expect(by(c, 'installed').level).toBe('yes');
    expect(by(c, 'status').level).toBe('yes');
    expect(by(c, 'read').level).toBe('yes');
    expect(by(c, 'send')).toMatchObject({ level: 'partial', note: 'runOnly' });
    expect(by(c, 'copy').level).toBe('yes');
  });

  it('never says yes for Codex: nothing has been tried with a real one', () => {
    const c = agentCapabilities(server({}), 'codex', here);
    expect(c.filter((x) => x.level === 'yes').map((x) => x.name)).toEqual(['installed', 'copy']);
    expect(by(c, 'status')).toMatchObject({ level: 'unknown', note: 'codexUnverified' });
    expect(by(c, 'send')).toMatchObject({ level: 'unknown', note: 'codexUnverified' });
  });

  it('without hooks the state is to check, with the hooks state in the note', () => {
    const c = agentCapabilities(server({ hooksClaude: 'missing' }), 'claude', here);
    expect(by(c, 'status')).toMatchObject({ level: 'unknown', note: 'hooks', params: { hooks: 'missing' } });
    expect(by(c, 'read').level).toBe('unknown');
  });

  it('a tool the daemon did not find: no for everything but copying', () => {
    const c = agentCapabilities(server({ agents: [{ harness: 'claude', found: true }, { harness: 'codex', found: false }] }), 'codex', here);
    expect(by(c, 'installed')).toMatchObject({ level: 'no', note: 'notFound' });
    for (const n of ['status', 'read', 'focus', 'send']) expect(by(c, n)).toMatchObject({ level: 'no', note: 'needsTool' });
    expect(by(c, 'copy').level).toBe('yes');
  });

  it('an older daemon, or no tree: «non so», not «non trovato»', () => {
    const old = { server: { version: 't', apiVersion: '1.3', time: at(10), hooksClaude: 'installed', hooksCodex: 'missing' } } as never;
    expect(by(agentCapabilities(old, 'claude', here), 'installed')).toMatchObject({ level: 'unknown', note: 'noInfo' });
    expect(by(agentCapabilities(null, 'claude', here), 'installed').level).toBe('unknown');
    expect(by(agentCapabilities(old, 'claude', here), 'status').level).toBe('yes'); // it still follows the hooks
  });

  it('focus follows what this system can do', () => {
    expect(by(agentCapabilities(server({}), 'claude', { nativeFocus: false }), 'focus')).toMatchObject({ level: 'no', note: 'focusTodo' });
    expect(by(agentCapabilities(server({}), 'claude', here), 'focus')).toMatchObject({ level: 'unknown', note: 'focusTry' });
  });
});

describe('first start', () => {
  const srv = (over: object) =>
    tree([], {
      server: { version: 't', apiVersion: '1.4', time: at(10), hooksClaude: 'missing', hooksCodex: 'missing',
        agents: [{ harness: 'claude', found: true }, { harness: 'codex', found: false }], ...over },
    });
  const real = { daemonMode: 'serve' as const };

  it('is the demo whenever the fake daemon runs, whatever the tree says', () => {
    expect(firstRunStep(srv({}), { daemonMode: 'mock' }, false)).toEqual({ kind: 'demo' });
    expect(firstRunStep(null, { daemonMode: 'mock' }, false)).toEqual({ kind: 'demo' });
  });

  it('asks for the hooks of a tool that was found and has none', () => {
    expect(firstRunStep(srv({}), real, false)).toEqual({ kind: 'hooks', tools: ['claude'] });
    const both = srv({ agents: [{ harness: 'claude', found: true }, { harness: 'codex', found: true }] });
    expect(firstRunStep(both, real, false)).toEqual({ kind: 'hooks', tools: ['claude', 'codex'] });
  });

  it('does not ask for what is installed, outdated aside, or for what Codex must trust itself', () => {
    expect(firstRunStep(srv({ hooksClaude: 'installed' }), real, false)).toBeNull();
    expect(firstRunStep(srv({ hooksClaude: 'outdated' }), real, false)).toEqual({ kind: 'hooks', tools: ['claude'] });
    const codex = srv({ hooksClaude: 'installed', hooksCodex: 'untrusted', agents: [{ harness: 'codex', found: true }] });
    expect(firstRunStep(codex, real, false)).toBeNull();
  });

  it('asks to replace the hooks of an older version, even to who closed the card or has sessions', () => {
    const t = srv({ hooksClaude: 'outdated' });
    t.sessions = [session('claude:s1', [node('claude:s1')], { tracking: 'hooks' })];
    expect(firstRunStep(t, real, true)).toEqual({ kind: 'hooks', tools: ['claude'] });
    expect(firstRunStep(t, real, true, true)).toBeNull(); // «non ora» to the update
    expect(firstRunStep(srv({ hooksClaude: 'missing' }), real, true)).toBeNull();
    expect(firstRunStep(srv({ hooksClaude: 'outdated' }), { daemonMode: 'mock' }, true)).toBeNull();
  });

  it('does not ask when a session of that tool already reports through hooks', () => {
    const t = srv({});
    t.sessions = [session('claude:s1', [node('claude:s1')], { tracking: 'hooks' })];
    expect(firstRunStep(t, real, false)).toBeNull();
  });

  it('says no tool was found, but only for a daemon that reports it', () => {
    expect(firstRunStep(srv({ agents: [{ harness: 'claude', found: false }, { harness: 'codex', found: false }] }), real, false))
      .toEqual({ kind: 'noAgents' });
    const old = srv({}) as unknown as { server: Record<string, unknown> };
    delete old.server.agents;
    expect(firstRunStep(old as never, real, false)).toBeNull();
    expect(firstRunStep(null, real, false)).toBeNull();
  });

  it('stays quiet once the person said «non ora»', () => {
    expect(firstRunStep(srv({}), { daemonMode: 'mock' }, true)).toBeNull();
    expect(firstRunStep(srv({}), real, true)).toBeNull();
  });
});

describe('install diff on screen', () => {
  it('hides the hook token and leaves the rest', () => {
    const diff = '+             "headers": {\n+               "X-Desk-Token": "c167bf22a09b4df8a854a4dfb9167855dc"\n+             },\n+  "url": "http://127.0.0.1:7350/x"';
    const out = maskHookToken(diff);
    expect(out).not.toContain('c167bf22');
    expect(out).toContain('"X-Desk-Token": "…"');
    expect(out).toContain('"url": "http://127.0.0.1:7350/x"');
    expect(maskHookToken('nothing here')).toBe('nothing here');
  });
});

describe('new session (the + button)', () => {
  it('is blocked in the demo and in a browser, open in the app with a real daemon', () => {
    expect(newSessionBlock({ daemonMode: 'mock' }, 'tauri')).toBe('demo');
    expect(newSessionBlock({ daemonMode: 'serve' }, 'browser')).toBe('browser');
    expect(newSessionBlock({ daemonMode: 'serve' }, 'tauri')).toBeNull();
    expect(newSessionBlock({ daemonMode: 'external' }, 'tauri')).toBeNull();
  });

  it('turns off a tool the daemon did not find, with the reason, and marks Codex unverified', () => {
    const t = tree([], { server: { version: 't', apiVersion: '1.4', time: at(10), hooksClaude: 'installed', hooksCodex: 'missing',
      agents: [{ harness: 'claude', found: true }, { harness: 'codex', found: false }] } });
    expect(newSessionAgents(t)).toEqual([
      { harness: 'claude', enabled: true, unverified: false },
      { harness: 'codex', enabled: false, reason: 'notFound', unverified: true },
    ]);
  });

  it('keeps both on when the daemon does not say (older than 1.4)', () => {
    const old = tree([]) as unknown as { server: Record<string, unknown> };
    delete old.server.agents;
    expect(newSessionAgents(old as never).map((a) => a.enabled)).toEqual([true, true]);
    expect(newSessionAgents(null).map((a) => a.enabled)).toEqual([true, true]);
  });

  it('lists the folders seen, most recent first, once each, and drops odd paths', () => {
    const t = tree([
      session('claude:a', [node('claude:a')], { cwd: '/home/user/dev/a', folder: 'a', lastActive: at(5) }),
      session('claude:b', [node('claude:b')], { cwd: '/home/user/dev/b', folder: 'b', lastActive: at(9) }),
      session('claude:c', [node('claude:c')], { cwd: '/home/user/dev/a', folder: 'a', lastActive: at(2) }),
      session('claude:d', [node('claude:d')], { cwd: '/home/user/dev/x\ny', folder: 'x', lastActive: at(8) }),
    ], { pendingRuns: [{ id: 'r', program: 'claude', cwd: '/home/user/dev/new', folder: 'new', since: at(7) }] });
    expect(recentFolders(t).map((f) => f.cwd)).toEqual(['/home/user/dev/b', '/home/user/dev/new', '/home/user/dev/a']);
    expect(recentFolders(t, 2)).toHaveLength(2);
    expect(recentFolders(null)).toEqual([]);
  });
});

describe('history (the "Oggi" panel)', () => {
  const ev = (seq: number, over: Partial<JournalEvent> = {}): JournalEvent => ({
    seq, at: at(seq * 60), kind: 'needs_you', nodeId: 'claude:s1', sessionKey: 'claude:s1', harness: 'claude',
    folder: 'example', agentType: 'main', role: 'main', title: 'run this command?', ...over,
  });

  it('lists the newest first, with the label of what happened', () => {
    const rows = historyRows({ events: [ev(1, { reason: 'permission' }), ev(2, { kind: 'task_done', title: 'tests pass' }), ev(3, { reason: 'question', title: 'which file?' })] });
    expect(rows.map((r) => r.seq)).toEqual([3, 2, 1]);
    expect(rows.map((r) => r.label)).toEqual(['today.event.needs_you.question', 'today.event.task_done', 'today.event.needs_you.permission']);
    expect(rows[0].time).toMatch(/^\d\d:\d\d$/);
  });

  it('names the project by folder, else by session, and adds only what the event says', () => {
    const rows = historyRows({ events: [
      ev(1, { detail: 'npm test' }),
      ev(2, { folder: '', title: 'same', detail: 'same' }),
      ev(3, { title: '', detail: 'only detail' }),
    ] });
    expect(rows[2].project).toBe('example');
    expect(rows[2].text).toBe('run this command? · npm test');
    expect(rows[1].project).toBe('claude:s1');
    expect(rows[1].text).toBe('same');
    expect(rows[0].text).toBe('only detail');
  });

  it('keeps a question\'s options one per entry, numbered, out of the text line', () => {
    const [q] = historyRows({ events: [ev(1, { reason: 'question', title: 'pick a color', detail: 'Red — warm\nGreen — calm' })] });
    expect(q.text).toBe('pick a color');
    expect(q.options).toEqual([{ n: 1, label: 'Red', description: 'warm' }, { n: 2, label: 'Green', description: 'calm' }]);
    const [p] = historyRows({ events: [ev(2, { reason: 'permission', detail: 'a\nb' })] });
    expect(p.options).toEqual([]);
    expect(p.text).toBe('run this command? · a\nb');
  });

  it('does not invent a label for a reason it does not know', () => {
    const [a, b] = historyRows({ events: [ev(1, { kind: 'permission_closed', reason: 'weird' }), ev(2, { reason: 'weird' })] });
    expect(a.label).toBe('today.event.needs_you.other');
    expect(b.label).toBe('today.event.permission_closed.other');
    expect(historyRows(null)).toEqual([]);
  });

  it('says where the list starts and whether older events are gone', () => {
    expect(historyNote(null)).toBeNull();
    expect(historyNote({ startedAt: at(0), complete: true })).toMatchObject({ kind: 'since' });
    expect(historyNote({ startedAt: at(0), complete: false })).toMatchObject({ kind: 'dropped' });
    expect(historyNote({ startedAt: at(0), complete: true })?.since).toMatch(/^\d\d:\d\d$/);
  });

  it('offers the sessions of the tree and of the events, once, with the selected one kept', () => {
    const t = tree([session('claude:s1', [node('claude:s1')], { folder: 'beta' })]);
    const opts = historySessionOptions(t, { events: [ev(1, { sessionKey: 'claude:s9', folder: 'alpha' }), ev(2, { sessionKey: 'claude:s1' })] }, 'codex:gone');
    expect(opts.map((o) => o.key)).toEqual(['claude:s9', 'claude:s1', 'codex:gone']); // by label: alpha, beta, codex:gone
    expect(opts.find((o) => o.key === 'claude:s1')?.label).toBe('beta');
  });
});

describe('summary read aloud', () => {
  it('has a limit the core also enforces', () => {
    expect(SPEECH_MAX).toBe(4000);
  });
  const say = (l: { key: string; params: Record<string, string | number> }) => `${l.key}:${Object.values(l.params).join(',')}.`;
  it('reads exactly the lines on screen, each as one sentence', () => {
    const lines: SummaryLine[] = [{ key: 'a', params: { n: 2 } }, { key: 'b', params: { list: 'shop-web' } }];
    expect(summarySpeech({ events: 3, lines }, say, 'Niente.')).toBe('a:2. b:shop-web.');
  });
  it('says that nothing happened when there are no events, and adds the dropped warning last', () => {
    expect(summarySpeech({ events: 0, lines: [] }, say, 'Non è successo niente.')).toBe('Non è successo niente.');
    expect(summarySpeech({ events: 0, lines: [] }, say, 'Niente.', 'Più vecchi scartati.')).toBe('Niente. Più vecchi scartati.');
    expect(summarySpeech({ events: 1, lines: [{ key: 'a', params: { n: 1 } }] }, say, 'Niente.', 'Scartati.')).toBe('a:1. Scartati.');
  });
});

describe('summary (what happened while I was away)', () => {
  const ev = (seq: number, kind: JournalEvent['kind'], over: Partial<JournalEvent> = {}): JournalEvent => ({
    seq, at: at(seq), kind, nodeId: 'claude:s1', sessionKey: 'claude:s1', harness: 'claude',
    folder: 'checkout-api', agentType: 'main', role: 'main', title: 'x', ...over,
  });
  const keys = (s: ReturnType<typeof summarize>) => s.lines.map((l) => l.key.replace('today.summary.', ''));

  it('says nothing happened when there are no events', () => {
    expect(summarize([], null)).toEqual({ events: 0, lines: [] });
  });

  it('names only what the events carry, with counts', () => {
    const s = summarize([
      ev(1, 'task_done'), ev(2, 'task_done'), ev(3, 'task_done', { folder: 'billing' }),
      ev(4, 'needs_you', { reason: 'permission' }), ev(5, 'needs_you', { reason: 'permission' }), ev(6, 'needs_you', { reason: 'question' }),
      ev(7, 'needs_you', { reason: 'error', folder: 'billing' }),
      ev(8, 'permission_closed', { reason: 'allowed' }), ev(9, 'permission_closed', { reason: 'denied' }), ev(10, 'permission_closed', { reason: 'allowed' }),
      ev(11, 'subagent_done'), ev(12, 'session_ended', { folder: 'billing' }),
    ], null);
    expect(s.events).toBe(12);
    expect(keys(s)).toEqual(['done', 'permissions', 'questions', 'errors', 'closed', 'subagents', 'ended']);
    expect(s.lines[0].params.list).toBe('checkout-api ×2, billing');
    expect(s.lines[1].params.n).toBe(2);
    expect(s.lines[4].params.list).toBe('approvati 2, negati 1');
  });

  it('takes who still waits from the tree, not from old events', () => {
    const waiting = tree([session('claude:s1', [node('claude:s1', { state: 'needs_attention' })], { folder: 'checkout-api' }), session('claude:s2', [node('claude:s2')], { folder: 'billing' })]);
    const s = summarize([ev(1, 'needs_you', { reason: 'question' })], waiting);
    expect(s.lines.find((l) => l.key.endsWith('waiting'))?.params.list).toBe('checkout-api');
    // answered since: no longer waiting, the event stays in the count of questions
    const none = summarize([ev(1, 'needs_you', { reason: 'question' })], tree([session('claude:s1', [node('claude:s1')])]));
    expect(keys(none)).toEqual(['questions']);
  });

  it('counts a call with an unknown reason as a call, not as a permission', () => {
    expect(keys(summarize([ev(1, 'needs_you', { reason: 'weird' }), ev(2, 'needs_you')], null))).toEqual(['calls']);
  });

  it('never reports a cost: a task_done cost is already the whole session', () => {
    const s = summarize([ev(1, 'task_done', { costUsd: 0.5 }), ev(2, 'task_done', { costUsd: 0.8 })], null);
    expect(JSON.stringify(s)).not.toMatch(/0\.5|0\.8|\$/);
  });
});

describe('questions (the options the agent offered)', () => {
  const q = (detail: string, kind: 'question' | 'input' | 'permission' = 'question') => ({ kind, title: 'which test style?', detail });

  it('lists the options with the number the tool uses, splitting label and description', () => {
    const v = questionView(q('tabellare — one test per case\nun test per caso\n\n'));
    expect(v?.question).toBe('which test style?');
    expect(v?.options).toEqual([
      { n: 1, label: 'tabellare', description: 'one test per case' },
      { n: 2, label: 'un test per caso', description: '' },
    ]);
    expect(v?.clipped).toBe(false);
  });

  it('is only for a question that has options', () => {
    expect(questionView(null)).toBeNull();
    expect(questionView(q('', 'question'))).toBeNull();
    expect(questionView(q('a\nb', 'input'))).toBeNull(); // a form of several questions
    expect(questionView(q('rm -rf x', 'permission'))).toBeNull();
  });

  it('says when the daemon cut the options', () => {
    expect(questionView(q('a\nb…'))?.clipped).toBe(true);
  });

});
