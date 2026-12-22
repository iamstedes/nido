// What the session list shows at once and what waits behind a click (docs/DESIGN-RULES.md §6).

import type { Node, SessionTree, State } from '$contract/desk-api';
import { t } from '$lib/i18n';

/** The subagents always in sight (`needed`), and the others, behind one line. */
export function splitSubagents(session: SessionTree, needed: (n: Node) => boolean): { shown: Node[]; rest: Node[] } {
  const subs = session.nodes.filter((n) => n.parentId);
  return { shown: subs.filter(needed), rest: subs.filter((n) => !needed(n)) };
}

const ORDER: State[] = ['working', 'completed', 'idle'];

/** «3 subagenti: 2 al lavoro, 1 finito»; «Altri 2 subagenti, al lavoro» when they all do the same. */
export function restLine(rest: Node[], others: boolean): string {
  const head = t(`node.${others ? 'others' : 'subs'}${rest.length === 1 ? 'One' : 'Many'}`, { n: rest.length });
  const word = (s: State, n: number, counted: boolean) =>
    s === 'completed' && n > 1 ? t(counted ? 'node.doneMany' : 'node.doneAll', { n }) : `${counted ? `${n} ` : ''}${t(`state.${s}`)}`;
  const parts = ORDER.map((s) => ({ s, n: rest.filter((x) => x.state === s).length })).filter((p) => p.n);
  if (parts.length === 1) return `${head}, ${word(parts[0].s, parts[0].n, false)}`;
  return `${head}: ${parts.map((p) => word(p.s, p.n, true)).join(', ')}`;
}
