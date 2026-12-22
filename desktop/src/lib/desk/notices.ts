// System notifications (off by default, Settings.notifications): one for
// "ti aspetta" (needs_you) and one for "finito" (task_done), in Italian.
// The daemon already deduplicates needs_you (one per request).

import type { JournalEvent } from '$contract/desk-api';
import { t } from '$lib/i18n';
import { formatDuration } from './derive';
import type { SystemNotice } from './transport';
import { permissionTitle } from './titles';

/** How old an event may be and still notify: not the backlog replayed on a reconnect. */
export const NOTICE_FRESH_MS = 60_000;

export function noticeFor(e: JournalEvent): SystemNotice | null {
  const who = e.title || e.agentType;
  if (e.kind === 'needs_you') {
    const why =
      e.reason === 'permission'
        ? permissionTitle(e.tool)
        : t(`attention.${e.reason === 'question' || e.reason === 'input' || e.reason === 'error' ? e.reason : 'input'}`);
    return {
      title: t('notice.needsYou', { folder: e.folder }),
      body: [why, e.detail, who].filter(Boolean).join(' · '),
    };
  }
  if (e.kind === 'task_done') {
    const took = e.durationMs ? formatDuration(e.durationMs) : '';
    return {
      title: t('notice.taskDone', { folder: e.folder }),
      body: [who, took].filter(Boolean).join(' · '),
    };
  }
  return null;
}
