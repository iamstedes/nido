// Test fixtures shaped like the contract's example (docs/desk-protocol.md §4).
import type { Answer, Node, SessionTree, Tree } from '$contract/desk-api';

export const T0 = '2026-12-10T14:34:24Z';
export const at = (s: number) => new Date(Date.parse(T0) + s * 1000).toISOString();

export function node(id: string, over: Partial<Node> = {}): Node {
  const parentId = id.includes('/') ? id.slice(0, id.lastIndexOf('/')) : '';
  return {
    id,
    parentId,
    sessionKey: id.split('/')[0],
    depth: id.split('/').length - 1,
    agentType: parentId ? 'general-purpose' : 'main',
    role: parentId ? 'coder' : 'main',
    title: `task ${id}`,
    state: 'working',
    stateSince: T0,
    activity: null,
    attention: null,
    tokens: { input: 1, output: 2, cacheRead: 3, cacheWrite: 4 },
    costUsd: 0.01,
    costExact: true,
    startedAt: T0,
    endedAt: null,
    activeMs: 0,
    ...over,
  };
}

export function session(key: string, nodes: Node[], over: Partial<SessionTree> = {}): SessionTree {
  return {
    key,
    harness: key.startsWith('codex:') ? 'codex' : 'claude',
    surface: 'desktop',
    cwd: '/home/user/dev/example',
    folder: 'example',
    title: '',
    rootId: key,
    startedAt: T0,
    lastActive: T0,
    costUsd: nodes.reduce((a, n) => a + n.costUsd, 0),
    tokens: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 },
    tracking: 'hooks',
    capabilities: { status: true, answer: false, focus: true, copy: true, send: false, choose: false },
    nodes,
    ...over,
  };
}

export function tree(sessions: SessionTree[], over: Partial<Tree> = {}): Tree {
  return {
    server: { version: 'test', apiVersion: '1.1', time: at(10), hooksClaude: 'installed', hooksCodex: 'missing', agents: [{ harness: 'claude', found: true }, { harness: 'codex', found: true }] },
    sessions,
    permissions: [],
    journalSeq: 0,
    pendingRuns: [],
    ...over,
  };
}

/** A markdown answer with every element the inspector draws, to see it in a dev page or a test. Synthetic text. */
export const MARKDOWN_ANSWER = `## Fatto

Il controllo del token ora avviene **dopo** il login, come \`checkToken()\`. Vedi [la nota](https://example.com/nota).

- test: ok
- review:
  - nessun blocco
  - due suggerimenti

1. riavvia il servizio
2. controlla i log

> Attenzione: la sessione scade dopo 15 minuti.

\`\`\`go
func check(t string) bool { return t != "" }
\`\`\`

| File | Righe |
| --- | ---: |
| auth.go | 42 |

---
Fine.`;

/** What GET /desk/v1/nodes/{id}/answer says for `nodeId` (contract 1.1). */
export function answer(nodeId: string, over: Partial<Answer> = {}): Answer {
  return { nodeId, text: MARKDOWN_ANSWER, plain: 'Fatto', complete: true, source: 'hook', at: at(20), ...over };
}
