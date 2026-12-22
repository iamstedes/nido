// Titles the app writes in its own language. The daemon stays neutral
// about language (its titles are English, "run this command?"): the app
// composes the sentence from the tool and shows the detail under it. The
// daemon's title is the last resort.

import type { Node, PermissionRequest, Tree } from '$contract/desk-api';
import { t } from '$lib/i18n';

/** The title the daemon gives a failed turn (StopFailure). */
const DAEMON_TURN_FAILED = 'the turn failed';

const KIND: Record<string, string> = {
  // Claude Code
  Bash: 'command', BashOutput: 'command', KillShell: 'command', PowerShell: 'command',
  Edit: 'edit', MultiEdit: 'edit', Write: 'edit', NotebookEdit: 'edit',
  Read: 'read', Glob: 'read', Grep: 'read', LS: 'read',
  WebFetch: 'fetch', WebSearch: 'search',
  Task: 'agent', Agent: 'agent',
  // Codex
  shell: 'command', exec_command: 'command', local_shell: 'command', unified_exec: 'command',
  apply_patch: 'edit',
};

/**
 * "Vuole eseguire un comando", from the tool that asks; without a tool, a
 * generic Italian title.
 */
export function permissionTitle(tool: string | undefined): string {
  if (!tool) return t('permissionTitle.generic');
  const kind = KIND[tool];
  if (kind) return t(`permissionTitle.${kind}`);
  const mcp = tool.match(/^mcp__(.+?)__(.+)$/);
  if (mcp) return t('permissionTitle.mcp', { server: mcp[1], tool: mcp[2] });
  return t('permissionTitle.other', { tool });
}

/** The title of what a node waits for: in Italian for a permission, as it came for a question. */
export function attentionTitle(tree: Tree | null, node: Node, request?: PermissionRequest): string {
  const a = node.attention;
  if (!a) return '';
  // The daemon's one error title is English ("the turn failed"): written here in Italian.
  if (a.kind === 'error' && a.title === DAEMON_TURN_FAILED) return t('errorTitle.turn');
  // A question or an input: its text is the agent's own words, shown as they are.
  if (a.kind !== 'permission') return a.title || t(`attention.${a.kind}`);
  const p = request ?? tree?.permissions.find((x) => x.id === a.requestId || (!a.requestId && x.nodeId === node.id));
  if (p) return permissionTitle(p.tool);
  // No PermissionRequest (a permission known only from a Notification hook,
  // or one already closed): the daemon's text is the only detail there is,
  // so it stays visible after an Italian lead.
  return a.title ? `${t('permissionTitle.generic')}: ${a.title}` : t('permissionTitle.generic');
}
