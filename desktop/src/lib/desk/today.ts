// «Oggi»: the events worth a look, out of all those the daemon holds. Only what the events carry.

import type { JournalEvent, JournalKind } from '$contract/desk-api';
import { historyRows, type HistoryRow } from './derive';

/** Steps inside a turn: they stay in the whole list, one click away. */
const MINOR: readonly JournalKind[] = ['subagent_started', 'subagent_done', 'attention_cleared'];

/**
 * The main events, the newest first. A permission and its outcome are one row: what was asked, with
 * the outcome and its time. It stands where it was closed: that is the news. With no request among the
 * events (asked before the period) the outcome speaks for itself; a permission still open keeps its place.
 */
export function mainRows(events: readonly JournalEvent[]): HistoryRow[] {
  const isAsk = (e: JournalEvent) => e.kind === 'needs_you' && e.reason === 'permission';
  const asks = new Map(events.filter((e) => isAsk(e) && e.requestId).map((e) => [e.requestId, e]));
  const closed = new Set(events.filter((e) => e.kind === 'permission_closed' && e.requestId).map((e) => e.requestId));
  const main = events.filter((e) => !MINOR.includes(e.kind) && !(isAsk(e) && closed.has(e.requestId)));
  const bySeq = new Map(main.map((e) => [e.seq, e]));
  return historyRows({ events: main }).map((r) => {
    const e = bySeq.get(r.seq)!;
    const ask = isAsk(e) ? e : e.kind === 'permission_closed' && e.requestId ? asks.get(e.requestId) : undefined;
    return ask ? { ...r, project: ask.folder || r.project, text: ask.detail || ask.title || r.text } : r;
  });
}
