/**
 * A click counts only on what the person was pointing at.
 *
 * Panels change by themselves (a request arrives, a session closes, an item leaves a list) and by
 * the click just made. The button that comes under a pointer that did not move takes the second
 * half of a double click, or a click meant for what was there before: it could approve the next
 * request, drop a second draft or hand an answer to the wrong session. For a while
 * (AUTO_OPEN_GUARD_MS) such a click is ignored, unless the pointer moves first.
 *
 * App.svelte feeds it, for every view. The keyboard is not its business (a click with no pointer).
 */
import { AUTO_OPEN_GUARD_MS } from './open-guard';

/** Less than this (px) is a hand that shakes, not a move. */
const MOVED_PX = 4;
/** Two clicks this close on a `once` control are one double click. */
export const DOUBLE_CLICK_MS = 500;

export class StillPointer<C> {
  #at = { x: -Infinity, y: -Infinity };
  #over: C | null = null;
  /** Since when `#over` is under a pointer that has not moved. Null: the person went there. */
  #cameAt: number | null = null;
  #clicked: { control: C; at: number } | null = null;

  constructor(private readonly now: () => number = Date.now) {}

  /** The pointer is at x, y, over `control` (null: nothing to press). */
  point(x: number, y: number, control: C | null): void {
    const moved = !(Math.hypot(x - this.#at.x, y - this.#at.y) < MOVED_PX);
    if (moved) this.#cameAt = null;
    else if (control !== this.#over) this.#cameAt = this.now();
    // While something new is under it, moves are measured from where it came: a slow one adds up.
    if (moved || this.#cameAt === null) this.#at = { x, y };
    this.#over = control;
  }

  /** Whether a click there goes through. `once`: a second one right after the first does not. */
  allows(x: number, y: number, control: C, once = false): boolean {
    this.point(x, y, control);
    const now = this.now();
    if (this.#cameAt !== null && now - this.#cameAt < AUTO_OPEN_GUARD_MS) return false;
    const again = once && this.#clicked?.control === control && now - this.#clicked.at < DOUBLE_CLICK_MS;
    this.#clicked = { control, at: now };
    return !again;
  }
}
