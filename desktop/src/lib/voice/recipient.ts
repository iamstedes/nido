// How a recipient is named next to a draft: always visible, so the user
// knows where the text goes before sending (docs/VOICE-PILOT.md).

import type { Node, SessionTree } from '$contract/desk-api';
import { t } from '$lib/i18n';
import { folderLabel, nodeName } from '$lib/desk/pill';

export function recipientLabel(session: SessionTree, node: Node): string {
  const harness = session.harness === 'claude' ? 'Claude' : 'Codex';
  const surface = t(`surface.${session.surface}`) || '?';
  return `${folderLabel(session)} · ${nodeName(session, node)} (${harness}, ${surface})`;
}
