import type { Node, SessionTree } from '$contract/desk-api';
import { t } from '$lib/i18n';
import { flock } from '$lib/pixel/flock.svelte';
import { timeOfDay } from './derive';

/** A session, with when it started if its folder alone does not tell it apart. */
type Named = Pick<SessionTree, 'folder'> & { twin?: string };

/**
 * Marks, in a new tree, the open sessions without a title that share a folder and a tool: they are told apart
 * by the time they started (with the seconds when two started in the same minute). The time, not a
 * number: it does not change when one of them closes.
 */
export function markTwins(sessions: (SessionTree & { twin?: string })[]) {
  const untitled = sessions.filter((s) => !s.ended && !s.title.trim() && s.folder);
  for (const s of untitled) {
    const twins = untitled.filter((o) => o.folder === s.folder && o.harness === s.harness);
    if (twins.length < 2) continue;
    const time = timeOfDay(s.startedAt);
    const tied = twins.filter((o) => timeOfDay(o.startedAt) === time).length > 1;
    const seconds = String(new Date(s.startedAt).getSeconds()).padStart(2, '0');
    s.twin = tied ? `${time}:${seconds}` : time;
  }
}

/** A session's folder as it is shown. */
export function folderLabel(session: Named): string {
  return session.twin ? t('session.since', { folder: session.folder, time: session.twin }) : session.folder;
}

/** Tool and folder. The tool is written only when the bird no longer tells it. */
export function whereLabel(session: SessionTree): string {
  const tool = flock.perProject ? t(`birds.tool.${session.harness}`) : '';
  return [tool, folderLabel(session)].filter(Boolean).join(' · ');
}

// Keep the strip bounded and preserve tree order among the visible birds. `hold`: only these ids,
// while one is being dragged, so none comes in or goes away under the pointer.
export function pillBirds(sessions: SessionTree[], speaking: Record<string, unknown>, hold?: readonly string[]) {
  const birds = sessions.filter(s => !s.ended).flatMap(session =>
    session.nodes.map(node => ({ node, session })));
  const rank = ({ node }: typeof birds[number]) =>
    node.state === 'needs_attention' ? 0 : speaking[node.id] ? 1 :
    node.state === 'working' ? 2 : !node.parentId ? 3 : 4;
  const chosen = new Set(hold ? birds.filter(b => hold.includes(b.node.id)) : [...birds].sort((a,b) => rank(a) - rank(b)).slice(0, 5));
  return { shown: birds.filter(b => chosen.has(b)), extra: birds.length - chosen.size };
}

/** A bird's name in two parts: its session and, for a subagent, its own name ('' for the parent). */
export function birdName(session: SessionTree, node: Node): { session: string; own: string } {
  const name = session.title.trim() ||
    (session.surface === 'cloud' ? [session.folder, t('session.cloudUntitled')].filter(Boolean).join(' · ') : '') ||
    folderLabel(session) || session.harness;
  return { session: name, own: node.parentId ? nodeName(session, node) : '' };
}

export function birdLabel(session: SessionTree, node: Node) {
  const name = birdName(session, node);
  return name.own ? `${name.session} · ${name.own}` : name.session;
}

/** Under a title with the folder: the session and, for a subagent, its task. '' when the folder already says it all. */
export function whoAsks(session: SessionTree, node: Node): string {
  const who = birdLabel(session, node);
  return who === folderLabel(session) ? '' : who;
}

/**
 * A node's name: its own title, else its agent type. A cloud session's parent has no title on this
 * computer (contract 1.9: its hooks carry none) and is named as such instead of "main".
 */
export function nodeName(session: Pick<SessionTree, 'surface'>, node: Node): string {
  const own = node.title.trim();
  if (own) return own;
  if (!node.parentId && session.surface === 'cloud') return t('session.cloudUntitled');
  return node.agentType;
}
