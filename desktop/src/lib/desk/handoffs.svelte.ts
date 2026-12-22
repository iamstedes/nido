// The handoffs in progress (docs: handoff.ts). In memory only. A handoff becomes the store's one
// draft, which the person corrects and sends with «Invia» as always: nothing here sends. When
// a draft is already there it is never replaced: the handoff waits in `ready`, in sight.

import type { JournalEvent } from '$contract/desk-api';
import type { DeskStore } from './store.svelte';
import { loadAnswer } from './answer';
import { findNode } from './derive';
import {
  armBlock, byteLength, composeHandoff, MAX_TEXT_BYTES, reportedOf, sourceOf, targetOf, targetsFor,
  type HandoffOrigin, type HandoffSource, type HandoffTarget, type Reported,
} from './handoff';
import { recipientLabel } from '$lib/voice/recipient';
import { t } from '$lib/i18n';

/** A handoff with its answer already read, waiting for the person to open it as a draft. */
export interface ReadyHandoff {
  id: number;
  from: HandoffSource;
  said: Reported;
  to: string;
  toLabel: string;
  /** Prepared by an armed handoff, but the answer is older than the arming: maybe not the one expected. */
  older?: boolean;
}

/** «Quando finisce, prepara la consegna per…»: waits for one task_done of its source, then is over. */
export interface ArmedHandoff {
  id: number;
  from: HandoffSource;
  to: string;
  toLabel: string;
  /** Only an event after the arming counts: by its seq, or by its time if the daemon restarted since. */
  afterSeq: number;
  afterMs: number;
}

export interface HandoffNote {
  id: number;
  text: string;
}

/** Why a ready handoff can't be opened now. */
export type OpenBlock = 'gone' | 'draftHere' | 'draftElsewhere' | null;

type Host = Pick<DeskStore, 'tree' | 'draft' | 'sending' | 'transport' | 'setDraft' | 'view' | 'setView'
  | 'selected' | 'settingsOpen' | 'todayOpen' | 'newSessionOpen' | 'pillNoticeUntil' | 'holdOrder' | 'serverMs'>;

/** How long the pill stays open to show what a drop did, like a notification. */
const REVEAL_MS = 6000;
/** How long a task_done waits for the tree that shows it: the journal event comes first. */
const TREE_WAIT_MS = 2000;
const SEEN_KEEP = 1000;

export class Handoffs {
  ready = $state<ReadyHandoff[]>([]);
  notes = $state<HandoffNote[]>([]);
  armed = $state<ArmedHandoff[]>([]);
  /** The bird being dragged, and the recipient under the pointer. */
  drag = $state<{ from: string; sessionKey: string; target: HandoffTarget | null } | null>(null);
  /** Goes up when a handoff the person asked for has something to show and no draft opened: the
      round of answers makes room for it. Never for one prepared by itself («Quando finisce»). */
  revealed = $state(0);
  #nextId = 1;
  #heldBefore = false;
  /** Events already looked at (seq@at): a reconnect can repeat them. */
  #seen = new Set<string>();
  #lastSeq = 0;
  /** Armed handoffs whose task_done came, until a tree at least as new. */
  #finishing: { armed: ArmedHandoff; seq: number; timer: ReturnType<typeof setTimeout> }[] = [];

  constructor(private readonly host: Host) {}

  /** What there is to look at: the pill's strip shows the number. */
  get count(): number {
    return this.ready.length + this.notes.length;
  }

  targets(fromSession: string): HandoffTarget[] {
    return targetsFor(this.host.tree, fromSession);
  }

  // ------------------------------------------------------------ dragging

  startDrag(from: string): boolean {
    const found = findNode(this.host.tree, from);
    if (!found) return false;
    this.drag = { from, sessionKey: found.session.key, target: null };
    // Nothing moves under the pointer while a recipient is being chosen.
    this.#heldBefore = this.host.holdOrder;
    this.host.holdOrder = true;
    return true;
  }

  dragOver(onto: string | null): void {
    const d = this.drag;
    if (!d) return;
    const target = targetOf(this.host.tree, d.sessionKey, onto);
    if (target?.nodeId !== d.target?.nodeId) this.drag = { ...d, target };
  }

  /** `onto` is what is under the pointer at the release: if it is not what was highlighted, nothing happens. */
  drop(onto: string | null): void {
    const d = this.drag;
    this.cancelDrag();
    const target = d && targetOf(this.host.tree, d.sessionKey, onto);
    if (target && target.nodeId === d.target?.nodeId) void this.pass(d.from, target.nodeId);
  }

  cancelDrag(): void {
    if (!this.drag) return;
    this.drag = null;
    this.host.holdOrder = this.#heldBefore;
  }

  // ------------------------------------------------------------ handing over

  /** The person hands `from`'s last answer to `to` now: it opens as a draft, or waits if one is there. */
  async pass(from: string, to: string): Promise<void> {
    const made = await this.prepare(from, to);
    if (!made || !this.open(made.id)) this.reveal();
  }

  /** Reads the answer and keeps it in `ready`; a note says when there is nothing to hand over. */
  private async prepare(from: string, to: string): Promise<ReadyHandoff | null> {
    const source = sourceOf(this.host.tree, from);
    const target = source && targetOf(this.host.tree, source.sessionKey, to);
    if (!source || !target) {
      this.note(t('handoff.lost'));
      return null;
    }
    const said = await this.read(from);
    if (!said) {
      this.note(t('handoff.nothing', { source: source.label }));
      return null;
    }
    return this.keep(source, said, target.nodeId, target.label);
  }

  private async read(from: string): Promise<Reported | null> {
    const before = findNode(this.host.tree, from);
    const answer = before?.session.capabilities?.answer ? await loadAnswer(this.host.transport, from) : null;
    return reportedOf(answer?.nodeId === from ? answer : null, before?.node);
  }

  private keep(from: HandoffSource, said: Reported, to: string, toLabel: string, older = false): ReadyHandoff {
    const made = { id: this.#nextId++, from, said, to, toLabel, older };
    this.ready = [...this.ready, made];
    return made;
  }

  // ------------------------------------------------------------ when it finishes

  /** Prepares a handoff to `to` for when `from`'s session finishes its task. The same pair is armed once. */
  arm(from: string, to: string): boolean {
    const found = findNode(this.host.tree, from);
    const source = sourceOf(this.host.tree, from);
    const target = source && targetOf(this.host.tree, source.sessionKey, to);
    // task_done is about the main agent only.
    if (!found || !source || source.subagent || !target || armBlock(found.session)) return false;
    if (this.armed.some((a) => a.from.nodeId === from && a.to === target.nodeId)) return true;
    this.armed = [...this.armed, {
      id: this.#nextId++, from: source, to: target.nodeId, toLabel: target.label,
      afterSeq: Math.max(this.#lastSeq, this.host.tree?.journalSeq ?? 0), afterMs: this.host.serverMs(),
    }];
    return true;
  }

  disarm(id: number): void {
    this.armed = this.armed.filter((a) => a.id !== id);
  }

  /** Every journal event, replayed ones included. */
  onJournal(e: JournalEvent): void {
    this.#lastSeq = e.seq;
    if (e.kind !== 'task_done' && e.kind !== 'session_ended') return;
    const key = `${e.seq}@${e.at}`;
    if (this.#seen.has(key)) return;
    this.#seen.add(key);
    if (this.#seen.size > SEEN_KEEP) this.#seen.delete(this.#seen.values().next().value!);
    const due = this.armed.filter((a) => a.from.sessionKey === e.sessionKey && (e.seq > a.afterSeq || Date.parse(e.at) > a.afterMs));
    if (!due.length) return;
    // One event ends the wait: a second one finds nothing armed.
    this.armed = this.armed.filter((a) => !due.includes(a));
    for (const armed of due) {
      if (e.kind === 'session_ended') this.note(t('handoff.endedFirst', { source: armed.from.label, target: armed.toLabel }));
      else this.#finishing.push({ armed, seq: e.seq, timer: setTimeout(() => this.finish((f) => f.armed === armed), TREE_WAIT_MS) });
    }
    this.onTree();
  }

  /** A new tree: it may be the one that shows a finished task. */
  onTree(): void {
    const seq = this.host.tree?.journalSeq ?? 0;
    this.finish((f) => f.seq <= seq);
  }

  private finish(now: (f: { armed: ArmedHandoff; seq: number }) => boolean): void {
    const ready = this.#finishing.filter(now);
    this.#finishing = this.#finishing.filter((f) => !ready.includes(f));
    for (const f of ready) {
      clearTimeout(f.timer);
      void this.finished(f.armed);
    }
  }

  /** The task is over: the answer is read and waits in `ready`. No draft, no view, no focus changes. */
  private async finished(a: ArmedHandoff): Promise<void> {
    const said = await this.read(a.from.nodeId);
    if (!said) return this.note(t('handoff.finishedNothing', { source: a.from.label }));
    const at = said.at ? Date.parse(said.at) : NaN;
    this.keep({ ...a.from, busy: false }, said, a.to, a.toLabel, at < a.afterMs);
  }

  stop(): void {
    for (const f of this.#finishing) clearTimeout(f.timer);
    this.#finishing = [];
  }

  blockOf(h: ReadyHandoff): OpenBlock {
    if (!targetOf(this.host.tree, h.from.sessionKey, h.to)) return 'gone';
    const d = this.host.draft;
    if (!d?.text.trim()) return null;
    return d.nodeId === h.to && !d.needsTarget ? 'draftHere' : 'draftElsewhere';
  }

  /**
   * Makes a ready handoff the draft of its recipient and shows it there. With `append`, and only
   * if the person asked, it goes after the draft they already have for the same recipient.
   */
  open(id: number, append = false): boolean {
    const h = this.ready.find((x) => x.id === id);
    if (!h || this.host.sending) return false;
    const block = this.blockOf(h);
    if (block && !(append && block === 'draftHere')) return false;
    const target = targetOf(this.host.tree, h.from.sessionKey, h.to)!;
    const before = block ? this.host.draft! : null;
    const start = before ? `${before.text.trimEnd()}\n\n` : '';
    const made = composeHandoff(h.from, h.said, MAX_TEXT_BYTES - byteLength(start));
    if (!made) {
      this.note(t('handoff.noRoom', { target: target.label }));
      return false;
    }
    const origin: HandoffOrigin = {
      sessionKey: h.from.sessionKey, label: h.from.label, preview: h.said.preview, cut: made.cut, at: h.said.at,
    };
    const text = start + made.text;
    this.host.setDraft(h.to, target.label, text, [...(before?.handoffs ?? []), origin]);
    if (this.host.draft?.text !== text) return false;
    this.discard(id);
    this.host.settingsOpen = this.host.todayOpen = this.host.newSessionOpen = false;
    if (this.host.view === 'compact') this.host.setView('expanded');
    this.host.selected = h.to;
    return true;
  }

  /** The person picks another recipient for a handoff that lost its own. */
  redirect(id: number, to: string): void {
    this.ready = this.ready.map((h) => {
      const target = h.id === id ? targetOf(this.host.tree, h.from.sessionKey, to) : null;
      return target ? { ...h, to: target.nodeId, toLabel: target.label } : h;
    });
  }

  discard(id: number): void {
    this.ready = this.ready.filter((h) => h.id !== id);
  }

  /** The draft reports words of this very session: it can't become its recipient. */
  comesFrom(sessionKey: string): boolean {
    return !!this.host.draft?.handoffs?.some((h) => h.sessionKey === sessionKey);
  }

  private note(text: string): void {
    if (this.notes.some((n) => n.text === text)) return;
    this.notes = [...this.notes, { id: this.#nextId++, text }];
  }

  dropNote(id: number): void {
    this.notes = this.notes.filter((n) => n.id !== id);
  }

  private reveal(): void {
    this.revealed++;
    if (this.host.view === 'pill') this.host.pillNoticeUntil = Date.now() + REVEAL_MS;
  }

  /** The recipient's name now, or as it was. */
  nameOf(h: { to: string; toLabel: string }): string {
    const found = findNode(this.host.tree, h.to);
    return found ? recipientLabel(found.session, found.node) : h.toLabel;
  }
}
