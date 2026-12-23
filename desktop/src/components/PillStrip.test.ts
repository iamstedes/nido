import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import { node, session, tree } from '$lib/desk/fixtures';
import { DeskStore } from '$lib/desk/store.svelte';
import type { DeskTransport } from '$lib/desk/transport';
import PillStrip from './PillStrip.svelte';

/** The accessible name of the button with the arrow. */
function arrow(birds: number, expanded = false) {
  const store = new DeskStore({ kind: 'browser', nativeFocus: false } as unknown as DeskTransport);
  store.tree = tree(Array.from({ length: birds }, (_, i) => session(`s${i}`, [node(`s${i}`)])));
  const out = render(PillStrip, { props: { store, open: () => {}, close: () => {}, expanded } }).body;
  return out.match(/<button[^>]*class="all[^>]*aria-label="([^"]*)"/)?.[1];
}

describe('the arrow of the pill', () => {
  it('says what it does', () => {
    expect(arrow(2)).toBe('Mostra sessioni');
    expect(arrow(2, true)).toBe('Riduci');
  });
  it('also says what it shows: no session, or how many birds do not fit', () => {
    expect(arrow(0)).toBe('Nessuna sessione attiva · Mostra sessioni');
    expect(arrow(7)).toBe('+2 non mostrati qui · Mostra sessioni');
    expect(arrow(7, true)).toBe('+2 non mostrati qui · Riduci');
  });
});
