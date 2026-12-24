// What the panel of one agent says first, in few words (docs/DESIGN-RULES.md §6).

import type { Node, SessionTree } from '$contract/desk-api';
import { formatDuration } from './derive';
import { folderLabel } from './pill';
import { t } from '$lib/i18n';

/** «al lavoro da 6 min», «ti aspetta da poco», «finito». In minutes: seconds would tick next to the title. */
export function stateLine(node: Pick<Node, 'state' | 'stateSince'>, now: number): string {
  const state = t(`state.${node.state}`);
  if (node.state !== 'working' && node.state !== 'needs_attention') return state;
  const minutes = minutesSince(node.stateSince, now);
  if (minutes === null) return state;
  if (minutes < 1) return t('inspector.sinceJustNow', { state });
  return t('inspector.since', { state, time: inMinutes(minutes) });
}

/** Whole minutes from a time to now; null when it isn't one. */
export function minutesSince(at: string, now: number): number | null {
  const since = Date.parse(at);
  return Number.isFinite(since) ? Math.floor(Math.max(0, now - since) / 60_000) : null;
}

/** «12 min», «3 h 05 min». */
export const inMinutes = (n: number): string => (n < 60 ? t('inspector.minutes', { n }) : formatDuration(n * 60_000));

/**
 * The session's folder, when no other open session has the same one: enough to name a recipient.
 * The folder itself, not its label: two twins have a time in theirs (markTwins) and would look apart.
 */
export function shortName(sessions: SessionTree[], session: SessionTree): string | null {
  const name = session.folder;
  return name && !sessions.some((s) => s.key !== session.key && !s.ended && s.folder === name) ? name : null;
}

/** It waits for one of the answers shown above the text field: a second field would only confuse. */
export function hasOwnAnswers(node: Node): boolean {
  return node.state === 'needs_attention' && (node.attention?.kind === 'question' || node.attention?.kind === 'permission');
}
