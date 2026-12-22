/**
 * The guard of the «giro di risposte». The rules of OpenGuard (time, and for the mouse a move)
 * start again at every request that comes on screen: `arm()`. In a round the next request takes
 * the place of the one just answered, right under a double click or a held key, so there is more:
 *
 *  - the press behind an action must have begun after the wait was over: a key or a button held
 *    down since the previous request answers nothing until it is released and pressed again;
 *  - a click with no press behind it (a screen reader's «activate») follows the time rule only.
 *
 * Held keys are counted here and not only read from `repeat`: not every web view sets it.
 */
import { AUTO_OPEN_GUARD_MS, OpenGuard, type ClickSource } from './open-guard';

/** The click of Space comes with its keyup: one this close to the release belongs to that press. */
const RELEASE_MS = 100;
const ACTS = new Set(['Enter', ' ']);

export class RoundGuard extends OpenGuard {
  readonly #clock: () => number;
  #inner: OpenGuard;
  #armedAt: number;
  #held = new Set<string>();
  #pointerHeld = false;
  /** The last key press began too early, or never ended since the previous request. */
  #staleKey = false;
  #releasedAt = -Infinity;
  #stalePointer = false;
  #last: ClickSource | null = null;

  constructor(now: () => number = Date.now) {
    super(now);
    this.#clock = now;
    this.#inner = new OpenGuard(now);
    this.#armedAt = now();
  }

  /** Another request is on screen (or the same one can now be answered): the wait starts again. */
  arm(): void {
    this.#inner = new OpenGuard(this.#clock);
    this.#armedAt = this.#clock();
    this.#staleKey = this.#held.size > 0;
    this.#stalePointer = this.#pointerHeld;
    this.#last = null;
  }

  get #ready(): boolean {
    return this.#clock() - this.#armedAt >= AUTO_OPEN_GUARD_MS;
  }

  override pointer(e: { clientX: number; clientY: number; pointerType?: string }): void {
    this.#inner.pointer(e);
  }

  pointerDown(): void {
    this.#pointerHeld = true;
    this.#last = 'pointer';
    this.#stalePointer = !this.#ready;
  }

  pointerUp(): void {
    this.#pointerHeld = false;
  }

  keyDown(e: { key: string; repeat: boolean }): void {
    this.#last = 'keyboard';
    if (!ACTS.has(e.key)) return;
    this.#staleKey = e.repeat || this.#held.has(e.key) || !this.#ready;
    this.#held.add(e.key);
  }

  keyUp(e: { key: string }): void {
    if (this.#held.delete(e.key)) this.#releasedAt = this.#clock();
  }

  /** The window lost the focus: the releases happen elsewhere. */
  release(): void {
    this.#held.clear();
    this.#pointerHeld = false;
  }

  override allows(source: ClickSource): boolean {
    // A form sent with the mouse says «keyboard» (it has no click detail): the press tells.
    if (source === 'pointer' || this.#last === 'pointer') return !this.#stalePointer && this.#inner.allows('pointer');
    const pressing = this.#held.size > 0 || this.#clock() - this.#releasedAt <= RELEASE_MS;
    return !(this.#staleKey && pressing) && this.#inner.allows('keyboard');
  }
}
