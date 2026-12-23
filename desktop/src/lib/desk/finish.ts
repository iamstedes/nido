import type { SessionTree, State, Time } from '$contract/desk-api';

/** What a session's main agent was doing in the last tree. */
export type Before = ReadonlyMap<string, { state: State; since: Time }>;

/**
 * The sessions that have just given their final answer, by the id of their main agent. Subagents
 * don't count, nor does a session seen for the first time: nothing lights up at startup.
 * A session without hooks (`tracking: seen`) is never «completed»: it goes from work to rest.
 * A cloud session's rest only means that no command runs here, so it says nothing.
 * `lit` holds the finished ones nobody has opened yet; one that works or asks again leaves it.
 */
export function finishChanges(before: Before, lit: readonly string[], sessions: readonly SessionTree[]) {
  const next = new Map<string, { state: State; since: Time }>();
  const finished: string[] = [];
  const still = new Set<string>();
  for (const s of sessions) {
    const root = s.nodes.find((n) => n.id === s.rootId);
    if (!root || s.ended) continue;
    next.set(root.id, { state: root.state, since: root.stateSince });
    if (root.state === 'completed' || root.state === 'idle') still.add(root.id);
    const was = before.get(root.id);
    if (!was || s.surface === 'cloud') continue;
    // A turn shorter than the gap between two trees shows only as a new `stateSince`.
    const answered = root.state === 'completed' && (was.state !== 'completed' || was.since !== root.stateSince);
    const rested = s.tracking === 'seen' && root.state === 'idle' && was.state === 'working';
    if (answered || rested) finished.push(root.id);
  }
  return { next, finished, lit: [...new Set([...lit, ...finished])].filter((id) => still.has(id)) };
}
