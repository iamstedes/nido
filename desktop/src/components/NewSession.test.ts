import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import { BrowserTransport } from '$lib/desk/browser-transport';
import { DeskStore } from '$lib/desk/store.svelte';
import { TauriTransport } from '$lib/desk/tauri-transport';
import type { DeskTransport } from '$lib/desk/transport';
import NewSession from './NewSession.svelte';

const draw = (transport: DeskTransport) => render(NewSession, { props: { store: new DeskStore(transport) } }).body;

describe('NewSession', () => {
  it('in the app the path can also be chosen in the system’s folder window', () => {
    expect(draw(new TauriTransport())).toMatch(/<button type="button"[^>]*aria-haspopup="dialog"[^>]*>Scegli cartella…</);
  });
  it('in a browser there is no such window, so no button', () => {
    const out = draw(new BrowserTransport());
    expect(out).toContain('Percorso della cartella');
    expect(out).not.toContain('Scegli cartella');
  });
});
