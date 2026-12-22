import type { Repeat } from '$contract/desk-api';
import { t } from '$lib/i18n';

const SHELL = new Set(['Bash', 'PowerShell']);

/** «Ha ripetuto 4 volte lo stesso comando senza riuscirci» (Node.repeat, contract 1.13). A hint, not an error. */
export function repeatLine(r: Repeat): string {
  return t(SHELL.has(r.tool) ? 'inspector.repeatCommand' : 'inspector.repeatOther', { n: r.failures, tool: r.tool });
}
