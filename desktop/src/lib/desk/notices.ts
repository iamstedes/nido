// System notifications (off by default, Settings.notifications): one for
// "ti aspetta" (needs_you) and one for "finito" (task_done), in Italian.
// The daemon already deduplicates needs_you (one per request).

import type { JournalEvent } from '$contract/desk-api';
import { t } from '$lib/i18n';
import { formatDuration } from './derive';
import type { Settings, SystemNotice } from './transport';
import { permissionTitle } from './titles';

/** How old an event may be and still notify: not the backlog replayed on a reconnect. */
export const NOTICE_FRESH_MS = 60_000;

/** The kinds of event that may notify: the names of their settings, in the order they are shown. */
export const NOTICE_KINDS = ['notifyPermissions', 'notifyErrors', 'notifyCompletions'] as const;
export type NoticeKind = (typeof NOTICE_KINDS)[number];

/** The kinds chosen, whether or not the notifications are on. Never chosen: all of them. */
export const chosenKinds = (s: Settings): NoticeKind[] => NOTICE_KINDS.filter((k) => s[k] !== false);

/** Whether the person lets this event notify. It decides the notification only: the request stays where it is. */
export function mayNotify(s: Settings | null, e: JournalEvent): boolean {
  if (!s?.notifications) return false;
  // What waits for an answer without a known reason counts as a question.
  const kind: NoticeKind = e.kind === 'task_done' ? 'notifyCompletions' : e.reason === 'error' ? 'notifyErrors' : 'notifyPermissions';
  return chosenKinds(s).includes(kind);
}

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
