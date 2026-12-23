// What the Touch Bar shows (docs/touch-bar.md): one agent and, when it asks for a permission, its two
// answers. Pure functions; TouchBar.svelte sends the result to the core, which only draws it.

import type { Node, PermissionRequest, SessionTree, Tree } from '$contract/desk-api';
import { poseFor } from '$lib/pixel/avatar';
import type { Theme } from '$lib/theme.svelte';
import { t } from '$lib/i18n';
import { findNode, permissionFor, secondsLeft } from './derive';
import { stateLine } from './panel';
import { birdName } from './pill';
import { attentionTitle } from './titles';

/** What the core draws. The request's id travels with the buttons: a touch answers the one that was drawn. */
export interface TouchBarView {
  /** The bird, a PNG in base64, 80 × 60 pixels (40 × 30 points). */
  bird: string;
  name: string;
  line: string;
  lineColor: string;
  ask: { id: string; approve: string; deny: string; fill: string; ink: string; enabled: boolean } | null;
  /** In place of the buttons when nothing is asked. */
  count: string;
}

export interface TouchBarAnswer {
  id: string;
  decision: 'allow' | 'deny';
}

/**
 * The state colours of themes.css. The Touch Bar is always black: Paper's are made for a light ground and
 * can't be read there, so it takes Essential's. touch-bar.test.ts keeps them equal to the file.
 */
const essential = { ok: '#ffffff', orange: '#ff7a1a', done: '#8f8f8f', muted: '#8f8f8f', err: '#ff8a8a', main: '#ffffff', 'on-main': '#000000' };
export const BAR_COLOURS: Record<Theme, typeof essential> = {
  essenziale: essential,
  carta: essential,
  tramonto: { ok: '#6ff0c0', orange: '#ffc53d', done: '#ffffff', muted: '#c9bef5', err: '#ffc0ca', main: '#ffc53d', 'on-main': '#241546' },
};

export function stateColour(node: Pick<Node, 'state' | 'attention'>, theme: Theme): string {
  const c = BAR_COLOURS[theme];
  switch (node.state) {
    case 'needs_attention': return node.attention?.kind === 'error' ? c.err : c.orange;
    case 'working': return c.ok;
    case 'completed': return c.done;
    default: return c.muted;
  }
}

export interface Shown {
  node: Node;
  session: SessionTree;
  request?: PermissionRequest;
}

/**
 * The agent on the bar. A permission comes first: the one of the agent open in the pill, else the oldest.
 * Then the agent open in the pill; then who waits, who works or has just finished, the most recent.
 * Among equals the one already shown stays, so nothing changes under the eyes without a reason.
 */
export function barNode(tree: Tree | null, selected: string | null, before: string | null, now: number): Shown | null {
  if (!tree) return null;
  const all = tree.sessions.filter((s) => !s.ended).flatMap((session) => session.nodes.map((node) => ({ node, session })));
  const open = (node: Node) => {
    const p = permissionFor(tree, node);
    return p && p.state === 'open' && secondsLeft(p, now) > 0 ? p : undefined;
  };
  const chosen = all.find((x) => x.node.id === selected);
  const asked = chosen && open(chosen.node);
  if (chosen && asked) return { ...chosen, request: asked };
  for (const p of tree.permissions) {
    const x = all.find(({ node }) => node.id === p.nodeId);
    if (x && open(x.node)?.id === p.id) return { ...x, request: p };
  }
  if (chosen) return chosen;
  const rank = (node: Node) => {
    if (node.state === 'needs_attention') return 0;
    if (node.state === 'working' || poseFor(node, now) === 'cheer') return 1;
    return node.parentId ? 3 : 2;
  };
  const best = Math.min(...all.map((x) => rank(x.node)));
  const top = all.filter((x) => rank(x.node) === best);
  return top.find((x) => x.node.id === before) ?? top[0] ?? null;
}

export function barView(
  tree: Tree,
  shown: Shown,
  opts: { now: number; theme: Theme; bird: string; sending: boolean; note: string },
): TouchBarView {
  const { node, session, request } = shown;
  const name = birdName(session, node);
  const asks = node.state === 'needs_attention' ? attentionTitle(tree, node, request) : '';
  const detail = request?.detail ?? '';
  const open = tree.sessions.filter((s) => !s.ended).length;
  const c = BAR_COLOURS[opts.theme];
  return {
    bird: opts.bird,
    name: name.own ? `${name.session} · ${name.own}` : name.session,
    // One line, whatever the text has inside.
    line: (opts.note || [asks, detail].filter(Boolean).join(': ') || stateLine(node, opts.now)).replace(/\s+/g, ' ').trim(),
    lineColor: stateColour(node, opts.theme),
    ask: request
      ? { id: request.id, approve: t('permission.approve'), deny: t('permission.deny'), fill: c.main, ink: c['on-main'], enabled: !opts.sending }
      : null,
    count: t(open === 1 ? 'touchBar.sessionsOne' : 'touchBar.sessionsMany', { n: open }),
  };
}

/** The request a touch was drawn for, if it is still open. Never another one. */
export function answered(tree: Tree | null, a: TouchBarAnswer): PermissionRequest | undefined {
  const p = tree?.permissions.find((x) => x.id === a.id && x.state === 'open');
  return p && findNode(tree, p.nodeId) ? p : undefined;
}
