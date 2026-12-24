// A session that closed on an error nobody has read yet (contract 1.16): the daemon keeps it in the
// tree, closed, with the reason on its main agent. It waits for nothing: it is only there to be read.

import type { Attention, Node, SessionTree, Time } from '$contract/desk-api';
import { t } from '$lib/i18n';
import { inMinutes, minutesSince } from './panel';

/** An error the person has read here, by node id. */
export interface ReadError {
  attention: Attention;
  /** When its session closed; null while it was still open. */
  endedAt: Time | null;
}
export type ReadErrors = Readonly<Record<string, ReadError>>;

const errorOf = (n: Node | undefined): Attention | null => (n?.attention?.kind === 'error' ? n.attention : null);

/** The error a closed session's agent ended with, still to be read. */
export function unreadError(session: SessionTree, node: Node, read: ReadErrors): Attention | null {
  return session.ended && !read[node.id] ? errorOf(node) : null;
}

/**
 * What stays of the errors read here after a new tree. The details go on showing one until its session
 * leaves, and one of another computer, whose daemon doesn't know it was read, doesn't come back.
 * It is forgotten when the session went on, or failed again.
 */
export function keepRead(read: ReadErrors, sessions: readonly SessionTree[]): ReadErrors {
  const out: Record<string, ReadError> = {};
  for (const s of sessions) {
    const root = s.nodes.find((n) => n.id === s.rootId);
    const r = root && read[root.id];
    if (!r) continue;
    const now = errorOf(root);
    if (now && now.detail !== r.attention.detail) continue;
    if (s.ended ? r.endedAt && r.endedAt !== root.endedAt : !now || r.endedAt) continue;
    out[root.id] = { ...r, endedAt: s.ended ? root.endedAt : null };
  }
  return out;
}

/** «chiusa», «chiusa dopo un errore, 12 min fa». */
export function closedLine(node: Pick<Node, 'endedAt'>, failed: boolean, now: number): string {
  if (!failed) return t('session.ended');
  const minutes = minutesSince(node.endedAt ?? '', now);
  return minutes ? t('session.endedError', { time: inMinutes(minutes) }) : t('session.endedErrorNow');
}
