import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { render } from 'svelte/server';
import { t } from '$lib/i18n';
import { FakeVoice } from '$lib/voice/fake-voice';
import type { EngineState } from '$lib/voice/voice';
import SettingsPanel from '../../components/SettingsPanel.svelte';
import Tour from '../../components/Tour.svelte';
import VoiceSettings from '../../components/VoiceSettings.svelte';
import { at, node, session, tree } from './fixtures';
import { DeskStore } from './store.svelte';
import type { DeskTransport } from './transport';

type Handlers = Parameters<DeskTransport['start']>[0];
const real = { version: '1', apiVersion: '1.4', time: at(10), hooksClaude: 'installed', hooksCodex: 'missing', agents: [{ harness: 'claude', found: true }, { harness: 'codex', found: false }] };
const demo = { ...real, version: 'mock' };
const permission = { id: 'p1', nodeId: 'c:1', state: 'open', tool: 'Bash', title: 'rm', detail: '', requestedAt: at(0), expiresAt: at(60) };
const calm = (server: object = real) => tree([session('c:1', [node('c:1')])], { server: server as never });
const asking = (server: object = real) => tree([session('c:1', [node('c:1', { state: 'needs_attention' })])], { server: server as never, permissions: [permission as never] });

const stores: DeskStore[] = [];
/** The app as it starts, a pill. `stt`: what this build says of dictation. */
async function open(mode: 'mock' | 'serve' = 'serve', stt: EngineState = 'off') {
  let h!: Handlers;
  const t = {
    kind: 'tauri', nativeFocus: false,
    start: async (x: Handlers) => { h = x; },
    decide: vi.fn(), sendText: vi.fn(), choose: vi.fn(), setView: vi.fn(async () => {}), fit: vi.fn(async () => {}),
    getSettings: async () => ({ daemonMode: mode, transport: 'socket', socketPath: '', httpUrl: '', serveArgs: ['serve'], view: 'pill', announcements: false }),
    saveSettings: vi.fn(async () => {}),
    installHooks: vi.fn(async (tool: string) => ({ tool, file: '/home/user/.claude/settings.json', changed: true, written: true })),
  };
  const voice = new FakeVoice({ sendText: vi.fn(), engines: stt });
  const ptt = vi.spyOn(voice, 'ptt');
  const downloadModel = vi.spyOn(voice, 'downloadModel');
  const store = new DeskStore(t as unknown as DeskTransport, voice);
  stores.push(store);
  await store.start();
  return { store, t, voice, ptt, downloadModel, handlers: () => h };
}
const html = (store: DeskStore) => render(Tour, { props: { store } }).body;

describe('the tour of the first start', () => {
  beforeEach(() => {
    const kept = new Map<string, string>();
    vi.stubGlobal('localStorage', { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => kept.set(k, v), removeItem: (k: string) => kept.delete(k) });
  });
  afterEach(() => {
    stores.splice(0).forEach((s) => s.stop());
    vi.unstubAllGlobals();
  });

  it('is offered after the person stays in the demo, over its invented requests', async () => {
    const { store, handlers } = await open('mock');
    handlers().tree(asking(demo));
    expect(store.tour.showing).toBeNull();
    store.dismissFirstRun();
    expect(store.tour.showing).toBe('offer');
    expect(html(store)).toContain('Comincia il giro');
  });

  it('is offered once the hooks are in, not after «non ora»', async () => {
    const missing = { ...real, hooksClaude: 'missing' };
    const later = await open();
    later.handlers().tree(calm(missing));
    later.store.dismissFirstRun();
    expect(later.store.tour.showing).toBeNull();

    localStorage.removeItem('nido.firstRun.done');
    const { store, handlers } = await open();
    handlers().tree(calm(missing));
    await store.installHooks('claude');
    handlers().tree(calm());
    expect(store.tour.showing).toBeNull(); // the card still says what was written
    store.dismissFirstRun();
    expect(store.tour.showing).toBe('offer');
  });

  it('is offered when the real daemon needs nothing more after the demo', async () => {
    const { store, handlers } = await open('mock');
    handlers().tree(calm(demo));
    await store.useRealAgents();
    handlers().tree(calm(demo)); // a last tree of the demo
    expect(store.tour.showing).toBeNull();
    handlers().connection({ state: 'connecting' } as never);
    handlers().tree(calm());
    expect(store.tour.showing).toBe('offer');
  });

  it('leaves alone who finished the first start in an earlier version', async () => {
    localStorage.setItem('nido.firstRun.done', '1');
    const { store, handlers } = await open();
    handlers().tree(calm());
    handlers().connection({ state: 'connecting' } as never);
    handlers().tree(calm());
    expect(store.tour.showing).toBeNull();
    // Hooks of an older version to replace: the card closes, and nothing follows.
    handlers().tree(calm({ ...real, hooksClaude: 'outdated' }));
    await store.installHooks('claude');
    handlers().tree(calm());
    store.dismissFirstRun();
    expect(store.tour.showing).toBeNull();
  });

  it('leaves alone who had the hooks already and never closed a card', async () => {
    const { store, handlers } = await open();
    handlers().tree(calm());
    handlers().connection({ state: 'connecting' } as never);
    handlers().tree(calm());
    expect(store.tour.showing).toBeNull();
  });

  it('can be refused, skipped at any step or finished, and does not come back by itself', async () => {
    const leave: ((s: DeskStore) => void)[] = [
      (s) => s.tour.end(),
      ...[0, 1, 2, 3].map((n) => (s: DeskStore) => {
        s.tour.start();
        for (let i = 0; i < n; i++) s.tour.go(1);
        expect(html(s)).toContain(`${n + 1} di 4`);
        s.tour.end();
      }),
    ];
    for (const how of leave) {
      localStorage.removeItem('nido.tour.done');
      localStorage.removeItem('nido.firstRun.done');
      const { store, handlers } = await open('mock');
      handlers().tree(calm(demo));
      store.dismissFirstRun();
      how(store);
      expect(store.tour.showing).toBeNull();
      store.tour.offer();
      expect(store.tour.showing).toBeNull();

      // Another start, and the first start all over again.
      localStorage.removeItem('nido.firstRun.done');
      const next = await open('mock');
      next.handlers().tree(calm(demo));
      next.store.dismissFirstRun();
      expect(next.store.tour.showing).toBeNull();
    }
  });

  it('starts again from the settings, from the first step', async () => {
    localStorage.setItem('nido.tour.done', '1');
    localStorage.setItem('nido.firstRun.done', '1');
    const { store, handlers } = await open();
    handlers().tree(calm());
    expect(render(SettingsPanel, { props: { store } }).body).toContain('Comincia il giro');
    store.tour.start();
    expect(store.tour.showing).toBe('step');
    expect(store.tour.step).toBe('waiting');
    store.tour.go(1);
    store.tour.go(-1);
    expect(store.tour.step).toBe('waiting');
  });

  it('steps aside for a real request or question and goes on after the answer', async () => {
    const { store, t, handlers } = await open();
    handlers().tree(calm());
    store.tour.start();
    store.tour.go(1);
    handlers().tree(asking());
    expect(store.tour.showing).toBe('paused');
    expect(html(store)).not.toContain('Avanti');
    handlers().tree(calm());
    expect(store.tour.showing).toBe('step');
    expect(store.tour.step).toBe('permission');
    handlers().tree(tree([session('c:1', [node('c:1', { state: 'needs_attention', attention: { kind: 'question', title: 'Quale?', detail: 'A\nB', since: at(0) } as never })])], { server: real as never }));
    expect(store.tour.showing).toBe('paused');
    expect(t.decide).not.toHaveBeenCalled();
    expect(t.choose).not.toHaveBeenCalled();
    expect(t.sendText).not.toHaveBeenCalled();
  });

  it('a real request comes before the offer too', async () => {
    const { store, handlers } = await open();
    handlers().tree(calm());
    store.tour.offer();
    handlers().tree(asking());
    expect(store.tour.showing).toBeNull();
    handlers().tree(calm());
    expect(store.tour.showing).toBe('offer');
  });

  it('says that the demo is made up, and never chooses a session', async () => {
    const { store, handlers } = await open('mock');
    handlers().tree(asking(demo));
    store.tour.start();
    for (let i = 0; i < 4; i++) {
      expect(store.tour.showing).toBe('step');
      expect(html(store)).toContain('sono inventate');
      expect(store.selected).toBeNull();
      store.tour.go(1);
    }
    handlers().tree(calm());
    expect(html(store)).not.toContain('sono inventate');
  });

  it('keeps the session the person opened for the message step', async () => {
    const { store, handlers } = await open();
    handlers().tree(calm());
    store.tour.start();
    store.tour.go(1);
    store.selected = 'c:1';
    store.todayOpen = true;
    store.tour.go(1);
    expect(store.tour.step).toBe('send');
    expect(store.selected).toBe('c:1');
    expect(store.todayOpen).toBe(false);
  });

  it('waits behind the guided test, and closes it when the person starts the tour', async () => {
    const { store, handlers } = await open();
    handlers().tree(calm());
    store.tour.start();
    await store.trial.start();
    expect(store.tour.showing).toBeNull();
    store.tour.start();
    expect(store.trial.open).toBe(false);
    expect(store.tour.showing).toBe('step');
  });

  describe('dictation', () => {
    it('has no step in a build without it', async () => {
      const { store, voice, handlers } = await open('serve', 'off');
      handlers().tree(calm());
      expect(store.tour.steps).not.toContain('dictation');
      // Nor when the engines go away while the step is on screen.
      voice.setEngines('missing');
      store.tour.start();
      for (let i = 0; i < 4; i++) store.tour.go(1);
      expect(store.tour.step).toBe('dictation');
      voice.setEngines('off');
      expect(store.tour.step).toBe('places');
    });

    it('opens no microphone and downloads nothing before a click on the button that says so', async () => {
      const { store, voice, ptt, downloadModel, handlers } = await open('serve', 'missing');
      voice.setEngines('missing', 'manca il modello', true);
      handlers().tree(calm());
      store.tour.start();
      for (let i = 0; i < 4; i++) store.tour.go(1);
      const step = html(store);
      expect(step).toContain('5 di 5');
      expect(step).toContain('È facoltativa');
      expect(step).toContain('restano su questo computer');
      expect(render(VoiceSettings, { props: { store } }).body).toContain('Scarica il modello');
      store.tour.end();
      // Not asked yet is not an error; a download that failed is.
      const settings = () => render(SettingsPanel, { props: { store } }).body;
      expect(settings()).toContain('Dettatura: manca il modello');
      voice.setEngines('missing', t('core.modelToDownload'), true);
      expect(settings()).not.toContain('Dettatura: ');
      expect(ptt).not.toHaveBeenCalled();
      expect(downloadModel).not.toHaveBeenCalled();

      await store.downloadModel();
      expect(downloadModel).toHaveBeenCalledOnce();
      expect(ptt).not.toHaveBeenCalled();
      expect(render(VoiceSettings, { props: { store } }).body).not.toContain('Scarica il modello');
    });
  });
});
