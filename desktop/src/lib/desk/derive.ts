// Derived state for the UI: pure functions over the contract's types, no
// DOM and no Svelte, so vitest covers them (derive.test.ts). The daemon's
// tree is the only source of state (docs/desk-protocol.md §3); this file
// only orders, counts and formats it.
import { numberLocale } from '$lib/i18n';

import type { Attention, Harness, History, JournalEvent, JournalKind, Node, PendingRun, PermissionRequest, SendBlock, SessionTree, State, Tokens, Tree } from '$contract/desk-api';
import type { Settings } from './transport';

// ---------------------------------------------------------------- clock

/**
 * The daemon's clock as seen from here: server.time when the tree arrived,
 * advanced by this computer's clock since then. Timers and countdowns use
 * it, never the local clock alone.
 */
export interface ServerClock {
  serverMs: number; // Date.parse(tree.server.time)
  localMs: number; // Date.now() when that tree arrived
}

export function clockOf(tree: Tree, localNow: number): ServerClock {
  const s = Date.parse(tree.server.time);
  return { serverMs: Number.isFinite(s) ? s : localNow, localMs: localNow };
}

export function serverNow(clock: ServerClock, localNow: number): number {
  return clock.serverMs + Math.max(0, localNow - clock.localMs);
}

/**
 * How long a node has been running (live: endedAt null) or ran (endedAt
 * set), in ms. Never negative.
 */
export function elapsedMs(node: Pick<Node, 'startedAt' | 'endedAt'>, now: number): number {
  const start = Date.parse(node.startedAt);
  if (!Number.isFinite(start)) return 0;
  const end = node.endedAt ? Date.parse(node.endedAt) : now;
  return Math.max(0, (Number.isFinite(end) ? end : now) - start);
}

/** 42 s · 3 min 05 s · 1 h 12 min */
export function formatDuration(ms: number): string {
  const total = Math.floor(Math.max(0, ms) / 1000);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  if (h > 0) return `${h} h ${String(m).padStart(2, '0')} min`;
  if (m > 0) return `${m} min ${String(s).padStart(2, '0')} s`;
  return `${s} s`;
}

/** Seconds left before a permission request expires (0 once it has). */
export function secondsLeft(p: Pick<PermissionRequest, 'expiresAt'>, now: number): number {
  const end = Date.parse(p.expiresAt);
  if (!Number.isFinite(end)) return 0;
  return Math.max(0, Math.ceil((end - now) / 1000));
}

// ---------------------------------------------------------------- tokens

/**
 * Everything the model read. `input` alone is only what the cache did not
 * cover: with Claude Code a handful of tokens, whatever the session's size.
 */
export function totalInput(t: Tokens): number {
  return t.input + t.cacheWrite + t.cacheRead;
}

/** 950 · 1,6k · 67k · 1,2M */
export function formatTokens(n: number): string {
  const v = Number.isFinite(n) ? Math.max(0, n) : 0;
  const unit = (x: number, u: string) => `${new Intl.NumberFormat(numberLocale(), { maximumFractionDigits: x >= 100 ? 0 : 1 }).format(x)}${u}`;
  if (v >= 1e6) return unit(v / 1e6, 'M');
  if (v >= 1e3) return unit(v / 1e3, 'k');
  return String(Math.round(v));
}

// ---------------------------------------------------------------- order

/**
 * Nodes in display order: the parent first, then each subagent right after
 * its own parent, siblings in launch order (startedAt, then the daemon's
 * order). The daemon already sends them this way; this keeps the UI right if
 * it ever doesn't, and recomputes depth from the parent links. Nodes whose
 * parent is missing hang off the root.
 */
export function orderNodes(nodes: Node[]): Node[] {
  if (nodes.length === 0) return [];
  const ids = new Set(nodes.map((n) => n.id));
  const index = new Map(nodes.map((n, i) => [n.id, i]));
  const root = nodes.find((n) => !n.parentId) ?? nodes[0];
  const children = new Map<string, Node[]>();
  for (const n of nodes) {
    if (n === root) continue;
    const parent = n.parentId && ids.has(n.parentId) && n.parentId !== n.id ? n.parentId : root.id;
    const list = children.get(parent) ?? [];
    list.push(n);
    children.set(parent, list);
  }
  const byStart = (a: Node, b: Node) => {
    const d = Date.parse(a.startedAt) - Date.parse(b.startedAt);
    return Number.isFinite(d) && d !== 0 ? d : index.get(a.id)! - index.get(b.id)!;
  };
  const out: Node[] = [];
  const seen = new Set<string>();
  const walk = (n: Node, depth: number) => {
    if (seen.has(n.id)) return; // a cycle in the links: show each node once
    seen.add(n.id);
    out.push(n.depth === depth ? n : { ...n, depth });
    for (const c of (children.get(n.id) ?? []).sort(byStart)) walk(c, depth + 1);
  };
  walk(root, 0);
  for (const n of nodes) if (!seen.has(n.id)) walk(n, 1); // left over from a cycle
  return out;
}

const RANK: Record<State, number> = { needs_attention: 0, working: 1, completed: 2, idle: 3 };

/** The most urgent state among a session's nodes. */
export function sessionState(s: SessionTree): State {
  let best: State = 'idle';
  for (const n of s.nodes) if (RANK[n.state] < RANK[best]) best = n.state;
  return best;
}

/**
 * Sessions in display order: those that need you first, then the daemon's
 * order (most recently active first). Stable.
 */
export function orderSessions(sessions: SessionTree[]): SessionTree[] {
  return sessions
    .map((s, i) => ({ s, i, wait: sessionState(s) === 'needs_attention' ? 0 : 1 }))
    .sort((a, b) => a.wait - b.wait || a.i - b.i)
    .map(({ s }) => ({ ...s, nodes: orderNodes(s.nodes) }));
}

/**
 * The sessions in the order they were shown (`shown`, session keys), with
 * new ones after them in their own order. Used while the order must not
 * move under the pointer: a click aimed at one card must not land on
 * another that jumped into its place.
 */
export function keepOrder(shown: readonly string[], next: SessionTree[]): SessionTree[] {
  const at = new Map(shown.map((k, i) => [k, i]));
  return next
    .map((s, i) => ({ s, i, at: at.get(s.key) ?? shown.length + i }))
    .sort((a, b) => a.at - b.at)
    .map(({ s }) => s);
}

// ---------------------------------------------------------------- attention

/** Every node that needs you, across sessions. */
export function waitingNodes(tree: Tree | null): Node[] {
  if (!tree) return [];
  return tree.sessions.flatMap((s) => s.nodes.filter((n) => n.state === 'needs_attention'));
}

/**
 * The first node waiting on an explicit question from the agent (`kind: 'question'`), across
 * sessions. A free-text `input` is left out: the idle prompt of a session would open the pill
 * all the time. See Question.svelte for what can be answered from here.
 */
export function pendingQuestion(tree: Tree | null): { node: Node; session: SessionTree } | null {
  const node = waitingNodes(tree).find((n) => n.attention?.kind === 'question');
  return node ? findNode(tree, node.id) : null;
}

/** The open permission request a node can answer from the deck, if any. */
export function permissionFor(tree: Tree | null, node: Node): PermissionRequest | undefined {
  if (!tree) return undefined;
  const id = node.attention?.requestId;
  return tree.permissions.find((p) => p.state === 'open' && (id ? p.id === id : p.nodeId === node.id));
}

/**
 * Who receives text for a node: the session's main agent (its root). A
 * subagent's prompt belongs to the main agent, so text never goes to a
 * subagent node (the daemon answers fallback for those).
 */
export function recipientNode(session: SessionTree, node: Node): Node {
  return (
    session.nodes.find((n) => n.id === session.rootId) ??
    session.nodes.find((n) => n.depth === 0) ??
    node
  );
}

export function findNode(tree: Tree | null, id: string | null): { node: Node; session: SessionTree } | null {
  if (!tree || !id) return null;
  for (const session of tree.sessions) {
    const node = session.nodes.find((n) => n.id === id);
    if (node) return { node, session };
  }
  return null;
}

// ---------------------------------------------------------------- capabilities

/**
 * What the deck can really do with a session (docs/VOICE-PILOT.md): each a
 * separate capability, never inferred from another. Copying or focusing is
 * not sending. Since contract 1.1 the daemon says it (Session.capabilities);
 * an older daemon doesn't, so then this is derived conservatively from what
 * it does say. "unknown" means only trying tells.
 */
export type CapLevel = 'yes' | 'partial' | 'no' | 'unknown';
export type CapName = 'detect' | 'installed' | 'status' | 'read' | 'focus' | 'copy' | 'send';
export interface Capability {
  name: CapName;
  level: CapLevel;
  /** i18n key under caps.note: why it is not a plain yes. */
  note?: string;
  /** Values for the note's placeholders. */
  params?: Record<string, string>;
}

export function capabilities(tree: Pick<Tree, 'server'> | null, s: SessionTree, opts: { nativeFocus: boolean }): Capability[] {
  const hooks = s.harness === 'claude' ? tree?.server.hooksClaude : tree?.server.hooksCodex;
  const anyPreview = s.nodes.some((n) => !!n.lastMessage);
  const c = s.capabilities as SessionTree['capabilities'] | undefined; // absent from a 1.0 daemon
  const seen = s.tracking === 'seen';
  const cloud = s.surface === 'cloud';
  const status: Capability = seen
    ? { name: 'status', level: 'partial', note: 'seen' }
    : cloud && (!c || c.status)
      ? { name: 'status', level: 'partial', note: 'cloud' }
    : hooks !== 'installed'
      ? // hooksClaude/hooksCodex describe the global hooks only: project hooks
        // may still deliver the state, so this is "to check", not "partial".
        { name: 'status', level: 'unknown', note: 'hooks', params: { hooks: hooks ?? 'missing' } }
      : c && !c.status
        ? { name: 'status', level: 'no', note: 'ended' }
        : { name: 'status', level: 'yes' };
  const read: Capability = c?.answer
    ? { name: 'read', level: 'yes' }
    : anyPreview
      ? { name: 'read', level: 'partial', note: 'preview' }
      : { name: 'read', level: 'no', note: 'noAnswer' };
  const focus: Capability = cloud
    ? { name: 'focus', level: 'no', note: 'cloudFocus' }
    : !opts.nativeFocus
    ? { name: 'focus', level: 'no', note: 'focusTodo' }
    : c && !c.focus
      ? { name: 'focus', level: 'no', note: 'noProcess' }
      : s.surface === 'desktop'
        ? { name: 'focus', level: 'partial', note: 'appOnly' }
        : { name: 'focus', level: 'unknown', note: 'focusTry' };
  const send: Capability = cloud
    ? { name: 'send', level: 'no', note: 'cloudSend' }
    : c
    ? c.send
      ? c.sendVia === 'inbox'
        ? { name: 'send', level: 'partial', note: 'inbox' }
        : { name: 'send', level: 'yes' }
      : { name: 'send', level: 'no', note: s.surface === 'desktop' ? 'copyOnly' : s.surface === 'editor' ? 'editorCopy' : 'notYet' }
    : s.surface === 'desktop'
      ? { name: 'send', level: 'no', note: 'copyOnly' }
      : s.surface === 'editor'
      ? { name: 'send', level: 'no', note: 'editorCopy' }
      : { name: 'send', level: 'unknown', note: 'sendTry' };
  return [{ name: 'detect', level: 'yes' }, status, read, focus, { name: 'copy', level: 'yes' }, send];
}

/**
 * What the deck can do with a tool before any session of it exists (contract 1.4):
 * for the settings and the first start. Built only from what the daemon says
 * (`server.agents`, the hooks) and from what this app can do itself. It never says
 * «yes» for Codex: no real Codex has been tried yet (docs/PRODUCT.md), so what would
 * be a yes is «da verificare». A tool the daemon did not find is «non trovato», not
 * «non installato»: it may be somewhere the daemon does not look.
 */
export function agentCapabilities(
  tree: Pick<Tree, 'server'> | null,
  harness: Harness,
  opts: { nativeFocus: boolean },
): Capability[] {
  const agents = tree?.server.agents as Tree['server']['agents'] | undefined; // absent from a daemon older than 1.4
  const info = agents?.find((a) => a.harness === harness);
  const hooks = harness === 'claude' ? tree?.server.hooksClaude : tree?.server.hooksCodex;
  const installed: Capability = !info
    ? { name: 'installed', level: 'unknown', note: 'noInfo' }
    : info.found
      ? { name: 'installed', level: 'yes' }
      : { name: 'installed', level: 'no', note: 'notFound' };
  const copy: Capability = { name: 'copy', level: 'yes' };
  if (info && !info.found) {
    const none = (name: CapName): Capability => ({ name, level: 'no', note: 'needsTool' });
    return [installed, none('status'), none('read'), none('focus'), copy, none('send')];
  }
  // A plain «yes» for Codex becomes «da verificare».
  const gate = (c: Capability): Capability =>
    harness === 'codex' && c.level === 'yes' ? { name: c.name, level: 'unknown', note: 'codexUnverified' } : c;
  const viaHooks = (name: CapName, ok: Capability): Capability =>
    hooks === 'installed' ? gate(ok) : { name, level: 'unknown', note: 'hooks', params: { hooks: hooks ?? 'missing' } };
  const focus: Capability = opts.nativeFocus
    ? { name: 'focus', level: 'unknown', note: 'focusTry' }
    : { name: 'focus', level: 'no', note: 'focusTodo' };
  const send: Capability =
    harness === 'codex'
      ? { name: 'send', level: 'unknown', note: 'codexUnverified' }
      : { name: 'send', level: 'partial', note: 'runOnly' };
  return [
    installed,
    viaHooks('status', { name: 'status', level: 'yes' }),
    viaHooks('read', { name: 'read', level: 'yes', note: 'afterTurn' }),
    focus,
    copy,
    send,
  ];
}

// ---------------------------------------------------------------- why not send

/** Why a session can't be sent to, and the commands that would change it. */
export interface SendHelp {
  key: Exclude<SendBlock, 'ended'> | 'desktop' | 'editor' | 'not_run_other' | 'inbox';
  /** Reopens this conversation in a terminal the deck can type into. */
  resume?: string;
  /** Once, so that claude typed by hand is sendable from then on. */
  install?: string;
}

/** A word for the person's shell: single quotes on zsh, bash and PowerShell. */
function shellQuote(s: string, windows: boolean): string {
  // A backslash is part of a path on Windows and an escape in zsh.
  if ((windows ? /^[A-Za-z0-9_./:\\-]+$/ : /^[A-Za-z0-9_./:-]+$/).test(s)) return s;
  return windows ? `'${s.replace(/'/g, "''")}'` : `'${s.replace(/'/g, `'\\''`)}'`;
}

/**
 * The note next to «Invia» when the daemon says it can't send (contract 1.7). null: it can,
 * the session is over (its own notice says so), or the daemon is older and doesn't say.
 * The commands name the daemon's own agentctl: it is often not on the PATH. A folder name is
 * quoted, and a value with control characters gives no command: it is pasted into a terminal.
 */
export function sendHelp(tree: Pick<Tree, 'server'> | null, s: SessionTree): SendHelp | null {
  const caps = s.capabilities as SessionTree['capabilities'] | undefined; // absent from a 1.0 daemon
  const block = caps?.sendBlock;
  // It can be sent to, through its inbox: say what that does not do.
  if (caps?.send && caps.sendVia === 'inbox') return { key: 'inbox' };
  if (!caps || !block || caps.send || block === 'ended') return null;
  if (block !== 'not_run') return { key: block };
  if (s.surface === 'desktop') return { key: 'desktop' };
  // The editor's plugin started Claude: there is no terminal to leave and reopen.
  if (s.surface === 'editor') return { key: 'editor' };
  if (s.harness !== 'claude') return { key: 'not_run_other' };
  const path = tree?.server.agentctl || 'agentctl';
  const windows = /\.exe$/i.test(path) || /^[A-Za-z]:\\/.test(s.cwd);
  const id = s.key.slice(s.key.indexOf(':') + 1);
  // eslint-disable-next-line no-control-regex
  const clean = (v: string) => !/[\x00-\x1f\x7f]/.test(v);
  if (!clean(path) || !clean(s.cwd) || !s.cwd || !/^[A-Za-z0-9_-]+$/.test(id)) return { key: 'not_run_other' };
  const ctl = shellQuote(path, windows);
  const call = windows && ctl.startsWith("'") ? `& ${ctl}` : ctl;
  return {
    key: 'not_run',
    resume: `cd ${shellQuote(s.cwd, windows)}${windows ? ';' : ' &&'} ${call} run claude --resume ${id}`,
    // PowerShell has no install command: docs/desk-protocol.md gives the function to add.
    ...(windows ? {} : { install: `${ctl} install-shell` }),
  };
}

// ---------------------------------------------------------------- silent runs

/**
 * How long a run may be silent before the app says so. Between the start
 * of `agentctl run` and the session's first hook go a second or two; more
 * than this and the tool probably waits for an answer in its terminal
 * (a first start in a new folder asks about theme and trust).
 * docs/desk-protocol.md, «Sessione avviata ma muta».
 */
export const SILENT_AFTER_MS = 8000;

/** The runs that started, have not reported and have been quiet for SILENT_AFTER_MS. */
export function silentRuns(tree: Tree | null, now: number): PendingRun[] {
  return (tree?.pendingRuns ?? []).filter((r) => {
    const since = Date.parse(r.since);
    return Number.isFinite(since) && now - since >= SILENT_AFTER_MS;
  });
}

/**
 * What the first start asks of the person, if anything (milestone 0.3, step 4). Only what the
 * daemon says and what the app's own settings say: no screen is read, nothing is installed
 * here. `done` is the person's «non ora»; it hides every step but the update of hooks an older
 * Nidō installed (`outdated`), which has its own «non ora», `updateDone`.
 *
 * - `demo`: the app runs on the fake daemon, which is how it starts: the sessions are invented.
 * - `noAgents`: a real daemon, but neither Claude Code nor Codex found.
 * - `hooks`: a tool was found and its global hooks are not there. `untrusted` (Codex wants a
 *   trust the person gives in Codex) is not something the app can install, so it is not asked.
 *   A tool that already has a session tracked by hooks is not asked either: its hooks work,
 *   maybe from a project. `outdated` hooks are the global ones, so they are asked all the same.
 */
export type FirstRunStep =
  | { kind: 'demo' }
  | { kind: 'noAgents' }
  | { kind: 'hooks'; tools: Harness[] };

export function firstRunStep(
  tree: Tree | null,
  settings: Pick<Settings, 'daemonMode'> | null,
  done: boolean,
  updateDone = false,
): FirstRunStep | null {
  if (settings?.daemonMode === 'mock') return done ? null : { kind: 'demo' };
  const agents = tree?.server.agents as Tree['server']['agents'] | undefined; // absent from a daemon older than 1.4
  if (!tree || !agents) return null;
  const found = agents.filter((a) => a.found).map((a) => a.harness);
  if (!found.length) return done ? null : { kind: 'noAgents' };
  const tools = found.filter((h) => {
    const hooks = h === 'claude' ? tree.server.hooksClaude : tree.server.hooksCodex;
    if (hooks === 'installed' || hooks === 'untrusted') return false;
    if (hooks === 'outdated') return !updateDone;
    return !done && !tree.sessions.some((s) => s.harness === h && s.tracking === 'hooks');
  });
  return tools.length ? { kind: 'hooks', tools } : null;
}

/**
 * The diff of `install-hooks` for the screen: the daemon's text with the hook token hidden.
 * The diff carries the real `X-Desk-Token` of the hook entries; it must not be shown, copied
 * into a screenshot or logged by the UI.
 */
export function maskHookToken(diff: string): string {
  return diff.replace(/("X-Desk-Token"\s*:\s*")[^"]*(")/g, '$1…$2');
}

// ------------------------------------------------------- new session (the + button)

/** Why the + cannot open a session now (it never opens one in the demo or in a browser). */
export type NewSessionBlock = 'demo' | 'browser';

export function newSessionBlock(settings: Pick<Settings, 'daemonMode'> | null, kind: 'tauri' | 'browser'): NewSessionBlock | null {
  if (kind !== 'tauri') return 'browser';
  return settings?.daemonMode === 'mock' ? 'demo' : null;
}

export interface NewSessionAgent {
  harness: Harness;
  enabled: boolean;
  /** Why it is off: the daemon did not find it (not «not installed»). */
  reason?: 'notFound';
  /** Codex: nothing real has been tried with it yet (docs/PRODUCT.md). */
  unverified: boolean;
}

/** The tools the + offers, from `server.agents`. A daemon older than 1.4 says nothing: both stay on. */
export function newSessionAgents(tree: Pick<Tree, 'server'> | null): NewSessionAgent[] {
  const agents = tree?.server.agents as Tree['server']['agents'] | undefined;
  return (['claude', 'codex'] as const).map((harness) => {
    const found = agents?.find((a) => a.harness === harness)?.found;
    return found === false
      ? { harness, enabled: false, reason: 'notFound' as const, unverified: harness === 'codex' }
      : { harness, enabled: true, unverified: harness === 'codex' };
  });
}

export interface RecentFolder {
  cwd: string;
  folder: string;
}

/** Folders the deck has seen sessions or runs in, the most recent first: the quick choices of the +. */
export function recentFolders(tree: Pick<Tree, 'sessions' | 'pendingRuns'> | null, max = 6): RecentFolder[] {
  if (!tree) return [];
  const seen = new Map<string, { folder: string; at: number }>();
  const add = (cwd: string, folder: string, at: string) => {
    if (!cwd || /[\r\n\0]/.test(cwd)) return;
    const ms = Date.parse(at);
    const prev = seen.get(cwd);
    const when = Number.isFinite(ms) ? ms : 0;
    if (!prev || when > prev.at) seen.set(cwd, { folder: folder || cwd, at: when });
  };
  for (const s of tree.sessions) add(s.cwd, s.folder, s.lastActive);
  for (const r of tree.pendingRuns ?? []) add(r.cwd, r.folder, r.since);
  return [...seen.entries()]
    .sort((a, b) => b[1].at - a[1].at)
    .slice(0, max)
    .map(([cwd, v]) => ({ cwd, folder: v.folder }));
}

// ------------------------------------------------------- "Oggi" (the daemon's history)

/** The kinds the panel can filter by, in the order it lists them (the contract's JournalKind). */
export const HISTORY_KINDS: readonly JournalKind[] = [
  'needs_you', 'permission_closed', 'attention_cleared', 'task_done', 'subagent_started', 'subagent_done', 'session_ended',
];

/** HH:MM on this computer's clock; empty for a time that does not parse. */
export function timeOfDay(iso: string): string {
  const ms = Date.parse(iso);
  if (!Number.isFinite(ms)) return '';
  const d = new Date(ms);
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
}

export interface HistoryRow {
  seq: number;
  time: string; // HH:MM
  /** i18n key of what happened (today.event.*). */
  label: string;
  /** The project: its folder, else the session key. */
  project: string;
  /** What the event says about it: title, then detail when it adds something. */
  text: string;
  /** A question's options, numbered as in the tool's dialog. Their detail is then not in `text`. */
  options: QuestionOption[];
  nodeId: string;
  sessionKey: string;
}

function eventLabel(e: JournalEvent): string {
  if (e.kind === 'needs_you') {
    return ['permission', 'question', 'input', 'error'].includes(e.reason ?? '') ? `today.event.needs_you.${e.reason}` : 'today.event.needs_you.other';
  }
  if (e.kind === 'permission_closed') {
    return ['allowed', 'denied', 'expired', 'answered_elsewhere'].includes(e.reason ?? '') ? `today.event.permission_closed.${e.reason}` : 'today.event.permission_closed.other';
  }
  return `today.event.${e.kind}`;
}

/** The rows of the panel, the newest first. Only what the events carry: nothing is added or guessed. */
export function historyRows(h: Pick<History, 'events'> | null): HistoryRow[] {
  if (!h) return [];
  return [...h.events]
    .sort((a, b) => b.seq - a.seq)
    .map((e) => {
      const title = (e.title ?? '').trim();
      const detail = (e.detail ?? '').trim();
      const options = e.kind === 'needs_you'
        ? questionView({ kind: e.reason === 'question' ? 'question' : 'input', title, detail })?.options ?? []
        : [];
      return {
        seq: e.seq,
        time: timeOfDay(e.at),
        label: eventLabel(e),
        project: e.folder || e.sessionKey,
        text: !options.length && detail && detail !== title ? (title ? `${title} · ${detail}` : detail) : title,
        options,
        nodeId: e.nodeId,
        sessionKey: e.sessionKey,
      };
    });
}

export interface HistorySessionOption {
  key: string;
  label: string;
}

/** The sessions the panel can filter by: those in the tree now and those the loaded events mention. */
export function historySessionOptions(tree: Pick<Tree, 'sessions'> | null, h: Pick<History, 'events'> | null, selected = ''): HistorySessionOption[] {
  const seen = new Map<string, string>();
  for (const s of tree?.sessions ?? []) seen.set(s.key, s.folder || s.key);
  for (const e of h?.events ?? []) if (!seen.has(e.sessionKey)) seen.set(e.sessionKey, e.folder || e.sessionKey);
  if (selected && !seen.has(selected)) seen.set(selected, selected);
  return [...seen.entries()].map(([key, label]) => ({ key, label })).sort((a, b) => a.label.localeCompare(b.label) || a.key.localeCompare(b.key));
}

export interface HistoryNote {
  /** "since": from the moment the daemon started; "dropped": and older events were dropped too. */
  kind: 'since' | 'dropped';
  /** HH:MM of the daemon's start. */
  since: string;
}

/**
 * What the panel must say about its own reach: the history is the daemon's memory, from its
 * start (nothing is written to disk), and when the ring filled up the oldest events are gone.
 */
export function historyNote(h: Pick<History, 'startedAt' | 'complete'> | null): HistoryNote | null {
  if (!h) return null;
  const since = timeOfDay(h.startedAt);
  return { kind: h.complete ? 'since' : 'dropped', since };
}

// ------------------------------------------------------- "Cosa è successo mentre ero via?"

/**
 * The summary as one text to read aloud, on request: exactly the lines on screen
 * (or the "nothing happened" sentence), no more. `say` turns a line into words.
 */
/** The longest text the core reads (voice_read_text, characters). Longer: the button is off, with the reason. */
export const SPEECH_MAX = 4000;

export function summarySpeech(summary: Pick<Summary, 'events' | 'lines'>, say: (l: SummaryLine) => string, nothing: string, dropped?: string): string {
  const parts = summary.lines.map((l) => say(l).replace(/[.\s]+$/, ''));
  if (summary.events === 0 && !parts.length) parts.push(nothing.replace(/[.\s]+$/, ''));
  if (dropped) parts.push(dropped.replace(/[.\s]+$/, ''));
  return parts.map((p) => `${p}.`).join(' ');
}

/** One line of the summary: an i18n key (today.summary.*) and its values. Built by rules, from events only. */
export interface SummaryLine {
  key: string;
  params: Record<string, string | number>;
}

export interface Summary {
  /** The events it was built from. 0: nothing happened in the period. */
  events: number;
  lines: SummaryLine[];
}

const projectOf = (e: Pick<JournalEvent, 'folder' | 'sessionKey'>) => e.folder || e.sessionKey;

/** "checkout-api ×2, billing": names in the order they first appear, with a count when more than one. */
function nameList(names: readonly string[]): string {
  const counts = new Map<string, number>();
  for (const n of names) counts.set(n, (counts.get(n) ?? 0) + 1);
  return [...counts.entries()].map(([n, c]) => (c > 1 ? `${n} ×${c}` : n)).join(', ');
}

/**
 * What happened in the events, said plainly (decision D-C: rules, no model, nothing leaves the
 * computer). It names only what the events carry. The sessions that still wait for the person
 * come from the tree as it is now, not from the events: an old question may be long answered.
 * No cost: a `task_done` cost is the whole session's so far, so adding them would count twice.
 */
export function summarize(events: readonly JournalEvent[], tree: Pick<Tree, 'sessions'> | null): Summary {
  const sorted = [...events].sort((a, b) => a.seq - b.seq);
  const lines: SummaryLine[] = [];
  const line = (key: string, params: SummaryLine['params']) => lines.push({ key: `today.summary.${key}`, params });

  const done = sorted.filter((e) => e.kind === 'task_done').map(projectOf);
  if (done.length) line('done', { list: nameList(done) });

  const called = sorted.filter((e) => e.kind === 'needs_you');
  const count = (reason: string) => called.filter((e) => e.reason === reason).length;
  const asked: Array<[string, number]> = [['permission', count('permission')], ['question', count('question')], ['input', count('input')]];
  for (const [reason, n] of asked) if (n) line(reason === 'permission' ? 'permissions' : reason === 'question' ? 'questions' : 'inputs', { n });
  const errors = called.filter((e) => e.reason === 'error').map(projectOf);
  if (errors.length) line('errors', { list: nameList(errors) });
  const other = called.filter((e) => !['permission', 'question', 'input', 'error'].includes(e.reason ?? '')).length;
  if (other) line('calls', { n: other });

  const closed = sorted.filter((e) => e.kind === 'permission_closed');
  const parts: string[] = [];
  for (const [reason, word] of [['allowed', 'approvati'], ['denied', 'negati'], ['expired', 'scaduti'], ['answered_elsewhere', 'risolti nello strumento']] as const) {
    const n = closed.filter((e) => e.reason === reason).length;
    if (n) parts.push(`${word} ${n}`);
  }
  if (parts.length) line('closed', { list: parts.join(', ') });

  const subs = sorted.filter((e) => e.kind === 'subagent_done').length;
  if (subs) line('subagents', { n: subs });
  const ended = sorted.filter((e) => e.kind === 'session_ended').map(projectOf);
  if (ended.length) line('ended', { list: nameList(ended) });

  const waiting = (tree?.sessions ?? []).flatMap((s) => s.nodes.filter((n) => n.state === 'needs_attention').map(() => s.folder || s.key));
  if (waiting.length) line('waiting', { list: nameList(waiting) });

  return { events: sorted.length, lines };
}

// ------------------------------------------------------- questions (milestone 0.4, step 6)

export interface QuestionOption {
  /** The number the tool's own dialog uses for it (the order the daemon sent). */
  n: number;
  label: string;
  description: string;
}

export interface QuestionView {
  question: string;
  options: QuestionOption[];
  /** The daemon clips the options at 2000 characters: the last one may be cut. */
  clipped: boolean;
}

/**
 * A question the agent asked with a list of options, from the node's `attention` (contract: kind
 * "question", `title` the question, `detail` one option per line as "label — description"). Null
 * for anything else: a permission, a free-text input, a form of several questions (the daemon sends
 * those as "input" with no options), or a question with no options.
 */
export function questionView(a: Pick<Attention, 'kind' | 'title' | 'detail'> | null | undefined): QuestionView | null {
  if (!a || a.kind !== 'question') return null;
  const lines = (a.detail ?? '').split('\n').map((l) => l.trim()).filter(Boolean);
  if (!lines.length) return null;
  const options = lines.map((l, i) => {
    const cut = l.indexOf(' — ');
    return cut < 0 ? { n: i + 1, label: l, description: '' } : { n: i + 1, label: l.slice(0, cut).trim(), description: l.slice(cut + 3).trim() };
  });
  return { question: a.title, options, clipped: (a.detail ?? '').trimEnd().endsWith('…') };
}
