// The short tour of the first start: it says where things are and rings them. It has no way to send,
// approve or answer, and it never chooses a session: the person does.

import type { Tree } from '$contract/desk-api';
import type { VoiceStatus } from '$lib/voice/voice';
import { pendingQuestion } from './derive';

export type TourStep = 'waiting' | 'permission' | 'send' | 'places' | 'dictation';

/** What the tour uses of the store. */
interface Stage {
  readonly tree: Tree | null;
  readonly voiceStatus: VoiceStatus | null;
  readonly view: string;
  readonly trial: { readonly open: boolean; readonly demo: boolean; exit(): void };
  panelClick: { openOnly: boolean } | null;
  settingsOpen: boolean;
  newSessionOpen: boolean;
  todayOpen: boolean;
  show(id: string | null): void;
}

const KEY = 'nido.tour.done';

function readDone(): boolean {
  try {
    return globalThis.localStorage?.getItem(KEY) === '1';
  } catch {
    return false;
  }
}

export class Tour {
  /** The first start is over and the person has not answered the offer yet. Memory only. */
  offered = $state(false);
  #step = $state<TourStep | null>(null);
  /** Finished or skipped: from then on only the settings start it. */
  #done = readDone();

  constructor(private store: Stage) {}

  /** This build has dictation, ready or to be set up (`off`: it was built without). */
  get dictation(): boolean {
    const stt = this.store.voiceStatus?.stt;
    return stt === 'ready' || stt === 'missing';
  }

  get steps(): TourStep[] {
    return ['waiting', 'permission', 'send', 'places', ...(this.dictation ? ['dictation' as const] : [])];
  }

  get step(): TourStep | null {
    return this.#step === 'dictation' && !this.dictation ? 'places' : this.#step;
  }

  get demo(): boolean {
    return this.store.trial.demo;
  }

  /** What is on screen now. A real request comes first; the demo's are invented and don't count. */
  get showing(): 'offer' | 'step' | 'paused' | null {
    if (this.store.trial.open) return null;
    const { tree } = this.store;
    const request = !this.demo && (!!tree?.permissions.some((p) => p.state === 'open') || !!pendingQuestion(tree));
    if (this.offered) return request ? null : 'offer';
    if (!this.#step) return null;
    return request ? 'paused' : 'step';
  }

  /** The first start has just ended. */
  offer(): void {
    if (!this.#done && !this.#step) this.offered = true;
  }

  /** The person said yes to the offer, or pressed the button in the settings. */
  start(): void {
    if (this.store.trial.open) this.store.trial.exit();
    // The offer is in the pill's quick panel: the tour needs the whole one.
    if (this.offered && this.store.view === 'pill') this.store.panelClick = { openOnly: true };
    this.offered = false;
    this.#step = 'waiting';
  }

  /** One step on or back. The panels close, but a session the person opened stays for the message step. */
  go(by: 1 | -1): void {
    const step = this.step && this.steps[this.steps.indexOf(this.step) + by];
    if (!step) return;
    this.#step = step;
    if (step === 'send') this.store.settingsOpen = this.store.newSessionOpen = this.store.todayOpen = false;
    else this.store.show(null);
  }

  /** Finished, skipped or refused: it does not come back by itself. */
  end(): void {
    this.offered = false;
    this.#step = null;
    this.#done = true;
    try {
      globalThis.localStorage?.setItem(KEY, '1');
    } catch {
      /* no storage: the first start is over anyway, and only it offers the tour */
    }
  }
}
