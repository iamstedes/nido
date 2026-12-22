// «Passaggio di consegne»: the answer of one session becomes a draft for another. Pure
// functions: who can hand to whom, what is reported and how the draft is written. Nothing is
// sent from here; the state is in handoffs.svelte.ts.

import type { Answer, Node, SessionTree, Tree } from '$contract/desk-api';
import { recipientLabel } from '$lib/voice/recipient';
import { numberLocale, t } from '$lib/i18n';
import { answerShown } from './answer';
import { findNode, recipientNode } from './derive';

/** The most a send takes, in UTF-8 bytes, not characters (backend/internal/desk/run/text.go, MaxText). */
export const MAX_TEXT_BYTES = 4000;
/** What a cut handoff leaves free, so the person can add their own words. */
export const ROOM_BYTES = 300;
/** Less than this of a cut answer is not worth reporting. */
const MIN_BODY_BYTES = 200;
const LABEL_MAX = 120;

/** Where a handoff comes from, as it was when its answer was read. */
export interface HandoffSource {
  nodeId: string;
  sessionKey: string;
  label: string;
  subagent: boolean;
  /** Its turn was not over: the answer is of the turn before. */
  busy: boolean;
}

/** The words reported. */
export interface Reported {
  text: string;
  /** Only the tree's bounded `lastMessage` is known, not the final answer. */
  preview: boolean;
  /** The daemon itself holds only the first part (64 KiB). */
  partial: boolean;
  at?: string;
}

/** What the draft keeps about a handoff inside it, shown next to it. */
export interface HandoffOrigin {
  sessionKey: string;
  label: string;
  preview: boolean;
  cut: boolean;
  at?: string;
}

const encoder = new TextEncoder();
export const byteLength = (s: string): number => encoder.encode(s).length;

/** The longest start of `text` within `max` bytes: never half a character, at a space or line end if one is near. */
export function cutToBytes(text: string, max: number): string {
  let used = 0;
  let end = 0;
  for (const ch of text) {
    const n = byteLength(ch);
    if (used + n > max) break;
    used += n;
    end += ch.length;
  }
  if (end >= text.length) return text;
  const head = text.slice(0, end);
  const gap = Math.max(head.lastIndexOf(' '), head.lastIndexOf('\n'));
  return (gap > head.length * 0.9 ? head.slice(0, gap) : head).trimEnd();
}

/** The daemon refuses a text with control characters other than newline and tab: they are dropped here. */
export function cleanText(text: string): string {
  // eslint-disable-next-line no-control-regex
  return text.replace(/\r\n?/g, '\n').replace(/[\x00-\x08\x0b-\x1f\x7f-\x9f]/g, '');
}

function oneLine(label: string): string {
  const s = cleanText(label).replace(/\s+/g, ' ').trim();
  return s.length > LABEL_MAX ? `${s.slice(0, LABEL_MAX - 1).trimEnd()}…` : s;
}

export function sourceOf(tree: Tree | null, nodeId: string): HandoffSource | null {
  const found = findNode(tree, nodeId);
  if (!found) return null;
  const { node, session } = found;
  return {
    nodeId,
    sessionKey: session.key,
    label: oneLine(recipientLabel(session, node)),
    subagent: recipientNode(session, node).id !== node.id,
    busy: !session.ended && (node.state === 'working' || node.state === 'needs_attention'),
  };
}

/** The final answer if the daemon has one, else the preview, called so; null: nothing to report. */
export function reportedOf(answer: Answer | null, node: Pick<Node, 'lastMessage'> | undefined): Reported | null {
  const shown = answerShown(answer, node?.lastMessage);
  const text = shown ? cleanText(shown.text).trim() : '';
  if (!shown || !text) return null;
  const final = shown.markdown && answer?.source !== 'preview';
  return { text, preview: !final, partial: final && !answer?.complete, at: shown.markdown ? answer?.at : undefined };
}

export interface HandoffTarget {
  nodeId: string;
  node: Node;
  session: SessionTree;
  label: string;
}

/**
 * Who receives a handoff dropped on `onto`: that session's main agent, as for every text. Null
 * for the source's own session, a closed one or an unknown one.
 */
export function targetOf(tree: Tree | null, fromSession: string, onto: string | null): HandoffTarget | null {
  const found = findNode(tree, onto);
  if (!found || found.session.ended || found.session.key === fromSession) return null;
  const node = recipientNode(found.session, found.node);
  return { nodeId: node.id, node, session: found.session, label: recipientLabel(found.session, node) };
}

/** `next` in the order last shown, the new ones after: the daemon's order follows who worked last. */
export function keepTargets(shown: readonly string[], next: HandoffTarget[]): HandoffTarget[] {
  const at = (h: HandoffTarget) => (shown.includes(h.nodeId) ? shown.indexOf(h.nodeId) : shown.length);
  return [...next].sort((a, b) => at(a) - at(b));
}

export function targetsFor(tree: Tree | null, fromSession: string): HandoffTarget[] {
  return (tree?.sessions ?? []).flatMap((s) => targetOf(tree, fromSession, s.rootId) ?? []);
}

/**
 * Whether «Quando finisce…» can be armed on a session. `idle`: no turn is under way. `noEnd`:
 * its end of turn never reaches Nidō (a cloud session, or one found open whose hooks have not
 * spoken yet), so it would wait for ever.
 */
export function armBlock(session: SessionTree): 'idle' | 'noEnd' | null {
  const root = session.nodes.find((n) => n.id === session.rootId) ?? session.nodes[0];
  if (session.ended || (root?.state !== 'working' && root?.state !== 'needs_attention')) return 'idle';
  return session.surface === 'cloud' || session.tracking === 'seen' ? 'noEnd' : null;
}

/**
 * The draft: where the text comes from, then the text between two lines of its own, so the
 * recipient reads it as material and not as the person's words. The closing line never appears
 * in the reported text (a number is added until it does not). An answer that does not fit in
 * `max` bytes is cut, and the draft says so. Null when not even a useful part fits.
 */
export function composeHandoff(from: HandoffSource, said: Reported, max = MAX_TEXT_BYTES): { text: string; cut: boolean } | null {
  const what = said.preview ? 'preview' : 'answer';
  const name = t(`handoff.text.${what}Name`);
  let mark = name;
  for (let n = 2; said.text.toUpperCase().includes(mark); n++) mark = `${name} ${n}`;
  const who = t(from.subagent ? 'handoff.text.subagent' : 'handoff.text.session', { source: from.label });
  const intro = [
    t(from.busy ? 'handoff.text.busy' : 'handoff.text.done', { who }),
    t(`handoff.text.${what}Intro`),
    t('handoff.text.material'),
  ].join(' ');
  const wrap = (body: string, note: string) =>
    `${intro}\n\n--- ${t('handoff.text.begin')} ${mark} ---\n${body}\n--- ${t('handoff.text.end')} ${mark} ---\n${note ? `${note}\n` : ''}\n`;

  const whole = wrap(said.text, said.partial ? t('handoff.text.partial') : '');
  if (byteLength(whole) <= max) return { text: whole, cut: said.partial };

  const total = said.text.length.toLocaleString(numberLocale());
  const note = (shown: number) =>
    t('handoff.text.cut', { shown: shown.toLocaleString(numberLocale()), total: said.partial ? t('handoff.text.over', { n: total }) : total });
  const body = cutToBytes(said.text, max - ROOM_BYTES - byteLength(wrap('', note(said.text.length))));
  if (byteLength(body) < MIN_BODY_BYTES) return null;
  return { text: wrap(body, note(body.length)), cut: true };
}
