import type { State } from '$contract/desk-api';

/**
 * A pulse is an event, not a state. A node pulses once, for a moment, when its
 * state changes to something that is neither «working» nor «needs_attention»
 * (those have their own look). The first time a node is seen it never pulses,
 * so nothing blinks at startup or when a session appears already finished.
 * `prev` is what was seen last time; `next` replaces it and only holds the
 * nodes given now, so a node that leaves the strip and comes back is new.
 */
export function pulseChanges(
  prev: ReadonlyMap<string, State>,
  nodes: readonly { id: string; state: State }[],
): { next: Map<string, State>; pulsed: string[] } {
  const next = new Map<string, State>();
  const pulsed: string[] = [];
  for (const n of nodes) {
    next.set(n.id, n.state);
    const before = prev.get(n.id);
    if (before !== undefined && before !== n.state && n.state !== 'working' && n.state !== 'needs_attention') {
      pulsed.push(n.id);
    }
  }
  return { next, pulsed };
}
