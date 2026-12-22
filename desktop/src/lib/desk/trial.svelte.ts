// The live part of the «Prova guidata»: it watches the person's normal actions and says what it
// saw. It has no way to send, approve or answer: it never calls the transport or the voice.
// A step is «riuscita» only after the person said how it went.

import type { PermissionRequest, SessionTree, Surface, Tree } from '$contract/desk-api';
import { findNode } from './derive';
import { folderLabel } from './pill';
import type { Draft, SendOutcome } from './store.svelte';
import {
  blockFact, cleanEnv, cleanResult, nextStep, parseResults, readSystem, report,
  type Env, type Fact, type Outcome, type Results, type Said, type StepId, type System,
} from './trial';

/** What the trial reads of the store. Read only, on purpose. */
interface Watched {
  readonly tree: Tree | null;
  readonly draft: Draft | null;
  readonly sending: boolean;
  readonly selected: string | null;
  readonly settings: { daemonMode: string } | null;
}

/** The question on screen, one at a time, and its answers. */
export const ASKS = {
  yours: ['yours', 'wrongKind', 'notYours'],
  permission: ['didIt', 'didNot'],
  answer: ['rightAnswer', 'wrongAnswer', 'noAnswer'],
  options: ['sameOptions', 'otherOptions'],
  arrived: ['once', 'twice', 'never'],
  other: ['otherNone', 'otherGot'],
  switched: ['switched', 'notSwitched'],
  copied: ['noteLimit', 'retry'],
} as const;
export type Ask = keyof typeof ASKS;
export type Choice = (typeof ASKS)[Ask][number];

/** What the person can say when a step does not work, before or without Nidō seeing anything. */
export const PROBLEMS = {
  see: ['notShown', 'something'],
  permission: ['notShown', 'noEffect', 'something'],
  question: ['notShown', 'noEffect', 'something'],
  send: ['noEffect', 'something'],
  focus: ['something'],
} as const satisfies Record<StepId, readonly Said[]>;

export const WINDOWS = ['windowRight', 'windowOther', 'windowNone', 'windowUnsure'] as const;

const KEY = 'nido.trial';
const isOpen = (s: SessionTree) => s.harness === 'claude' && !s.ended && s.surface !== 'cloud';

interface Question {
  sessionKey: string;
  canChoose: boolean;
  sent: boolean;
  gone: boolean;
}

function readSaved(): Results {
  try {
    return parseResults(globalThis.localStorage?.getItem(KEY));
  } catch {
    return {};
  }
}

export class Trial {
  open = $state(false);
  /** Finished steps: codes only (trial.ts). All that is written on this computer. */
  results = $state.raw<Results>(readSaved());
  /** A step being tried again from the summary. */
  #redo = $state<StepId | null>(null);
  ask = $state<Ask | null>(null);
  /** The last thing worth saying while waiting: why what just happened does not count. */
  note = $state<Fact | 'daemonChanged' | null>(null);
  /** The new session, by name: on screen only, never in the results. */
  found = $state('');
  foundSurface = $state<Surface>('unknown');

  // What was seen in this step. Memory only: ids never leave this object.
  #about: { key: string; surface: Surface; claude: string; hooks: boolean } | null = null;
  #facts: Fact[] = [];
  #said: Said[] = [];
  #missed = new Set<Fact>();
  #known: Set<string> | null = null;
  #questions = new Map<string, Question>();
  /** The window was left while a draft was ready. */
  #away = false;
  /** Whether the step is being tried on the demo; null: no tree looked at yet. */
  #onDemo: boolean | null = null;
  #system: System = 'unknown';
  #app = '';

  constructor(private store: Watched, private appVersion: () => Promise<string> = async () => '') {}

  /** The step on screen; null: the summary. */
  get step(): StepId | null {
    return this.#redo ?? nextStep(this.results);
  }

  get started(): boolean {
    return Object.keys(this.results).length > 0;
  }

  /**
   * What is on screen comes from the tree, so the tree says whether it is the demo: the settings
   * change before the new daemon answers, and count only while there is no tree.
   */
  get demo(): boolean {
    const server = this.store.tree?.server;
    return server ? server.version === 'mock' : this.store.settings?.daemonMode === 'mock';
  }

  get report(): string {
    return report(this.results);
  }

  /** Only from the settings' button: nothing else opens the trial. */
  async start(over = false): Promise<void> {
    if (over) this.#save({});
    this.#redo = null;
    this.#reset();
    this.open = true;
    this.look();
    this.#system = await readSystem();
    this.#app = await this.appVersion().catch(() => '');
  }

  /** Leaves; the finished steps stay for the next time. */
  exit(): void {
    this.open = false;
    this.#redo = null;
    this.#reset();
  }

  redo(step: StepId): void {
    this.#redo = step;
    this.#reset();
    this.look();
  }

  skip(): void {
    this.#finish('skipped');
  }

  /** «Non funziona»: the person says what, Nidō adds what it had seen. */
  problem(why: Said): void {
    if (!this.#about) this.#aboutSelected();
    const asked = [...this.#questions.values()];
    if (asked.length) this.#facts.push('questionSeen');
    if (asked.some((q) => q.sent)) this.#facts.push('answerSent');
    if (!this.#about && asked.length) this.#remember(asked[asked.length - 1].sessionKey);
    this.#facts = [...this.#facts, ...this.#missed];
    this.#said.push(why);
    this.#finish('failed', why);
  }

  /** The last step has nothing Nidō can check: the person says which window came forward. */
  window(said: (typeof WINDOWS)[number]): void {
    this.#aboutSelected();
    this.#said.push(said);
    if (said === 'windowRight') this.#finish('ok');
    else this.#finish(said === 'windowUnsure' ? 'limit' : 'failed', said);
  }

  answer(c: Choice): void {
    if (!this.ask) return;
    if (c === 'notYours' || c === 'retry') return this.#again();
    if (c === 'noteLimit') return this.#finish('limit', 'copied');
    this.#said.push(c);
    switch (c) {
      case 'yours': case 'didIt': case 'rightAnswer': return this.#finish('ok');
      case 'sameOptions': return this.#finish('limit', 'readOnly');
      case 'once': this.ask = 'other'; return;
      case 'otherNone':
        if (!this.#facts.includes('switchedSeen')) { this.ask = 'switched'; return; }
        return this.#sendDone();
      case 'switched': return this.#sendDone();
      case 'notSwitched': return this.#finish('incomplete', c);
      default: return this.#finish('failed', c);
    }
  }

  // ------------------------------------------------------------ what the store tells

  /** A new tree, or a tick. */
  look(): void {
    const tree = this.store.tree;
    if (!this.open || !tree) return;
    // Demo and real daemon never mix in one step: what was seen on the other one is dropped, and
    // the sessions of this first tree are the ones already there. A restart of the same one is no change.
    const changed = this.#onDemo !== null && this.#onDemo !== this.demo;
    this.#onDemo = this.demo;
    if (changed) {
      this.#reset();
      this.note = 'daemonChanged';
    }
    if (!this.store.sending && !this.store.draft?.text.trim()) this.#away = false;
    if (this.#about) this.#remember(this.#about.key);
    // The panel is closed again by the time the person answers.
    if (this.step === 'focus') this.#aboutSelected();
    // The first hook often comes after the session itself.
    if (this.ask === 'yours') this.#facts = this.#appeared();
    if (this.ask) return;
    if (this.step === 'see') this.#lookForSession(tree);
    else if (this.step === 'question') this.#lookForQuestions(tree);
  }

  /** A permission closed: only a decision taken in Nidō counts. */
  onPermission(p: PermissionRequest): void {
    if (!this.#watching('permission') || p.harness !== 'claude' || p.state === 'open') return;
    const decided = p.state === 'allowed' || p.state === 'denied';
    if (decided && (p.decidedBy === 'deck' || p.decidedBy === 'voice')) {
      this.#remember(p.sessionKey);
      this.#askNow('permission', [p.state === 'allowed' ? 'allowedHere' : 'deniedHere']);
    } else this.#miss(p.state === 'expired' ? 'expired' : 'permissionElsewhere');
  }

  /** An answer to a question went (or did not go) from Nidō. */
  onAnswer(nodeId: string, question: string, detail: string, sent: boolean): void {
    if (!this.#watching('question')) return;
    const q = this.#questions.get(this.#questionKey(nodeId, question, detail));
    if (!q) return;
    if (!sent) return this.#miss('answerRefused');
    q.sent = true;
    this.note = 'answerSent';
    this.look();
  }

  /** The person pressed «Invia». Sent is not arrived: the person is always asked. */
  onSend(draft: Draft | null, r: SendOutcome): void {
    const away = this.#away;
    this.#away = false;
    const tree = this.store.tree;
    const s = findNode(tree, draft?.nodeId ?? null)?.session;
    if (!this.#watching('send') || !tree || s?.harness !== 'claude') return;
    if (r.kind === 'copied') {
      this.#remember(s.key);
      return this.#askNow('copied', ['copied', ...blockFact(s.capabilities?.sendBlock)]);
    }
    if (r.kind !== 'sent' && r.kind !== 'unconfirmed') return this.#miss('notSent');
    if (tree.sessions.filter(isOpen).length < 2) return this.#miss('oneOpen');
    this.#remember(s.key);
    this.#askNow('arrived', [
      'twoOpen', ...(away ? ['switchedSeen' as const] : []), r.kind === 'sent' ? 'accepted' : 'unconfirmed',
      s.capabilities?.sendVia === 'inbox' ? 'viaInbox' : 'viaRun',
    ]);
  }

  /** Nidō's window lost the focus. */
  left(): void {
    if (this.#watching('send') && this.store.draft?.text.trim()) this.#away = true;
  }

  // ------------------------------------------------------------ inside

  #watching(step: StepId): boolean {
    return this.open && this.step === step && !this.ask;
  }

  #lookForSession(tree: Tree): void {
    // The sessions there at the start of the step prove nothing.
    if (!this.#known) {
      this.#known = new Set(tree.sessions.map((s) => s.key));
      return;
    }
    const s = tree.sessions.find((x) => isOpen(x) && !this.#known!.has(x.key));
    if (!s) return;
    this.#known.add(s.key);
    this.#remember(s.key);
    this.found = folderLabel(s);
    this.#askNow('yours', this.#appeared());
  }

  #appeared = (): Fact[] => ['appeared', this.#about?.hooks ? 'withHooks' : 'withoutHooks'];

  #questionKey = (...parts: string[]) => parts.join('\n');

  #lookForQuestions(tree: Tree): void {
    const now = new Set<string>();
    for (const s of tree.sessions.filter(isOpen)) {
      for (const n of s.nodes) {
        if (n.state !== 'needs_attention' || n.attention?.kind !== 'question') continue;
        const key = this.#questionKey(n.id, n.attention.title, n.attention.detail ?? '');
        now.add(key);
        const q = this.#questions.get(key);
        const canChoose = s.capabilities?.choose === true || (!!q && !q.gone && q.canChoose);
        // Asked again with the same words: a new question.
        if (!q || q.gone) this.#questions.set(key, { sessionKey: s.key, canChoose, sent: false, gone: false });
        else q.canChoose = canChoose;
      }
    }
    for (const [key, q] of this.#questions) {
      if (now.has(key)) continue;
      const open = tree.sessions.some((s) => s.key === q.sessionKey && !s.ended);
      if (open && q.sent) {
        this.#remember(q.sessionKey);
        return this.#askNow('answer', ['questionSeen', 'answerSent', 'questionClosed']);
      }
      if (open && !q.canChoose) {
        this.#remember(q.sessionKey);
        return this.#askNow('options', ['questionSeen', 'readOnly']);
      }
      // Kept, not forgotten: the outcome of an answer from here may come after the tree.
      if (open && !q.gone) this.#miss('questionElsewhere');
      q.gone = true;
    }
  }

  #sendDone(): void {
    if (this.#facts.includes('unconfirmed')) this.#finish('incomplete', 'unconfirmed');
    else this.#finish('ok');
  }

  #miss(f: Fact): void {
    this.#missed.add(f);
    this.note = f;
  }

  #askNow(ask: Ask, facts: Fact[]): void {
    this.#facts = facts;
    this.note = null;
    this.ask = ask;
  }

  #aboutSelected(): void {
    const s = findNode(this.store.tree, this.store.selected)?.session;
    if (s?.harness === 'claude') this.#remember(s.key);
  }

  /** The kind of session and its version: read again while it is there, the first tree may not know them yet. */
  #remember(key: string): void {
    const s = this.store.tree?.sessions.find((x) => x.key === key);
    if (!s) return;
    this.#about = { key, surface: s.surface, claude: s.agentVersion ?? '', hooks: s.tracking === 'hooks' };
    this.foundSurface = s.surface;
  }

  #env(): Env {
    const server = this.store.tree?.server;
    return cleanEnv({
      demo: this.demo, system: this.#system, app: this.#app, daemon: server?.version, hooks: server?.hooksClaude,
      claude: this.#about?.claude || server?.agents?.find((a) => a.harness === 'claude')?.version,
    });
  }

  #finish(outcome: Outcome, why?: Fact | Said): void {
    const step = this.step;
    if (!step) return;
    const skipped = outcome === 'skipped';
    const r = cleanResult({
      outcome, why, facts: skipped ? [] : this.#facts, said: skipped ? [] : this.#said,
      surface: this.#about?.surface, env: this.#env(),
    });
    if (r) this.#save({ ...this.results, [step]: r });
    this.#redo = null;
    this.#reset();
    this.look();
  }

  /** Same step, from the beginning; the sessions already refused stay known. */
  #again(): void {
    const known = this.#known;
    const missed = this.#missed;
    this.#reset();
    this.#known = known;
    this.#missed = missed;
  }

  #reset(): void {
    this.ask = this.note = this.#about = this.#known = null;
    this.#onDemo = this.store.tree ? this.demo : null;
    this.found = '';
    this.#facts = [];
    this.#said = [];
    this.#missed = new Set();
    this.#questions = new Map();
    this.#away = false;
  }

  #save(results: Results): void {
    this.results = results;
    try {
      if (Object.keys(results).length) globalThis.localStorage?.setItem(KEY, JSON.stringify(results));
      else globalThis.localStorage?.removeItem(KEY);
    } catch {
      /* no storage: the trial lasts until Nidō closes */
    }
  }
}
