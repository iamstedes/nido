import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import { DeskStore } from '$lib/desk/store.svelte';
import type { DeskTransport } from '$lib/desk/transport';
import { cleanResult, STEPS } from '$lib/desk/trial';
import { ASKS, PROBLEMS } from '$lib/desk/trial.svelte';
import { it as dict } from '$lib/i18n/it';
import Trial from './Trial.svelte';

const make = () => new DeskStore({ kind: 'browser', nativeFocus: false } as unknown as DeskTransport);
const draw = (store: DeskStore, small = false) => render(Trial, { props: { store, small, onback: () => {} } }).body;

describe('Trial', () => {
  it('shows one step only', () => {
    const out = draw(make());
    expect(out).toContain('1 di 5');
    expect(STEPS.filter((s) => out.includes(dict.trial.step[s].title))).toEqual(['see']);
  });
  it('a question takes the place of the instructions', () => {
    const store = make();
    store.trial.ask = 'arrived';
    const out = draw(store);
    expect(out).toContain('quante volte è arrivato');
    expect(out).not.toContain(dict.trial.step.see.how);
  });
  it('next to another panel it is one line, also when it has a question', () => {
    const store = make();
    expect(draw(store, true)).toContain('Guida');
    store.trial.ask = 'arrived';
    expect(draw(store, true)).toContain('Rispondi');
    expect(draw(store, true)).not.toContain('quante volte');
  });
  it('«Salta» acts once: a double click does not skip two steps', () => {
    expect(draw(make())).toMatch(/<button[^>]*data-once[^>]*>Salta</);
  });
  it('can take the focus in both sizes, so it is not lost with a button that goes away', () => {
    expect(draw(make())).toMatch(/<section[^>]*tabindex="-1"/);
    expect(draw(make(), true)).toMatch(/<section[^>]*tabindex="-1"/);
  });
  it('the summary can be copied', () => {
    const store = make();
    store.trial.results = Object.fromEntries(STEPS.map((s) => [s, cleanResult({ outcome: 'skipped' })!]));
    expect(draw(store)).toContain('Copia il riepilogo');
  });
  it('every answer has its words', () => {
    for (const [ask, choices] of Object.entries(ASKS)) {
      expect(dict.trial.ask).toHaveProperty(ask);
      for (const c of choices) expect(dict.trial.choice).toHaveProperty(c);
    }
    for (const p of Object.values(PROBLEMS).flat()) expect(dict.trial.problem).toHaveProperty(p);
  });
});
