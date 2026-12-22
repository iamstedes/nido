/**
 * Protects the answers that go out with one click from a click that was not meant for them.
 *
 * The pill opens by itself when a session asks something, at the top centre of the screen,
 * where the pointer often is. A click that was already on its way to something else would land
 * on an option and answer Claude. The guard ignores such a click. Two rules, both needed for a
 * click of the mouse:
 *
 *  - at least AUTO_OPEN_GUARD_MS have passed since the pill opened by itself;
 *  - the pointer moved inside the panel after it opened (a pointer that was already resting
 *    there, or that only seems to arrive because the layout changed under it, does not count).
 *
 * The keyboard (Enter or Space on an option that has the focus) follows the time rule only.
 * A panel the person opened (a click or a key) has no guard of its own, but a request that arrives
 * while it is open takes the place of something else there: ArrivalGuard.
 */
export const AUTO_OPEN_GUARD_MS = 400;
/** A pointer must travel this far (px) between two events to count as moved. */
const MOVED_PX = 3;

export type ClickSource = 'pointer' | 'keyboard';

export class OpenGuard {
  #openedAt: number;
  #moved = false;
  #first: { x: number; y: number } | null = null;

  constructor(private readonly now: () => number = Date.now) {
    this.#openedAt = now();
  }

  /** The pointer entered, moved or touched inside the panel. */
  pointer(e: { clientX: number; clientY: number; pointerType?: string }): void {
    if (this.#moved) return;
    // A finger or a pen has no hover: touching the panel is already deliberate.
    if (e.pointerType && e.pointerType !== 'mouse') {
      this.#moved = true;
      return;
    }
    if (!this.#first) {
      this.#first = { x: e.clientX, y: e.clientY };
      return;
    }
    if (Math.hypot(e.clientX - this.#first.x, e.clientY - this.#first.y) >= MOVED_PX) this.#moved = true;
  }

  /** Whether an action asked right now goes through. */
  allows(source: ClickSource): boolean {
    if (this.now() - this.#openedAt < AUTO_OPEN_GUARD_MS) return false;
    return source === 'keyboard' || this.#moved;
  }
}

/** For a request that just arrived in a panel already open: the time rule only, for mouse and keyboard. */
export class ArrivalGuard extends OpenGuard {
  override allows(_source?: ClickSource): boolean {
    return super.allows('keyboard');
  }
}

/** A click event comes from the keyboard when it has no pointer behind it (detail is 0). */
export function sourceOf(e: { detail: number }): ClickSource {
  return e.detail === 0 ? 'keyboard' : 'pointer';
}

/** How long the sign of an ignored click stays (the «cambio di stato» duration of DESIGN-RULES). */
export const IGNORED_SIGN_MS = 260;

/**
 * Runs `act` unless the guard ignores this click. An ignored click sends nothing and calls
 * `ignored` instead, so the control can show it was heard (a short shake or border, and a
 * line for screen readers). Without a guard (a panel the person opened) it always runs.
 */
export function guarded(guard: OpenGuard | null | undefined, source: ClickSource, ignored: () => void, act: () => void): boolean {
  if (guard && !guard.allows(source)) {
    ignored();
    return false;
  }
  act();
  return true;
}
