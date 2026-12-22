import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import type { History, JournalEvent } from '$contract/desk-api';
import { DeskStore } from '$lib/desk/store.svelte';
import { node, session, tree } from '$lib/desk/fixtures';
import type { DeskTransport } from '$lib/desk/transport';
import { it as dict } from '$lib/i18n/it';
import Summary from './Summary.svelte';

const make = () => {
  const store = new DeskStore({ kind: 'browser', nativeFocus: false } as unknown as DeskTransport);
  store.tree = tree([session('claude:a', [node('claude:a', { state: 'needs_attention' })])]);
  return store;
};
const held = (events: JournalEvent[]): History => ({ events, total: events.length, startedAt: '2026-12-22T08:00:00Z', firstSeq: 1, complete: true });
const draw = (store: DeskStore) => render(Summary, { props: { store, onall: () => {} } }).body;
const done: JournalEvent = {
  seq: 1, at: '2026-12-22T10:00:00Z', kind: 'task_done', nodeId: 'claude:a', sessionKey: 'claude:a', harness: 'claude',
  folder: 'negozio-prova', agentType: 'main', role: 'main', title: 'titolo',
};

describe('the summary of «Oggi»', () => {
  const states: Array<[string, (s: DeskStore) => void]> = [
    ['with events', (s) => { s.summaryData = held([done]); }],
    ['with an empty period', (s) => { s.summaryData = held([]); }],
    ['while it loads', () => {}],
    ['after an error', (s) => { s.summaryError = 'errore di prova'; }],
  ];
  it.each(states)('%s: the whole list and who is waiting stay in sight', (_name, set) => {
    const store = make();
    set(store);
    const out = draw(store);
    expect(out).toContain(dict.today.all);
    expect(out).toContain('Ti aspettano ancora, adesso');
  });

  it('counts the events only when there are some', () => {
    const store = make();
    store.summaryData = held([]);
    expect(draw(store)).not.toMatch(/su 0 eventi|0 eventi/);
    store.summaryData = held([done]);
    expect(draw(store)).toContain('1 principali su 1 eventi');
  });
});
