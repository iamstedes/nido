// The UI's state: the last tree from the daemon plus what only the UI knows
// (selection, view, who is speaking). Per the contract, what to show comes
// only from "tree"; journal and permission events only feed transient UI
// (the outcome of a closed request, the "speaking" animation).

import type { ChoiceResult, Decision, Harness, History, JournalEvent, Node, PermissionRequest, Tree } from '$contract/desk-api';
import { FakeVoice } from '$lib/voice/fake-voice';
import { recipientLabel } from '$lib/voice/recipient';
import { markTwins } from './pill';
import { meet } from '$lib/pixel/flock.svelte';
import {
  DEFAULT_PTT, type ListeningEvent, type ReadbackEvent, type SentEvent, type SpeakingEvent, type VoiceApi, type VoiceDraft, type VoiceStatus,
} from '$lib/voice/voice';
import { keepRead, unreadError, type ReadErrors } from './closed';
import { finishChanges, type Before } from './finish';
import { clockOf, findNode, keepOrder, orderSessions, recipientNode, permissionFor, serverNow, waitingNodes, type ServerClock, silentRuns, firstRunStep, newSessionBlock, type FirstRunStep } from './derive';
import type { ConnectionStatus, DeskTransport, HistoryFilter, HooksChange, Settings, SidecarStatus, ViewMode } from './transport';
import { DeskError } from './transport';
import { t } from '$lib/i18n';
import { mayNotify, NOTICE_FRESH_MS, noticeFor } from './notices';
import { QueuedMessages, type QueuedMessage, type QueueOutcome } from './queued';
import { Handoffs } from './handoffs.svelte';
import { ArrivalGuard } from './open-guard';
import type { HandoffOrigin } from './handoff';
import { Tour } from './tour.svelte';
import { Trial } from './trial.svelte';

const JOURNAL_KEEP = 50;
/** How long after a system notification the window's focus opens its node. */
const NOTICE_OPEN_MS = 120_000;
/** A press this close to the focus, before or after, is what gave it: the two arrive in either order. */
export const FOCUS_PRESS_MS = 200;
/** How long a needs_you waits for a tree that shows it before it is dropped. */
const NOTICE_CONFIRM_MS = 2000;
/** How long after a send the core's "draft gone" still refers to the sent text. */
const SENT_GRACE_MS = 1000;
const CLOSED_KEEP_MS = 8000;
/** A stretch with the window out of focus counts as "away" from this long. */
const AWAY_MIN_MS = 60_000;

/**
 * The person's answer to the question a node asks: being written, on its way or sent. It lives in
 * the store, not in the panel, so the text survives the panel closing and the question changing or
 * going away, and one click never sends twice.
 */
export interface QuestionReply {
  /** The question and its option list as the person saw them. */
  question: string;
  detail: string;
  /** Their own words, "" when they only picked options. */
  text: string;
  status: 'writing' | 'sending' | 'sent';
  /** Why the last try was not sent. */
  error?: string;
}

export interface Draft {
  /** null: dictated without a recipient the voice layer could tell. */
  nodeId: string | null;
  /** The recipient as shown when the draft was written. */
  target: string;
  text: string;
  /** The recipient is gone or not unique: the user picks one again before sending. */
  needsTarget?: boolean;
  /** It came from dictation: the user still has to check it and send it. */
  dictated?: boolean;
  /** Answers of other sessions reported inside it («Passaggio di consegne»). */
  handoffs?: HandoffOrigin[];
}

/** What happened to an explicit send. Only 'sent' means the session got it. */
export type SendOutcome =
  | { kind: 'sent'; target: string }
  | { kind: 'copied' }
  | { kind: 'unconfirmed' }
  | { kind: 'copyFailed'; error: string }
  | { kind: 'needsTarget' }
  | { kind: 'failed'; error: string };

const errText = (e: unknown) => (e instanceof DeskError ? e.message : e instanceof Error ? e.message : String(e));

const FIRST_RUN_KEY = 'nido.firstRun.done';
/** How long the pill waits for the other daemon before it stops saying it is starting. */
const SWITCH_MAX_MS = 15_000;
/** «Non ora» to updating the hooks of an older Nidō. */
const HOOKS_UPDATE_KEY = 'nido.hooksUpdate.done';
function readDone(key: string): boolean {
  try {
    return globalThis.localStorage?.getItem(key) === '1';
  } catch {
    return false;
  }
}

export class DeskStore {
  tree = $state<Tree | null>(null);
  clock = $state<ServerClock | null>(null);
  /** This computer's clock, ticking every half second: timers re-render from it. */
  localNow = $state(Date.now());
  connection = $state<ConnectionStatus>({ state: 'connecting' });
  sidecar = $state<SidecarStatus | null>(null);
  view = $state<ViewMode>('expanded');
  // Notification navigation briefly reveals the inspector without changing view.
  collapsePill = $state(0);
  /** The last click on the tray's icon, for the pill: a new object each time. */
  panelClick = $state.raw<{ openOnly: boolean } | null>(null);
  pillNoticeUntil = $state(0);
  #selected = $state<string | null>(null);
  /** The selected node. The voice layer is told (voice_select): the global shortcut works on it. */
  get selected(): string | null {
    return this.#selected;
  }
  set selected(id: string | null) {
    if (id === this.#selected) return;
    this.pillNoticeUntil = 0;
    this.#selected = id;
    if (id && this.choose.includes(id)) this.choose = [];
    this.tell(() => this.voice.select(id));
  }
  settingsOpen = $state(false);
  /** The + panel: choose a folder and a tool, open a terminal. */
  newSessionOpen = $state(false);
  /** The system's folder window is open for the + panel: the pill stays as it is until it closes. */
  choosingFolder = $state(false);
  /** The "Oggi" panel: what happened since the daemon started (its memory; nothing on disk). */
  todayOpen = $state(false);
  /** The last answer of GET /desk/v1/history: null until the first one. */
  history = $state<History | null>(null);
  historyBusy = $state(false);
  historyError = $state('');
  #historyAsk = 0;
  /**
   * The summary "Cosa è successo mentre ero via?" asks its own events (an unfiltered list), so the
   * panel's filters never change it.
   */
  summaryData = $state<History | null>(null);
  summaryError = $state('');
  #summaryAsk = 0;
  /** When this computer's window last lost the focus (null while it has it). */
  #leftAt: number | null = null;
  /** The start of the last stretch away (≥ AWAY_MIN_MS): where the summary starts. Null: not away yet. */
  awaySince = $state<number | null>(null);
  settings = $state<Settings | null>(null);
  /** Node ids the voice layer is speaking for. */
  speaking = $state<Record<string, true>>({});
  /** The voice is saying something about the whole project (voice://speaking with no node). */
  speakingProject = $state(false);
  /** voice://status: null until the voice layer answers. */
  voiceStatus = $state<VoiceStatus | null>(null);
  /** The push-to-talk shortcut the voice layer uses. */
  ptt = $state(DEFAULT_PTT);
  /** The last voice://listening: start (listening), end, or error with its message. */
  listening = $state<ListeningEvent | null>(null);
  /** The last voice://readback. */
  readback = $state<ReadbackEvent | null>(null);
  /** The pointer or the keyboard focus is on the list: its order holds still. */
  holdOrder = $state(false);
  /** The session keys in the order last shown (not reactive: only read to keep it). */
  private shownOrder: string[] = [];
  /** The platform brings windows forward itself (from the transport, after start). */
  nativeFocus = $state(false);
  /** This Mac has a Touch Bar (from the transport, after start). */
  touchBar = $state(false);
  /** The node of the last system notification, opened when the window gets the focus soon after. */
  private noticeFor: { nodeId: string; at: number } | null = null;
  /** When the pointer last pressed inside Nidō. */
  #pressedAt = -Infinity;
  #focusTimer: ReturnType<typeof setTimeout> | undefined;
  /** Journal events already considered for a notification (seq@at: a replay repeats both, a restarted daemon does not). */
  private notifiedKeys = new Set<string>();
  /** needs_you events waiting for a tree that shows them (notifyFor). */
  private pendingNotices = new Map<string, JournalEvent>();
  /** An explicit send is on its way. */
  sending = $state(false);
  /** The text of the send in progress (or just done): voiceDraft(null) only clears that one. */
  private sentText: string | null = null;
  /** voice://choose: sessions that match what was asked, to pick one. */
  choose = $state<string[]>([]);
  /** What happened to a send said aloud (voice://sent), as text for the voice line. */
  voiceNote = $state<{ text: string; ok: boolean } | null>(null);
  /** Requests that closed recently, by id: their outcome shows for a few seconds. */
  closed = $state<Record<string, PermissionRequest>>({});
  journal = $state<JournalEvent[]>([]);
  /** Goes up when a session gives its final answer: the pill lights up once (finish.ts). */
  finishes = $state(0);
  /** The main agents that have finished and that the person has not opened since. */
  unopened = $state<string[]>([]);
  #before: Before = new Map();
  /** Errors the person has read here, until their session leaves (closed.ts). */
  readErrors = $state.raw<ReadErrors>({});
  /**
   * The message being written, with the recipient it was written for. It
   * lives here, not in the inspector, so it survives the node disappearing
   * from the tree (docs/VOICE-PILOT.md: keep the draft, ask for a new
   * recipient) and never moves to another node by itself.
   */
  draft = $state<Draft | null>(null);
  /** Answers to agents' questions, by node id (QuestionReply). */
  replies = $state<Record<string, QuestionReply>>({});
  /** «Passaggio di consegne»: answers on their way to another session's draft. */
  handoffs = new Handoffs(this);
  /** «Prova guidata»: it only watches (trial.svelte.ts). */
  trial = new Trial(this, async () => (this.transport.kind === 'tauri' ? (await import('@tauri-apps/api/app')).getVersion() : ''));
  /** The short tour offered at the end of the first start (tour.svelte.ts). */
  tour = new Tour(this);

  /** Messages kept until their session finishes its turn (queued.ts), and those that came back. Memory only. */
  queued = $state.raw<QueuedMessage[]>([]);
  #later = new QueuedMessages({
    readTree: () => this.transport.tree(),
    sendText: (id, req) => this.transport.sendText(id, req),
    changed: (list) => (this.queued = list),
    sent: (m) => (this.voiceNote = { text: t('queued.sent', { target: m.target }), ok: true }),
    returned: () => {
      if (this.view === 'pill') this.pillNoticeUntil = Date.now() + 6000;
    },
  });

  /** The last draft the core gave, as it was: a new dictation may replace it, never one the person worked on. */
  #heard: string | null = null;
  /** What each node asks, and the guard of its arrival. Not reactive: read at the click. */
  #asks = new Map<string, { key: string; guard: ArrivalGuard | null }>();

  private timer: ReturnType<typeof setInterval> | null = null;
  /** Voice commands run one after the other: an edit always lands before the send that follows it. */
  private queue: Promise<unknown> = Promise.resolve();
  public voice: VoiceApi;

  constructor(
    public transport: DeskTransport,
    voice?: VoiceApi,
    /** Copies a draft when it can't be sent (clipboard fallback). */
    private copy: (text: string) => Promise<void> = (text) => transport.copy(text),
  ) {
    this.voice = voice ?? new FakeVoice({ sendText: (id, req) => transport.sendText(id, req) });
  }

  private enqueue<T>(fn: () => Promise<T>): Promise<T> {
    const p = this.queue.then(fn, fn);
    this.queue = p.catch(() => {});
    return p;
  }

  private tell(fn: () => Promise<unknown>): void {
    void this.enqueue(fn).catch(() => {});
  }

  get serverNow(): number {
    return this.clock ? serverNow(this.clock, this.localNow) : this.localNow;
  }

  /**
   * The sessions as shown. The order holds still while the pointer or the
   * keyboard focus is on the list (holdOrder) and while a permission is
   * open, so Approva/Nega never move under the pointer (B8 in README.md).
   */
  get sessions() {
    if (!this.tree) return [];
    const next = orderSessions(this.tree.sessions);
    const hold = this.holdOrder || this.tree.permissions.some((p) => p.state === 'open');
    const out = hold && this.shownOrder.length ? keepOrder(this.shownOrder, next) : next;
    this.shownOrder = out.map((s) => s.key);
    return out;
  }

  /** Runs that started and have not reported for a while: the tool may wait for an answer in its terminal. */
  get silentRuns() {
    return silentRuns(this.tree, this.serverNow);
  }

  /** The person closed the first-start card («non ora», «resta in demo»): it does not come back. */
  firstRunDone = $state(readDone(FIRST_RUN_KEY));
  hooksUpdateDone = $state(readDone(HOOKS_UPDATE_KEY));
  /** The person closed the card: what the last install did is not shown any more. */
  #resultsClosed = $state(readDone(FIRST_RUN_KEY));
  /** The first start asked for the card in the pill, and the person has not closed it. */
  #firstRunOpen = $state(false);
  /** Between two daemons: since when the pill says it is starting (0: it is not). */
  #switchingSince = $state(0);
  /** The old daemon is gone: the next tree is the new one's. */
  #switchDropped = false;
  #switchDone = false;
  /** The step the person chose from. */
  #switchedFrom: FirstRunStep | null = null;
  /** The person chose their agents on the card: if the new daemon needs nothing more, the first start ends there. */
  #joining = false;

  /** What each tool's install did, kept so the card can say it after the hooks show as installed. */
  hooksResults = $state<Partial<Record<Harness, HooksChange>>>({});

  /** What the first start asks now, or null (derive.firstRunStep). */
  get firstRun() {
    return firstRunStep(this.tree, this.settings, this.firstRunDone, this.hooksUpdateDone);
  }

  /**
   * What the first-start card shows: the step, or, once the hooks are in, the result of the
   * install until the person closes it (the step itself is gone by then).
   */
  get welcome(): FirstRunStep | null {
    const step = this.firstRun;
    if (step) return step.kind === 'hooks' ? { kind: 'hooks', tools: this.#withResults(step.tools) } : step;
    if (this.#resultsClosed) return null;
    const done = Object.keys(this.hooksResults) as Harness[];
    return done.length ? { kind: 'hooks', tools: done } : null;
  }

  /**
   * What the pill opens on at the first start, in its quick panel. While the other daemon
   * starts («starting») the card stays as it was, so the pill doesn't shrink and grow again. Hooks to update can wait:
   * the pill stays closed, and the full panel shows the card when the person opens it.
   */
  get greeting(): { step: FirstRunStep; starting: boolean } | null {
    if (!this.#firstRunOpen) return null;
    // The tree is still the old daemon's: it says nothing about the next step.
    if (this.#switchingSince) return this.localNow - this.#switchingSince < SWITCH_MAX_MS && this.#switchedFrom ? { step: this.#switchedFrom, starting: true } : null;
    const step = this.welcome;
    if (!step) return null;
    return step.kind === 'hooks' && step.tools.length === this.hooksToUpdate.length ? null : { step, starting: false };
  }

  /** Every tool on the card has its hooks, and nothing is left for the person to read and do. */
  get firstRunFinished(): boolean {
    const step = this.welcome;
    return step?.kind === 'hooks' && step.tools.every((h) => this.hooksResults[h] && !this.hooksResults[h]?.note);
  }

  /** The tools on the card whose hooks are an older Nidō's, to replace. */
  get hooksToUpdate(): Harness[] {
    const step = this.firstRun;
    const server = this.tree?.server;
    if (step?.kind !== 'hooks' || !server) return [];
    return step.tools.filter((h) => (h === 'claude' ? server.hooksClaude : server.hooksCodex) === 'outdated');
  }

  #withResults(tools: Harness[]): Harness[] {
    const done = (Object.keys(this.hooksResults) as Harness[]).filter((h) => !tools.includes(h));
    return [...tools, ...done];
  }

  /** Writes the hooks of one tool: the card calls it after the person confirmed. */
  async installHooks(tool: Harness): Promise<HooksChange> {
    this.#resultsClosed = false;
    const change = await this.transport.installHooks(tool, false);
    this.hooksResults = { ...this.hooksResults, [tool]: change };
    return change;
  }

  dismissFirstRun(): void {
    // «Non ora» to an update, not closing the card after it was done.
    const updating = this.hooksToUpdate.some((h) => !this.hooksResults[h]);
    const finished = !this.firstRunDone && (this.firstRun?.kind === 'demo' || Object.keys(this.hooksResults).length > 0);
    this.firstRunDone = true;
    this.#resultsClosed = true;
    if (updating) this.hooksUpdateDone = true;
    try {
      if (updating) globalThis.localStorage?.setItem(HOOKS_UPDATE_KEY, '1');
      globalThis.localStorage?.setItem(FIRST_RUN_KEY, '1');
    } catch {
      /* no storage: it comes back at the next start */
    }
    this.#firstRunOpen = false;
    if (finished) this.tour.offer();
  }

  /** The first start needs the person: the pill opens on the card. Only inside the app. */
  openFirstRun(): void {
    const step = this.firstRun;
    if (this.#firstRunOpen || !step || this.transport.kind !== 'tauri') return;
    if (step.kind === 'hooks' && step.tools.length === this.hooksToUpdate.length) return;
    this.#firstRunOpen = true;
  }

  /** Leaves the demo: the app starts the real daemon (the settings restart it). */
  useRealAgents(): Promise<void> {
    return this.useDaemon('serve');
  }

  /** Opens a terminal with a new session; throws the app's reason when it could not. */
  async openSession(program: Harness, cwd: string): Promise<void> {
    const block = newSessionBlock(this.settings, this.transport.kind);
    if (block) throw new Error(t(`newSession.blocked.${block}`));
    await this.transport.openSession(program, cwd);
  }

  /** Asks for a folder in the system's own window and opens nothing. Null: cancelled. Throws the app's reason. */
  async chooseFolder(from: string): Promise<string | null> {
    if (this.choosingFolder || !this.transport.chooseFolder) return null;
    this.choosingFolder = true;
    try {
      return await this.transport.chooseFolder(from);
    } finally {
      // The focus comes back from the folder window, not from a click on a notification.
      this.noticeFor = null;
      this.choosingFolder = false;
    }
  }

  /**
   * Loads the daemon's history with the filter. Answers can arrive out of order (typing in the
   * search box): only the last one asked is kept. An old daemon (404/405) gets its own message.
   */
  async loadHistory(filter: HistoryFilter): Promise<void> {
    const ask = ++this.#historyAsk;
    this.historyBusy = true;
    try {
      const h = await this.transport.history(filter);
      if (ask !== this.#historyAsk) return;
      this.history = h;
      this.historyError = '';
    } catch (e) {
      if (ask !== this.#historyAsk) return;
      const err = e as { status?: number; message?: string };
      this.historyError = err.status === 404 || err.status === 405
        ? t('today.oldDaemon')
        : t('today.error', { error: String(err.message ?? e) });
    } finally {
      if (ask === this.#historyAsk) this.historyBusy = false;
    }
  }

  /** The window lost the focus or got hidden. */
  leftWindow(now = Date.now()): void {
    if (this.#leftAt === null) this.#leftAt = now;
    this.trial.left();
  }

  /** The window is back: a stretch away of at least AWAY_MIN_MS becomes the summary's start. */
  backInWindow(now = Date.now()): void {
    const left = this.#leftAt;
    this.#leftAt = null;
    if (left !== null && now - left >= AWAY_MIN_MS) this.awaySince = left;
  }

  /** The daemon's clock for a time on this computer's clock (the daemon's events are in its time). */
  serverMs(localMs = Date.now()): number {
    return this.clock ? serverNow(this.clock, localMs) : localMs;
  }

  /** Loads every event since `sinceMs` (daemon time; null: all it holds) for the summary. Only the last ask counts. */
  async loadSummary(sinceMs: number | null): Promise<void> {
    const ask = ++this.#summaryAsk;
    try {
      const h = await this.transport.history({ since: sinceMs === null ? undefined : new Date(sinceMs).toISOString(), limit: 500 });
      if (ask !== this.#summaryAsk) return;
      this.summaryData = h;
      this.summaryError = '';
    } catch (e) {
      if (ask !== this.#summaryAsk) return;
      const err = e as { status?: number; message?: string };
      this.summaryError = err.status === 404 || err.status === 405
        ? t('today.oldDaemon')
        : t('today.error', { error: String(err.message ?? e) });
    }
  }

  /** Keeps what the person types as their own answer to the question `question`/`detail` of a node. */
  writeReply(nodeId: string, question: string, detail: string, text: string): void {
    const r = this.replies[nodeId];
    if (r?.question === question && r.detail === detail && r.status !== 'writing') return;
    this.replies = { ...this.replies, [nodeId]: { question, detail, text, status: 'writing' } };
  }

  dropReply(nodeId: string): void {
    const { [nodeId]: _, ...rest } = this.replies;
    this.replies = rest;
  }

  /**
   * Answers the question the person was looking at (`question` and `detail` are its text and its option
   * list as shown) with the number of an option, or with their own words. One click is enough; a second
   * one while it goes, or after it went, does nothing. The daemon says `not_sent` whatever is in doubt
   * (the question changed or was closed, a tool approval opened, the session is not ours): nothing is
   * retried or typed elsewhere, and the text stays. An old daemon (404/405) and a transport failure
   * come back as `error` with the reason. True only when this answer was sent.
   */
  async answerQuestion(nodeId: string, question: string, detail: string, answer: { option: number } | { text: string }): Promise<boolean> {
    const before = this.replies[nodeId];
    const same = before?.question === question && before.detail === detail;
    if (same && before.status !== 'writing') return false;
    const own = 'text' in answer ? answer.text : same ? before.text : '';
    const mine: QuestionReply = { question, detail, text: own, status: 'sending' };
    this.replies = { ...this.replies, [nodeId]: mine };
    let r: ChoiceResult;
    try {
      r = await this.transport.choose(nodeId, { question, detail, ...answer });
    } catch (e) {
      const err = e as { status?: number; message?: string };
      const reason = err.status === 404 || err.status === 405 ? t('question.oldDaemon') : String(err.message ?? e);
      r = { status: 'not_sent', reason };
    }
    this.trial.onAnswer(nodeId, question, detail, r.status === 'sent');
    const now = this.replies[nodeId];
    if (now?.question !== question || now.detail !== detail || now.status !== 'sending') return r.status === 'sent';
    this.replies = {
      ...this.replies,
      [nodeId]: r.status === 'sent' ? { ...mine, text: '', status: 'sent' } : { ...mine, status: 'writing', error: r.reason ?? '' },
    };
    // The question may have left while the answer was on its way.
    if (this.tree) this.pruneReplies(this.tree);
    return r.status === 'sent';
  }

  /** A node whose question went away with words of the person's still unsent: the pill keeps showing them. */
  get strandedReply(): string | null {
    for (const [id, r] of Object.entries(this.replies)) {
      if (r.status !== 'writing' || !r.text.trim()) continue;
      const found = findNode(this.tree, id);
      const a = found?.node.attention;
      if (found && !found.session.ended && (a?.kind !== 'question' || a.title !== r.question || (a.detail ?? '') !== r.detail)) return id;
    }
    return null;
  }

  /** Forgets answers that are over: sent ones whose question left, so the same words can be asked again. */
  private pruneReplies(tree: Tree): void {
    const left = Object.entries(this.replies).filter(([id, r]) => {
      const a = findNode(tree, id)?.node.attention;
      const asking = a?.kind === 'question' && a.title === r.question && (a.detail ?? '') === r.detail;
      return asking || r.status === 'sending' || (r.status === 'writing' && !!r.text.trim());
    });
    if (left.length !== Object.keys(this.replies).length) this.replies = Object.fromEntries(left);
  }

  /** Copies text for the person (a command to run): true when it reached the clipboard. */
  async copyText(text: string): Promise<boolean> {
    try {
      await this.copy(text);
      return true;
    } catch {
      return false;
    }
  }

  /** Goes back to the fake daemon, to look at the app without agents. */
  useDemo(): Promise<void> {
    return this.useDaemon('mock');
  }

  async useDaemon(mode: 'serve' | 'mock'): Promise<void> {
    this.#switchDropped = this.#switchDone = false;
    this.#switchedFrom = this.welcome;
    this.#joining = mode === 'serve' && !!this.welcome;
    await this.saveSettings({ daemonMode: mode });
    if (!this.#switchDone) this.#switchingSince = Date.now(); // its tree can come before this answer
  }

  #saves: Promise<unknown> = Promise.resolve();

  /**
   * Saves some fields and keeps all the others as they were last saved. The app takes whole
   * settings, so the saves go one at a time and each starts from what the one before left; one
   * that fails leaves nothing behind. `ifChanged` skips a save with nothing new: the app reads
   * an unchanged one as «ricollega».
   */
  saveSettings(patch: Partial<Settings>, ifChanged = false): Promise<void> {
    const p = this.#saves.then(async () => {
      if (!this.settings) throw new Error('settings are not available here');
      const saved = this.settings;
      if (ifChanged && (Object.keys(patch) as Array<keyof Settings>).every((k) => patch[k] === saved[k])) return;
      // The view and the announcements are changed elsewhere, also while this is saving: take what they are now.
      const elsewhere = () => ({ view: this.view, announcements: this.voiceStatus?.announcements ?? this.settings?.announcements ?? saved.announcements });
      const s: Settings = { ...saved, ...elsewhere(), ...patch };
      await this.transport.saveSettings(s);
      this.settings = { ...s, ...elsewhere() };
    });
    this.#saves = p.catch(() => {});
    return p;
  }

  // Silent runs already announced to the person (the pill opens once for each).
  #silentSeen = new Set<string>();

  /**
   * A run that turned silent opens the pill once, for a few seconds, like
   * a notification: the person is looking at a terminal, not at Nidō.
   * Called on every tick; the run stays in the list and the strip.
   */
  noticeSilentRuns(): void {
    const now = this.silentRuns;
    const live = new Set((this.tree?.pendingRuns ?? []).map((r) => r.id));
    for (const id of this.#silentSeen) if (!live.has(id)) this.#silentSeen.delete(id);
    let fresh = false;
    for (const r of now) {
      if (this.#silentSeen.has(r.id)) continue;
      this.#silentSeen.add(r.id);
      fresh = true;
    }
    if (fresh && this.view === 'pill') this.pillNoticeUntil = Date.now() + 6000;
  }

  get waiting(): Node[] {
    return waitingNodes(this.tree);
  }

  get selectedNode() {
    return findNode(this.tree, this.selected);
  }

  permissionOf(node: Node): PermissionRequest | undefined {
    return permissionFor(this.tree, node);
  }

  /** The guard of what a node asks, set when it arrived with the app already open. */
  arrivalOf(nodeId: string): ArrivalGuard | null {
    return this.#asks.get(nodeId)?.guard ?? null;
  }

  /** The person has a node in front: its session's final answer is no longer news. */
  opened(nodeId: string): void {
    const root = findNode(this.tree, nodeId)?.session.rootId;
    if (root && this.unopened.includes(root)) this.unopened = this.unopened.filter((id) => id !== root);
  }

  /** The main agents of the closed sessions whose error nobody has read yet. */
  get closedErrors(): Node[] {
    return (this.tree?.sessions ?? []).flatMap((s) => s.nodes.filter((n) => unreadError(s, n, this.readErrors)));
  }

  /** The person read the error of a node, in its details or in the list: the daemon lets it go. */
  readError(node: Node | undefined): void {
    if (node?.attention?.kind !== 'error' || this.readErrors[node.id]) return;
    const read = { attention: node.attention, endedAt: node.endedAt };
    this.readErrors = { ...this.readErrors, [node.id]: read };
    this.transport.seen(node.id).catch((e) => {
      // 404: an older daemon, or a session of another computer. It is read here all the same.
      if ((e instanceof DeskError && e.status === 404) || this.readErrors[node.id] !== read) return;
      const { [node.id]: _, ...rest } = this.readErrors;
      this.readErrors = rest;
    });
  }

  private noteFinishes(tree: Tree): void {
    const { next, finished, lit } = finishChanges(this.#before, this.unopened, tree.sessions);
    this.#before = next;
    if (finished.length) this.finishes++;
    if (lit.join('\n') !== this.unopened.join('\n')) this.unopened = lit;
  }

  private noteArrivals(tree: Tree, first: boolean): void {
    const asks = new Map<string, { key: string; guard: ArrivalGuard | null }>();
    for (const n of tree.sessions.flatMap((s) => s.nodes)) {
      const key = permissionFor(tree, n)?.id ?? (n.attention ? [n.attention.kind, n.attention.title, n.attention.detail].join('\n') : '');
      const before = this.#asks.get(n.id);
      if (key) asks.set(n.id, before?.key === key ? before : { key, guard: first ? null : new ArrivalGuard() });
    }
    this.#asks = asks;
  }

  /** The draft's text for this node: '' when the draft is for someone else or waits for a recipient. */
  draftFor(nodeId: string): string {
    return this.draft?.nodeId === nodeId && !this.draft.needsTarget ? this.draft.text : '';
  }

  /** The node that receives text for this one: its session's main agent (recipientNode). */
  recipientOf(nodeId: string): string {
    const found = findNode(this.tree, nodeId);
    return found ? recipientNode(found.session, found.node).id : nodeId;
  }

  /** Edits the draft for a node. Typing for another node than the draft's is refused: retarget first. */
  setDraft(nodeId: string, target: string, text: string, handoffs?: HandoffOrigin[]): void {
    // While a send is on its way the draft holds still: an edit queued
    // behind it would reach the core after the draft was cleared.
    if (this.sending) return;
    nodeId = this.recipientOf(nodeId);
    if (this.isEnded(nodeId)) return;
    const d = this.draft;
    if (d && d.text.trim() && (d.nodeId !== nodeId || d.needsTarget)) return;
    // A blank draft for someone else is dropped on both sides first: the
    // core refuses an edit for another recipient (409).
    const replaced = !!d && (d.nodeId !== nodeId || !!d.needsTarget);
    const kept = replaced ? undefined : d;
    this.draft = text ? { nodeId, target, text, dictated: kept?.dictated, handoffs: handoffs ?? kept?.handoffs } : null;
    if (replaced && text) this.tell(() => this.voice.discardDraft());
    this.tell(() => (text ? this.voice.editDraft(text, nodeId) : this.voice.discardDraft()));
  }

  /** Moves the draft to a new recipient: only on the user's explicit choice, never a closed session. */
  retarget(nodeId: string, target: string): void {
    if (this.sending) return;
    nodeId = this.recipientOf(nodeId);
    if (!this.draft || this.isEnded(nodeId)) return;
    if (this.handoffs.comesFrom(findNode(this.tree, nodeId)?.session.key ?? '')) return;
    this.draft = { ...this.draft, nodeId, target, needsTarget: false };
    this.tell(() => this.voice.retargetDraft(nodeId));
  }

  clearDraft(): void {
    if (this.sending) return;
    this.draft = null;
    this.tell(() => this.voice.discardDraft());
  }

  /** A draft that waits for a recipient: gone from the tree, closed, not unique, or never named. */
  get orphanDraft(): Draft | null {
    const d = this.draft;
    if (!d || !d.text.trim()) return null;
    if (d.needsTarget || !d.nodeId) return d;
    if (!this.tree) return null;
    const found = findNode(this.tree, d.nodeId);
    return !found || found.session.ended ? d : null;
  }

  /** The node's session has ended (session_ended): shown dimmed, no actions, not a recipient. */
  isEnded(nodeId: string | null): boolean {
    return !!findNode(this.tree, nodeId)?.session.ended;
  }

  // ------------------------------------------------------------ notifications

  /** A system notification for needs_you or task_done, when the user turned them on and chose that kind (mayNotify). */
  private async notifyFor(e: JournalEvent): Promise<void> {
    // Each journal event once: a reconnect with Last-Event-ID replays some.
    const key = `${e.seq}@${e.at}`;
    if (this.notifiedKeys.has(key) || this.pendingNotices.has(key)) return;
    if (!this.settings?.notifications) return;
    if (this.clock && Math.abs(this.serverNow - Date.parse(e.at)) > NOTICE_FRESH_MS) return this.decided(key);
    if (e.kind !== 'needs_you') return this.sendNotice(key, e);
    // The daemon emits the journal event at once and the tree on its next
    // tick: a needs_you waits here until a tree shows it (then notifies) or
    // for NOTICE_CONFIRM_MS (then it is dropped). On a reconnect the tree
    // comes first, so a request still open is confirmed at once and a closed
    // one never is.
    if (this.stillWaiting(e)) return this.sendNotice(key, e);
    this.pendingNotices.set(key, e);
    setTimeout(() => {
      if (this.pendingNotices.delete(key)) this.decided(key);
    }, NOTICE_CONFIRM_MS);
  }

  /**
   * docs/desk-protocol.md §4: `attention_cleared` drops the queued needs_you
   * of that node with that reason, `permission_closed` those of that request.
   * Only earlier events: a needs_you after the clear is a new one.
   */
  private dropClosedNotices(e: JournalEvent): void {
    if (e.kind !== 'attention_cleared' && e.kind !== 'permission_closed') return;
    for (const [key, p] of this.pendingNotices) {
      if (p.seq >= e.seq) continue;
      const closed =
        e.kind === 'permission_closed'
          ? !!e.requestId && p.requestId === e.requestId
          : p.nodeId === e.nodeId && !p.requestId && (!e.reason || p.reason === e.reason);
      if (!closed) continue;
      this.pendingNotices.delete(key);
      this.decided(key);
    }
  }

  /** A new tree: the needs_you it now shows are notified. */
  private confirmNotices(): void {
    for (const [key, e] of this.pendingNotices) {
      if (!this.stillWaiting(e)) continue;
      this.pendingNotices.delete(key);
      void this.sendNotice(key, e);
    }
  }

  /** The event is decided (notified or dropped): never reconsidered. */
  private decided(key: string): void {
    this.notifiedKeys.add(key);
    if (this.notifiedKeys.size > JOURNAL_KEEP * 10) this.notifiedKeys.delete(this.notifiedKeys.values().next().value!);
  }

  private async sendNotice(key: string, e: JournalEvent): Promise<void> {
    this.decided(key);
    const n = noticeFor(e);
    // The only way out to the system: asked here, it holds for an event that waited for its tree too.
    if (!n || !mayNotify(this.settings, e)) return;
    if (await this.transport.notify(n)) this.noticeFor = { nodeId: e.nodeId, at: Date.now() };
  }

  /**
   * Whether a needs_you still holds in the current tree (on a reconnect the
   * daemon sends the tree first, then replays the journal): the node still
   * waits for the same reason and, with a requestId, that request is open.
   */
  private stillWaiting(e: JournalEvent): boolean {
    const found = findNode(this.tree, e.nodeId);
    const a = found?.node.attention;
    if (!found || found.node.state !== 'needs_attention' || !a) return false;
    if (e.reason && a.kind !== e.reason) return false;
    if (e.requestId) return !!this.tree?.permissions.some((p) => p.id === e.requestId && p.state === 'open');
    return true;
  }

  /** The pointer pressed inside Nidō. */
  pressed(now = Date.now()): void {
    this.#pressedAt = now;
  }

  /**
   * The window got the focus. When a press inside Nidō gave it (Approva on the
   * pill, say), it was no click on a notification: nothing opens.
   */
  private focused(): void {
    if (!this.noticeFor || this.choosingFolder) return;
    const at = Date.now();
    clearTimeout(this.#focusTimer);
    this.#focusTimer = setTimeout(() => {
      if (this.#pressedAt >= at - FOCUS_PRESS_MS) this.noticeFor = null;
      else this.openNoticed();
    }, FOCUS_PRESS_MS);
  }

  /**
   * The window got the focus soon after a notification (a click on it brings
   * the app forward): open the node it was about. Desktop notifications
   * don't report the click itself.
   */
  private openNoticed(): void {
    const n = this.noticeFor;
    this.noticeFor = null;
    if (!n || Date.now() - n.at > NOTICE_OPEN_MS || !findNode(this.tree, n.nodeId)) return;
    // The pill already shows this request with its buttons: the full view would only cover them.
    if (this.view === 'pill' && this.tree?.permissions.find((p) => p.state === 'open')?.nodeId === n.nodeId) return;
    this.settingsOpen = this.newSessionOpen = this.todayOpen = false;
    this.selected = n.nodeId;
    if (this.view === 'pill') this.pillNoticeUntil = Date.now() + 6000;
  }

  /**
   * The explicit send of the draft (the user pressed «Invia»). Only 'sent'
   * means it reached the session; with the clipboard fallback the text is
   * copied and the draft stays. Never pastes into the window in front.
   */
  async sendDraft(): Promise<SendOutcome> {
    const d = this.draft;
    const r = await this.#sendDraft();
    this.trial.onSend(d, r);
    return r;
  }

  async #sendDraft(): Promise<SendOutcome> {
    const d = this.draft;
    if (!d || !d.text.trim() || this.sending) return { kind: 'failed', error: 'no draft' };
    if (this.orphanDraft) return { kind: 'needsTarget' };
    // Never to a subagent: a draft left on one moves to its main agent first.
    if (d.nodeId && this.recipientOf(d.nodeId) !== d.nodeId) {
      const found = findNode(this.tree, d.nodeId)!;
      this.retarget(d.nodeId, recipientLabel(found.session, recipientNode(found.session, found.node)));
    }
    this.sending = true;
    this.sentText = d.text;
    let sent = false;
    let unconfirmed = false;
    try {
      const r = await this.enqueue(() => this.voice.sendDraft());
      if (r.status === 'sent') {
        sent = true;
        if (this.draft?.text === d.text) this.draft = null;
        return { kind: 'sent', target: d.target };
      }
      // Written but not confirmed: no copy, the draft stays.
      if (r.fallback === 'check') {
        unconfirmed = true;
        return { kind: 'unconfirmed' };
      }
      // The core copied (or tried): its answer is the truth, no second copy here.
      if (r.copied === true) return { kind: 'copied' };
      if (r.copied === false) return this.copyFailed(r.copyError ?? '');
      // An older core, or the browser against the mock: the UI copies.
      try {
        await this.copy(d.text);
        return { kind: 'copied' };
      } catch (e) {
        return this.copyFailed(errText(e));
      }
    } catch (e) {
      if (e instanceof DeskError && (e.status === 404 || e.status === 409)) {
        if (this.draft) this.draft = { ...this.draft, needsTarget: true };
        return { kind: 'needsTarget' };
      }
      return { kind: 'failed', error: errText(e) };
    } finally {
      this.sending = false;
      if (!sent) this.keepReplaced(d, unconfirmed ? 'check' : 'replaced');
      // The core's voice://draft null may come just after the command returns.
      setTimeout(() => {
        if (this.sentText === d.text) this.sentText = null;
      }, SENT_GRACE_MS);
    }
  }

  // ------------------------------------------------------------ messages for the end of the turn

  /** The message a session is waiting to receive at the end of its turn. */
  queuedFor(sessionKey: string): QueuedMessage | undefined {
    return this.queued.find((m) => m.sessionKey === sessionKey && m.status !== 'returned');
  }

  /** Messages that did not go: drafts again, with why. */
  get returnedQueued(): QueuedMessage[] {
    return this.queued.filter((m) => m.status === 'returned');
  }

  /** This agent holds a message for later: its avatar shows it. */
  carries(nodeId: string): boolean {
    return this.queued.some((m) => m.nodeId === nodeId && m.status !== 'returned');
  }

  /** The person pressed «Invia quando finisce»: the draft leaves its box and waits, for this recipient only. */
  async queueDraft(): Promise<QueueOutcome | 'needsTarget'> {
    const d = this.draft;
    if (!d?.text.trim() || this.sending) return 'notWorking';
    const found = findNode(this.tree, d.nodeId);
    if (this.orphanDraft || !found) return 'needsTarget';
    const root = recipientNode(found.session, found.node);
    // The draft holds still meanwhile, as during a send.
    this.sending = true;
    try {
      const r = await this.#later.add({
        sessionKey: found.session.key, nodeId: root.id, target: recipientLabel(found.session, root), text: d.text,
        dictated: d.dictated, handoffs: d.handoffs,
      });
      // A newer dictated draft may have taken its place: that one stays.
      if (r === 'queued' && this.draft?.text === d.text && this.draft.nodeId === d.nodeId) {
        this.draft = null;
        this.tell(() => this.voice.discardDraft());
      }
      if (r !== 'queued') this.keepReplaced(d);
      return r;
    } finally {
      this.sending = false;
    }
  }

  /** Drops a message that waits or came back. False when it is already on its way. */
  dropQueued(id: number): boolean {
    return !!this.#later.take(id);
  }

  /** Whether the draft box is free to take a message back. */
  get canEditQueued(): boolean {
    return !this.sending && !this.draft?.text.trim();
  }

  /** Back to the draft box, to change it: it waits no more, sending it takes a new confirmation. */
  editQueued(id: number): boolean {
    if (!this.canEditQueued) return false;
    const m = this.#later.take(id);
    if (!m) return false;
    const found = findNode(this.tree, m.nodeId);
    const there = !!found && !found.session.ended;
    this.draft = { nodeId: m.nodeId, target: m.target, text: m.text, dictated: m.dictated, handoffs: m.handoffs, needsTarget: !there };
    this.tell(() => this.voice.discardDraft());
    this.tell(() => this.voice.editDraft(m.text, m.nodeId));
    this.settingsOpen = this.newSessionOpen = this.todayOpen = false;
    if (there) this.selected = m.nodeId;
    return true;
  }

  /** `d` left the draft box for a newer dictation: it stays with the messages that came back. */
  private keepReplaced(d: Draft, reason: 'replaced' | 'check' = 'replaced'): void {
    if (!this.draft || this.draft.text === d.text) return;
    const nodeId = d.nodeId ?? '';
    this.#later.setAside({
      sessionKey: findNode(this.tree, nodeId)?.session.key ?? '', nodeId, target: d.target || '…', text: d.text, dictated: d.dictated, handoffs: d.handoffs,
    }, reason);
  }

  // ------------------------------------------------------------ voice

  /** A draft from the voice layer: it is the same draft the user types. */
  private voiceDraft(v: VoiceDraft | null): void {
    if (!v) {
      // After a send, the core clears the draft it sent: a different text
      // here is newer than that and stays.
      if (this.sentText !== null && this.draft && this.draft.text !== this.sentText) return;
      this.draft = null;
      return;
    }
    const found = findNode(this.tree, v.nodeId);
    // Dictated while a subagent was selected: the text goes to the session's
    // main agent, never to the subagent; the core is told.
    const root = found ? recipientNode(found.session, found.node) : null;
    const nodeId = root ? root.id : v.nodeId;
    if (root && root.id !== v.nodeId) this.tell(() => this.voice.retargetDraft(root.id));
    const target =
      (root && root.id !== v.nodeId ? null : v.target) ??
      (found && root ? recipientLabel(found.session, root) : this.draft?.target ?? '');
    const ended = !!found?.session.ended;
    // The core repeating the draft it was given (its recipient went away) is not a dictation.
    const before = this.draft;
    const handoffs = before?.text === v.text ? before.handoffs : undefined;
    this.draft = { nodeId, target, text: v.text, needsTarget: v.needsTarget || !nodeId || ended, dictated: !handoffs, handoffs };
    // The core holds one draft and a dictation takes its place: what the person wrote or was handed
    // is kept. While a send is on its way, sendDraft and queueDraft see to theirs.
    if (before?.text.trim() && !this.sending && !(before.dictated && before.text === this.#heard)) this.keepReplaced(before);
    this.#heard = v.text;
    // Show it where it can be edited and sent: the recipient's inspector,
    // or the banner that asks to choose one.
    this.settingsOpen = this.newSessionOpen = this.todayOpen = false;
    if (found && !v.needsTarget && !ended) this.selected = v.nodeId;
  }

  /** A copy that did not happen. The reason is technical and in English: logged, not shown. */
  private copyFailed(error: string): SendOutcome {
    console.warn('copy failed:', error);
    return { kind: 'copyFailed', error };
  }

  /** A send said aloud: same outcome as the button (copy on fallback, keep the draft). */
  private async onSent(e: SentEvent): Promise<void> {
    const found = findNode(this.tree, e.nodeId);
    const target = found ? recipientLabel(found.session, found.node) : (this.draft?.target ?? e.nodeId);
    if (e.error) {
      if (e.error.status === 404 && this.draft) this.draft = { ...this.draft, needsTarget: true };
      this.voiceNote = { text: t('voice.sentFailed', { error: e.error.message }), ok: false };
    } else if (e.result?.status === 'sent') {
      if (this.draft?.nodeId === e.nodeId) this.draft = null;
      this.voiceNote = { text: t('inspector.sent', { target }), ok: true };
    } else if (e.result?.fallback === 'check') {
      this.voiceNote = { text: t('inspector.sentCheck'), ok: false };
    } else if (e.result?.copied !== undefined) {
      if (!e.result.copied) this.copyFailed(e.result.copyError ?? '');
      this.voiceNote = e.result.copied ? { text: t('inspector.sentFallback'), ok: true } : { text: t('inspector.copyFailed'), ok: false };
    } else if (e.result) {
      const text = this.draft?.nodeId === e.nodeId ? this.draft.text : '';
      try {
        if (!text) throw new Error(t('voice.noDraftText'));
        await this.copy(text);
        this.voiceNote = { text: t('inspector.sentFallback'), ok: true };
      } catch (err) {
        console.warn('copy failed:', errText(err));
        this.voiceNote = { text: t('inspector.copyFailed'), ok: false };
      }
    }
  }

  private onSpeaking(e: SpeakingEvent): void {
    if (e.nodeId === null) {
      this.speakingProject = e.state === 'start';
      return;
    }
    if (e.state === 'start') this.speaking = { ...this.speaking, [e.nodeId]: true };
    else {
      const { [e.nodeId]: _, ...rest } = this.speaking;
      this.speaking = rest;
    }
  }

  /** Push-to-talk from the UI's button, like the global shortcut. */
  pttDown(): void {
    if (this.voiceStatus && this.voiceStatus.stt !== 'ready') {
      // The core says why (or that it is still preparing the model); without a reason the bar says it generically.
      this.listening = { state: 'error', message: this.voiceStatus.sttError ?? '' };
      return;
    }
    this.tell(() => this.voice.ptt(true));
  }

  pttUp(): void {
    this.tell(() => this.voice.ptt(false));
  }

  readAnswer(nodeId: string): void {
    this.tell(() => this.voice.readAnswer(nodeId));
  }

  /** Reads a text on request (the summary): a sentence about the project, never automatic. */
  readText(text: string): void {
    this.tell(() => this.voice.readText(text));
  }

  stopSpeaking(): void {
    this.tell(() => this.voice.stop());
  }

  /**
   * Says the state of the selected session, or of the project, and returns
   * the sentence: with the voice off it is the only way to get it.
   */
  async sayStatus(nodeId: string | null): Promise<string> {
    try {
      return await this.enqueue(() => this.voice.status(nodeId));
    } catch (e) {
      return t('voice.statusFailed', { error: errText(e) });
    }
  }

  async saveVoiceSettings(s: { announcements: boolean; ptt: string }): Promise<void> {
    await this.enqueue(() => this.voice.settings({ announcements: s.announcements, voiceApprovals: false, ptt: s.ptt }));
    this.ptt = s.ptt;
    if (this.voiceStatus) this.voiceStatus = { ...this.voiceStatus, announcements: s.announcements };
    if (this.settings) this.settings = { ...this.settings, announcements: s.announcements };
  }

  /** The person asked for the transcription model: how it goes comes with voice://status. */
  downloadModel(): Promise<void> {
    return this.enqueue(() => this.voice.downloadModel());
  }

  /** Whether reading this node's answer gives only a preview (no final answer from the daemon). */
  answerIsPreview(nodeId: string): boolean {
    const found = findNode(this.tree, nodeId);
    return !found?.session.capabilities?.answer;
  }

  /** The outcome of the last request a node had, while it is fresh. */
  closedFor(node: Node): PermissionRequest | undefined {
    return Object.values(this.closed).find((p) => p.nodeId === node.id);
  }

  async start(): Promise<void> {
    this.timer = setInterval(() => {
      this.localNow = Date.now();
      this.noticeSilentRuns();
      this.#later.tick(this.localNow);
      this.trial.look();
      this.openFirstRun();
    }, 500);
    const voice = this.voice
      .start({
        speaking: (e) => this.onSpeaking(e),
        draft: (d) => this.voiceDraft(d),
        listening: (e) => (this.listening = e),
        readback: (e) => (this.readback = e),
        choose: (e) => {
          this.choose = e.nodeIds;
          this.settingsOpen = false;
        },
        sent: (e) => void this.onSent(e),
        status: (s) => {
          this.voiceStatus = s;
          if (s.ptt) this.ptt = s.ptt;
          // A dictation error about missing engines is stale once they are ready.
          if (s.stt === 'ready' && this.listening?.state === 'error') this.listening = null;
        },
      })
      .then((snap) => {
        this.voiceStatus = snap.status;
        this.ptt = snap.ptt;
        if (snap.draft) this.voiceDraft(snap.draft);
      })
      .catch(() => {});
    this.settings = await this.transport.getSettings().catch(() => null);
    if (this.settings) this.view = this.settings.view;
    await this.transport.start({
      tree: (t) => {
        markTwins(t.sessions);
        meet(t.sessions, t.server.version === 'mock');
        this.clock = clockOf(t, Date.now());
        this.noteArrivals(t, !this.tree);
        this.noteFinishes(t);
        this.tree = t;
        this.readErrors = keepRead(this.readErrors, t.sessions);
        this.pruneReplies(t);
        this.#later.onTree(t, Date.now());
        if (this.selected && !findNode(t, this.selected)) this.selected = null;
        this.confirmNotices();
        this.handoffs.onTree();
        this.trial.look();
        if (this.#switchDropped) {
          this.#switchDone = true;
          if (this.#joining && !this.welcome) this.tour.offer();
          this.#joining = false;
          this.#switchingSince = 0;
        }
      },
      journal: (e) => {
        this.journal = [...this.journal.slice(-(JOURNAL_KEEP - 1)), e];
        this.dropClosedNotices(e);
        this.#later.onJournal(e);
        this.handoffs.onJournal(e);
        void this.notifyFor(e);
      },
      permission: (p) => {
        if (p.state === 'open') return;
        this.trial.onPermission(p);
        this.closed = { ...this.closed, [p.id]: p };
        setTimeout(() => {
          const { [p.id]: _, ...rest } = this.closed;
          this.closed = rest;
        }, CLOSED_KEEP_MS);
      },
      connection: (c) => {
        this.connection = c;
        if (c.state !== 'connected') this.#switchDropped = true;
      },
      sidecar: (s) => (this.sidecar = s),
      view: (mode) => {
        if (mode === 'pill' && this.view === 'pill') this.collapsePill++;
        else this.setView(mode);
      },
      openSettings: () => {
        this.settingsOpen = true;
      },
      togglePanel: (openOnly) => (this.panelClick = { openOnly }),
      windowFocused: () => this.focused(),
    });
    this.nativeFocus = this.transport.nativeFocus;
    this.touchBar = !!this.transport.touchBar;
    if (typeof window !== 'undefined' && typeof document !== 'undefined') {
      const away = () => this.leftWindow();
      const back = () => this.backInWindow();
      const visibility = () => (document.hidden ? away() : back());
      const press = () => this.pressed();
      window.addEventListener('pointerdown', press, true);
      window.addEventListener('blur', away);
      window.addEventListener('focus', back);
      document.addEventListener('visibilitychange', visibility);
      this.#unlisten = () => {
        window.removeEventListener('pointerdown', press, true);
        window.removeEventListener('blur', away);
        window.removeEventListener('focus', back);
        document.removeEventListener('visibilitychange', visibility);
      };
    }
    await voice;
  }

  #unlisten: (() => void) | null = null;

  stop(): void {
    this.#unlisten?.();
    this.#unlisten = null;
    this.handoffs.stop();
    clearTimeout(this.#focusTimer);
    if (this.timer) clearInterval(this.timer);
  }

  select(id: string | null): void {
    this.selected = this.selected === id ? null : id;
    this.readError(this.selectedNode?.node);
  }

  /** The pill opens on this agent (null: the list). The other panels would cover it. */
  show(id: string | null): void {
    this.settingsOpen = this.newSessionOpen = this.todayOpen = false;
    this.selected = id;
    this.readError(this.selectedNode?.node);
  }

  setView(mode: ViewMode, tell = true): void {
    if (mode !== 'pill') this.pillNoticeUntil = 0;
    this.view = mode;
    if (this.settings) this.settings.view = mode;
    if (tell) void this.transport.setView(mode).catch(() => {});
  }

  /** Sends a decision; the result shows from the next tree and permission event. */
  async decide(p: PermissionRequest, decision: Decision['decision']): Promise<{ ok: true } | { ok: false; status: number; error: string }> {
    try {
      await this.transport.decide(p.id, { decision, by: 'deck' });
      return { ok: true };
    } catch (e) {
      const err = e instanceof DeskError ? e : new DeskError(0, String(e));
      return { ok: false, status: err.status, error: err.message };
    }
  }
}
