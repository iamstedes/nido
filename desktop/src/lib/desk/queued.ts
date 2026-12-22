// «Messaggio nel nido»: a follow-up the person confirmed while an agent works, kept here
// until that session finishes its turn. A plain state machine, no DOM and no Svelte
// (queued.test.ts); the store feeds it the daemon's events and shows its list.
//
//   waiting ──task_done──▶ checking ──tree read again──▶ sending ──sent──▶ (gone from the list)
//      ▲                      │ busy or asking again          │
//      └──────────────────────┘                               └─▶ returned (a draft again, with why)
//
// The rules (docs/VOICE-PILOT.md, docs/desk-protocol.md §5):
// - the recipient is fixed when the person confirms and never changes;
// - only a `task_done` of that session, newer than the confirmation, starts a delivery;
// - right before sending, the tree is read again from the daemon, not taken from the last event;
// - one POST per confirmation: whatever is not `sent` goes back to the person, never retried;
// - memory only: nothing on disk.

import type { JournalEvent, SessionTree, TextRequest, TextResult, Tree } from '$contract/desk-api';
import { recipientNode } from './derive';
import type { HandoffOrigin } from './handoff';
import { DeskError } from './transport';

/** A session at rest with no `task_done` for this long: the turn stopped some other way (Esc, a lost event). */
export const STOPPED_GRACE_MS = 5000;
/** The daemon's limit for one text (docs/desk-protocol.md §2). */
export const MAX_TEXT_BYTES = 4000;

/** Why a message is a draft again. `check` is the only one where it may have arrived. */
export type ReturnReason =
  | 'gone' | 'ended' | 'error' | 'noSend' // the session
  | 'stopped' | 'restarted' | 'unreachable' // the end of the turn could not be confirmed
  | 'notSent' | 'check' | 'failed' // the send
  | 'replaced'; // a draft whose place a dictation took

export interface QueuedMessage {
  id: number;
  sessionKey: string;
  /** The session's main agent when the person confirmed. */
  nodeId: string;
  /** The recipient as shown when the person confirmed. */
  target: string;
  text: string;
  dictated?: boolean;
  /** Whose answers the text reports («Passaggio di consegne»): they go back to the draft with it. */
  handoffs?: HandoffOrigin[];
  status: 'waiting' | 'checking' | 'sending' | 'returned';
  reason?: ReturnReason;
  /** The technical reason of `failed`. */
  error?: string;
}

/** What add() did. Anything but 'queued' leaves the draft where it was. */
export type QueueOutcome = 'queued' | 'full' | 'tooLong' | 'notWorking' | 'unreachable';

export interface QueuedDeps {
  /** The tree read from the daemon now (GET /desk/v1/tree), not the last one received. */
  readTree(): Promise<Tree>;
  /** The existing send: POST …/text, once. */
  sendText(nodeId: string, req: TextRequest): Promise<TextResult>;
  changed(list: QueuedMessage[]): void;
  sent(m: QueuedMessage): void;
  returned(m: QueuedMessage): void;
}

type Entry = QueuedMessage & {
  /** Only a `task_done` after this journal seq ends the turn the message waits for. */
  afterSeq: number;
  /** Since when the session is at rest without a `task_done`. */
  quietSince?: number;
};

/** Whether the session can hold a message for the end of its turn. A `seen` one has no hooks: its end never arrives. */
export function canQueue(s: SessionTree): boolean {
  const root = s.nodes.find((n) => n.id === s.rootId) ?? s.nodes[0];
  return !s.ended && s.capabilities?.send === true && s.tracking !== 'seen' && root?.state === 'working';
}

type Standing = 'gone' | 'ended' | 'error' | 'noSend' | 'asking' | 'busy' | 'ready';

/** Where the message's session stands in a tree. Only 'ready' may receive it. */
function standing(tree: Tree, m: Pick<QueuedMessage, 'sessionKey' | 'nodeId'>): Standing {
  const s = tree.sessions.find((x) => x.key === m.sessionKey);
  const root = s?.nodes.find((n) => n.id === m.nodeId);
  if (!s || !root || recipientNode(s, root).id !== m.nodeId) return 'gone';
  if (s.ended) return 'ended';
  if (root.state === 'needs_attention' && root.attention?.kind === 'error') return 'error';
  // Asking first: while an approval or a question is open the daemon also reports send: false.
  if (
    s.nodes.some((n) => n.state === 'needs_attention') ||
    tree.permissions.some((p) => p.sessionKey === s.key && p.state === 'open') ||
    s.capabilities?.sendBlock === 'waiting'
  ) return 'asking';
  if (s.capabilities?.send !== true) return 'noSend';
  return s.nodes.some((n) => n.state === 'working') ? 'busy' : 'ready';
}

const LOST: ReadonlySet<Standing> = new Set<Standing>(['gone', 'ended', 'error', 'noSend']);

export class QueuedMessages {
  private list: Entry[] = [];
  private nextId = 1;
  /** The highest journal seq the event stream has shown: a lower tree means another daemon. */
  private streamSeq = 0;
  /** The last `task_done` of each session: one may arrive while a tree is being read. */
  private lastDone = new Map<string, number>();

  /** The last tree of the stream: `n` counts them, `restarts` the daemons that started over. */
  private last: { tree: Tree; at: number } | null = null;
  private n = 0;
  private restarts = 0;

  constructor(private deps: QueuedDeps) {}

  private active(sessionKey: string): Entry | undefined {
    return this.list.find((m) => m.sessionKey === sessionKey && m.status !== 'returned');
  }

  private emit(): void {
    this.deps.changed(this.list.map(({ afterSeq: _a, quietSince: _q, ...m }) => m));
  }

  private giveBack(m: Entry, reason: ReturnReason, error?: string): void {
    m.status = 'returned';
    m.reason = reason;
    m.error = error;
    this.emit();
    this.deps.returned({ ...m });
  }

  /** The person confirmed `text` for `nodeId`, the main agent of a session at work. */
  async add(m: Pick<QueuedMessage, 'sessionKey' | 'nodeId' | 'target' | 'text' | 'dictated' | 'handoffs'>): Promise<QueueOutcome> {
    if (this.active(m.sessionKey)) return 'full';
    if (new TextEncoder().encode(m.text).length > MAX_TEXT_BYTES) return 'tooLong';
    // The daemon's own journalSeq draws the line between an end that came before the
    // confirmation (it must not send this) and one that comes after.
    const { n, restarts } = this;
    let tree: Tree;
    try {
      tree = await this.deps.readTree();
    } catch {
      return 'unreachable';
    }
    if (this.restarts !== restarts) return 'unreachable';
    if (this.active(m.sessionKey)) return 'full';
    const s = tree.sessions.find((x) => x.key === m.sessionKey);
    if (!s || !canQueue(s) || LOST.has(standing(tree, m))) return 'notWorking';
    const e: Entry = { ...m, id: this.nextId++, status: 'waiting', afterSeq: tree.journalSeq };
    this.list.push(e);
    this.emit();
    this.resume(e, n);
    return 'queued';
  }

  /** Keeps a text that never waited, as one that came back: the person picks it up or drops it. */
  setAside(m: Pick<QueuedMessage, 'sessionKey' | 'nodeId' | 'target' | 'text' | 'dictated' | 'handoffs'>, reason: ReturnReason): void {
    const e: Entry = { ...m, id: this.nextId++, status: 'waiting', afterSeq: 0 };
    this.list.push(e);
    this.giveBack(e, reason);
  }

  /** Takes a message out (to edit it or drop it). Null once it is on its way: too late to stop it. */
  take(id: number): QueuedMessage | null {
    const m = this.list.find((x) => x.id === id);
    if (!m || m.status === 'sending') return null;
    this.remove(m);
    return m;
  }

  private remove(m: Entry): void {
    this.list = this.list.filter((x) => x !== m);
    this.emit();
  }

  /** A tree from the event stream: gives back what can no longer be delivered. Never sends. */
  onTree(tree: Tree, now: number): void {
    const restarted = tree.journalSeq < this.streamSeq;
    this.streamSeq = tree.journalSeq;
    this.last = { tree, at: now };
    this.n++;
    if (restarted) {
      this.restarts++;
      this.lastDone.clear();
    }
    for (const m of [...this.list]) {
      if (m.status !== 'waiting') continue;
      if (restarted) {
        this.giveBack(m, 'restarted');
        continue;
      }
      this.look(m, tree, now);
    }
  }

  private look(m: Entry, tree: Tree, now: number): void {
    // Older than the tree read at the confirmation: still in flight then, it says nothing new.
    if (tree.journalSeq < m.afterSeq) return;
    const st = standing(tree, m);
    if (LOST.has(st)) this.giveBack(m, st as ReturnReason);
    else m.quietSince = st === 'ready' ? (m.quietSince ?? now) : undefined;
  }

  /**
   * The message waits (again) after a tree was read. What the stream brought meanwhile (after tree
   * `n`) counts too: the daemon sends a tree only when something changes, so it may not come again.
   */
  private resume(m: Entry, n: number): void {
    this.deliverIfDone(m);
    if (m.status === 'waiting' && this.last && this.n > n) this.look(m, this.last.tree, this.last.at);
  }

  onJournal(e: JournalEvent): void {
    this.streamSeq = Math.max(this.streamSeq, e.seq);
    if (e.kind !== 'task_done') return;
    this.lastDone.set(e.sessionKey, Math.max(e.seq, this.lastDone.get(e.sessionKey) ?? 0));
    const m = this.active(e.sessionKey);
    if (m) this.deliverIfDone(m);
  }

  /** Called often: a session at rest whose end never came (interrupted, or the event was lost). */
  tick(now: number): void {
    for (const m of [...this.list]) {
      if (m.status === 'waiting' && m.quietSince !== undefined && now - m.quietSince >= STOPPED_GRACE_MS) this.giveBack(m, 'stopped');
    }
  }

  private deliverIfDone(m: Entry): void {
    if (m.status === 'waiting' && (this.lastDone.get(m.sessionKey) ?? 0) > m.afterSeq) void this.deliver(m);
  }

  private async deliver(m: Entry): Promise<void> {
    m.status = 'checking';
    this.emit();
    const { n, restarts } = this;
    let tree: Tree;
    try {
      tree = await this.deps.readTree();
    } catch {
      if (this.list.includes(m)) this.giveBack(m, 'unreachable');
      return;
    }
    // Taken back while the tree was on its way.
    if (!this.list.includes(m)) return;
    if (this.restarts !== restarts || tree.journalSeq < m.afterSeq) return this.giveBack(m, 'restarted');
    const st = standing(tree, m);
    if (LOST.has(st)) return this.giveBack(m, st as ReturnReason);
    if (st !== 'ready') {
      // It works or asks again: wait for the next end, not for the ones this tree already counts.
      m.status = 'waiting';
      m.quietSince = undefined;
      m.afterSeq = Math.max(m.afterSeq, tree.journalSeq);
      this.emit();
      return this.resume(m, n);
    }
    m.status = 'sending';
    this.emit();
    let r: TextResult;
    try {
      r = await this.deps.sendText(m.nodeId, { text: m.text, submit: true });
    } catch (e) {
      const status = e instanceof DeskError ? e.status : 0;
      if (status === 404) return this.giveBack(m, 'gone');
      // Refused by the daemon: nothing was written. Anything else (a timeout) may have arrived.
      if (status >= 400 && status < 500) return this.giveBack(m, 'failed', (e as Error).message);
      return this.giveBack(m, 'check');
    }
    if (r.status === 'sent') {
      this.remove(m);
      return this.deps.sent({ ...m });
    }
    // `clipboard`: nothing was written. The clipboard is left alone: the person is doing something
    // else by now, and a copy would replace what they had there.
    this.giveBack(m, r.fallback === 'clipboard' ? 'notSent' : 'check');
  }
}
