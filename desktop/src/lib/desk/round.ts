/**
 * «Giro di risposte»: the requests that wait for the person, one after the other. Pure functions,
 * no DOM and no Svelte (round.test.ts). Round.svelte draws it; nothing here answers anything.
 *
 * What it promises:
 *  - the request on screen changes only when the person moves (next, prev, resume) or after their
 *    own answer went out: a new tree never replaces it (syncRound);
 *  - a request that closed elsewhere or expired stays on screen, marked, until the person moves on;
 *  - positions do not shift: a request keeps its number once seen, only the total grows.
 */
import type { Attention, PermissionRequest, PermissionState, SessionTree, Tree } from '$contract/desk-api';
import { questionView } from './derive';
import { birdLabel, folderLabel } from './pill';
import { attentionTitle, permissionTitle } from './titles';

export interface RoundItem {
  /** The same request in every tree: its id, or what a node asks and since when. */
  key: string;
  nodeId: string;
  kind: Attention['kind'];
  /** The open request the deck can decide (kind permission). */
  requestId?: string;
  /** When it closes by itself (ms): only an open permission request has it. */
  expiresAt: number | null;
  /** Since when it waits (ms). */
  since: number;
  /** Kept here so that they can still be shown once the request has left the tree. */
  folder: string;
  /** The session and, for a subagent, its task: two sessions can share a folder. */
  who: string;
  title: string;
  detail: string;
}

export interface RoundEntry {
  id: number;
  item: RoundItem;
  /** answered: from this round. gone: it stopped waiting without an answer from here. */
  status: 'open' | 'answered' | 'gone';
  /** How the daemon says a gone permission closed, when it said it. */
  closed?: PermissionState;
  /** Its time ran out while the round was on: the tool asks for it now. */
  expired?: boolean;
}

export interface Round {
  entries: RoundEntry[];
  /** The entry on screen. */
  at: number;
  /** The furthest entry shown so far: new requests only go after it. */
  seen: number;
  /** Past the last one: the closing line is on screen, no request. */
  done: boolean;
}

/** An answer already sent to a question that is still in the tree (store.replies). */
type Replies = Record<string, { question: string; detail: string; status: string }>;

const ms = (iso: string): number | null => {
  const v = Date.parse(iso);
  return Number.isFinite(v) ? v : null;
};

/** Nearest deadline first, then the ones without a deadline from the oldest. */
function compare(a: RoundItem, b: RoundItem): number {
  if (a.expiresAt !== null && b.expiresAt !== null) return a.expiresAt - b.expiresAt || a.since - b.since;
  if (a.expiresAt !== null) return -1;
  if (b.expiresAt !== null) return 1;
  return a.since - b.since;
}

/** Everything that waits for the person now, in the order of the round. */
export function roundItems(tree: Tree | null, replies: Replies = {}): RoundItem[] {
  if (!tree) return [];
  const out: RoundItem[] = [];
  for (const session of tree.sessions) {
    if (session.ended) continue;
    const folder = folderLabel(session);
    for (const node of session.nodes) {
      const who = birdLabel(session, node);
      const open = tree.permissions.filter((p) => p.state === 'open' && p.nodeId === node.id);
      for (const p of open) {
        out.push({
          key: `p:${p.id}`, nodeId: node.id, kind: 'permission', requestId: p.id,
          expiresAt: ms(p.expiresAt), since: ms(p.createdAt) ?? 0, folder, who,
          title: permissionTitle(p.tool), detail: p.detail || p.title,
        });
      }
      const a = node.attention;
      if (node.state !== 'needs_attention' || !a) continue;
      if (a.kind === 'permission' && (a.requestId ? open.some((p) => p.id === a.requestId) : open.length)) continue;
      const r = replies[node.id];
      if (a.kind === 'question' && r?.status === 'sent' && r.question === a.title && r.detail === (a.detail ?? '')) continue;
      out.push({
        key: a.requestId ? `p:${a.requestId}` : ['a', node.id, a.kind, node.stateSince, a.title, a.detail].join('\n'),
        nodeId: node.id, kind: a.kind, expiresAt: null, since: ms(node.stateSince) ?? 0, folder, who,
        title: attentionTitle(tree, node), detail: a.detail ?? '',
      });
    }
  }
  return out.sort(compare);
}

/** A round needs at least two requests. */
export function startRound(items: RoundItem[]): Round | null {
  if (items.length < 2) return null;
  return { entries: items.map((item, id) => ({ id, item, status: 'open' })), at: 0, seen: 0, done: false };
}

export const currentEntry = (r: Round): RoundEntry | null => (r.done ? null : (r.entries[r.at] ?? null));
export const openCount = (r: Round): number => r.entries.filter((e) => e.status === 'open').length;

/**
 * Brings a new tree into the round. The entry on screen never changes place or becomes another
 * one. New requests join after everything already seen, in the order of the round.
 */
export function syncRound(r: Round, live: RoundItem[], closed: Record<string, Pick<PermissionRequest, 'state'>> = {}): Round {
  const byKey = new Map(live.map((i) => [i.key, i]));
  const known = new Set(r.entries.map((e) => e.item.key));
  const taken = new Set<string>();
  let entries = r.entries.map((e): RoundEntry => {
    const same = byKey.get(e.item.key);
    if (same) {
      taken.add(same.key);
      if (e.status === 'answered') return e;
      const expired = e.expired || (!!e.item.requestId && !same.requestId);
      // Without its request the tree only has the tool's own words: the title on screen stays.
      return expired ? { id: e.id, item: { ...same, title: e.item.title }, status: 'open', expired } : { id: e.id, item: same, status: 'open' };
    }
    if (e.status !== 'open') return e;
    // An expired request loses its id in the daemon: the tool's own dialog still waits for it.
    const left = e.item.requestId
      ? live.find((i) => !known.has(i.key) && !taken.has(i.key) && i.kind === 'permission' && !i.requestId
          && i.nodeId === e.item.nodeId && i.detail === e.item.detail)
      : undefined;
    if (left) {
      taken.add(left.key);
      return { id: e.id, item: { ...left, title: e.item.title }, status: 'open', expired: true };
    }
    const how = e.item.requestId ? closed[e.item.requestId]?.state : undefined;
    return { ...e, status: 'gone', ...(how ? { closed: how } : {}) };
  });
  const fresh = live.filter((i) => !taken.has(i.key));
  if (fresh.length) {
    let id = Math.max(-1, ...entries.map((e) => e.id));
    const head = entries.slice(0, r.seen + 1);
    const tail = entries.slice(r.seen + 1);
    for (const item of fresh) tail.push({ id: ++id, item, status: 'open' });
    tail.sort((a, b) => compare(a.item, b.item));
    entries = [...head, ...tail];
  }
  return { ...r, entries };
}

const moveTo = (r: Round, at: number): Round => ({ ...r, at, seen: Math.max(r.seen, at), done: false });

/** Whether another open request comes after the one on screen. */
export const hasNext = (r: Round): boolean => r.entries.some((e, i) => i > r.at && e.status === 'open');
export const hasPrev = (r: Round): boolean => r.entries.some((e, i) => i < r.at && e.status === 'open');

/** The next open request; after the last one the round is done (it does not go around again by itself). */
export function next(r: Round): Round {
  const i = r.entries.findIndex((e, n) => n > r.at && e.status === 'open');
  return i < 0 ? { ...r, done: true } : moveTo(r, i);
}

export function prev(r: Round): Round {
  for (let i = r.at - 1; i >= 0; i--) if (r.entries[i].status === 'open') return moveTo(r, i);
  return r;
}

/** From the closing line, back to the first request still open. */
export function resume(r: Round): Round {
  const i = r.entries.findIndex((e) => e.status === 'open');
  return i < 0 ? r : moveTo(r, i);
}

/** The answer to entry `id` went out. Moves on only if that entry is still the one on screen. */
export function answered(r: Round, id: number): Round {
  const out: Round = { ...r, entries: r.entries.map((e) => (e.id === id ? { id: e.id, item: e.item, status: 'answered' } : e)) };
  return currentEntry(r)?.id === id ? next(out) : out;
}

/**
 * Why the deck can't answer this request (a key under round.why), or null when it can. `others`:
 * whether something else waits in the same session.
 */
export function blockedWhy(item: RoundItem, session: SessionTree, others: boolean): 'permission' | 'input' | 'error' | 'waiting' | 'question' | null {
  if (item.kind === 'permission') return item.requestId ? null : 'permission';
  if (item.kind !== 'question') return item.kind;
  const caps = session.capabilities as SessionTree['capabilities'] | undefined; // absent from a 1.0 daemon
  const node = session.nodes.find((n) => n.id === item.nodeId);
  if (caps?.choose === true && questionView(node?.attention)) return null;
  return others && caps?.sendBlock === 'waiting' ? 'waiting' : 'question';
}

/** The line for a request that closed elsewhere or expired while on screen (a key under round.over). */
export function overWhy(e: RoundEntry): 'expired' | 'answered_elsewhere' | 'decided' | 'gone' | null {
  if (e.status === 'gone') {
    if (e.closed === 'answered_elsewhere') return 'answered_elsewhere';
    return e.closed === 'allowed' || e.closed === 'denied' ? 'decided' : 'gone';
  }
  return e.status === 'open' && e.expired ? 'expired' : null;
}
