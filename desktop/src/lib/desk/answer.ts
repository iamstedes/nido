// What the inspector shows as the last answer of a node: the whole answer
// when the daemon has it, the bounded `lastMessage` otherwise. Nothing here
// touches what is read aloud (`plain` stays with the voice layer).

import type { Answer, Node } from '$contract/desk-api';
import type { DeskTransport } from './transport';

export interface AnswerShown {
  /** The text to show. */
  text: string;
  /** `markdown`: read it as markdown. Otherwise it is plain text (the tree's preview). */
  markdown: boolean;
  /** An answer that is not the whole final one: a preview, or cut at 64 KiB. It is labelled "anteprima". */
  preview: boolean;
}

/**
 * What to show for a node: the fetched answer if it has text, else the tree's
 * `lastMessage` as a labelled preview, else nothing. `answer` is null when it
 * was not fetched or the fetch failed.
 */
export function answerShown(answer: Answer | null, lastMessage: string | undefined): AnswerShown | null {
  if (answer && answer.source !== 'none' && answer.text.trim() !== '') {
    return { text: answer.text, markdown: true, preview: answer.source === 'preview' || !answer.complete };
  }
  if (lastMessage && lastMessage.trim() !== '') return { text: lastMessage, markdown: false, preview: true };
  return null;
}

/** The inputs that change the answer. When the key is the same, there is nothing to fetch again. */
export function answerKey(node: Pick<Node, 'id' | 'state' | 'endedAt' | 'lastMessage'>): string {
  return [node.id, node.state, node.endedAt ?? '', node.lastMessage ?? ''].join('\u0000');
}

/**
 * Fetches the answer of a node. Null when the daemon cannot give one (an old
 * daemon without the endpoint, an unknown node, no connection): the caller
 * falls back to the preview.
 */
export async function loadAnswer(transport: Pick<DeskTransport, 'answer'>, nodeId: string): Promise<Answer | null> {
  try {
    const a = await transport.answer(nodeId);
    return a && typeof a.text === 'string' ? a : null;
  } catch {
    return null;
  }
}
