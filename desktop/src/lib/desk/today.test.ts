import { describe, expect, it } from 'vitest';
import type { JournalEvent } from '$contract/desk-api';
import { timeOfDay } from './derive';
import { mainRows } from './today';

let seq = 0;
const ev = (o: Partial<JournalEvent>): JournalEvent => ({
  seq: ++seq, at: '2026-12-22T10:00:00Z', kind: 'task_done', nodeId: 'claude:a', sessionKey: 'claude:a', harness: 'claude',
  folder: 'negozio-prova', agentType: 'main', role: 'main', title: 'titolo', ...o,
});

describe('the main events of «Oggi»', () => {
  it('leaves out the steps inside a turn, the newest first', () => {
    const rows = mainRows([ev({}), ev({ kind: 'subagent_started' }), ev({ kind: 'subagent_done' }), ev({ kind: 'attention_cleared' }), ev({ kind: 'session_ended' })]);
    expect(rows.map((r) => r.label)).toEqual(['today.event.session_ended', 'today.event.task_done']);
  });

  it('makes one row of a permission and its outcome, with the command', () => {
    const rows = mainRows([
      ev({ kind: 'needs_you', reason: 'permission', requestId: 'r1', detail: 'npm test' }),
      ev({ kind: 'permission_closed', reason: 'denied', requestId: 'r1' }),
      ev({ kind: 'needs_you', reason: 'permission', requestId: 'r2', detail: 'npm run build' }),
    ]);
    expect(rows.map((r) => [r.label, r.text])).toEqual([
      ['today.event.needs_you.permission', 'npm run build'],
      ['today.event.permission_closed.denied', 'npm test'],
    ]);
  });

  it('puts a permission just closed first, at the time of its outcome', () => {
    const ask = ev({ kind: 'needs_you', reason: 'permission', requestId: 'r1', detail: 'npm test', at: '2026-12-22T10:00:00Z' });
    const between = Array.from({ length: 9 }, () => ev({ at: '2026-12-22T10:30:00Z' }));
    const end = ev({ kind: 'permission_closed', reason: 'allowed', requestId: 'r1', at: '2026-12-22T11:15:00Z' });
    const rows = mainRows([ask, ...between, end]);
    expect(rows).toHaveLength(10);
    expect(rows[0]).toMatchObject({ seq: end.seq, time: timeOfDay(end.at), label: 'today.event.permission_closed.allowed', text: 'npm test', project: 'negozio-prova' });
  });

  it('keeps a permission still open where it was asked', () => {
    const rows = mainRows([ev({}), ev({ kind: 'needs_you', reason: 'permission', requestId: 'r1', detail: 'npm test' }), ev({ kind: 'session_ended' })]);
    expect(rows.map((r) => r.label)).toEqual(['today.event.session_ended', 'today.event.needs_you.permission', 'today.event.task_done']);
    expect(rows[1].text).toBe('npm test');
  });

  it('an outcome whose request is out of the period can still be read', () => {
    expect(mainRows([ev({ kind: 'permission_closed', reason: 'allowed', requestId: 'gone', title: 'scrivi il test' })])).toMatchObject([
      { label: 'today.event.permission_closed.allowed', project: 'negozio-prova', text: 'scrivi il test' },
    ]);
  });

  it('gives the outcomes to the right requests', () => {
    const rows = mainRows([
      ev({ kind: 'needs_you', reason: 'permission', requestId: 'r1', detail: 'primo' }),
      ev({ kind: 'needs_you', reason: 'permission', requestId: 'r2', detail: 'secondo' }),
      ev({ kind: 'permission_closed', reason: 'expired', requestId: 'r2' }),
      ev({ kind: 'permission_closed', reason: 'denied', requestId: 'r1' }),
    ]);
    expect(rows.map((r) => [r.label, r.text])).toEqual([
      ['today.event.permission_closed.denied', 'primo'],
      ['today.event.permission_closed.expired', 'secondo'],
    ]);
  });
});
