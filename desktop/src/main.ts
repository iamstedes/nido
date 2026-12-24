import { mount } from 'svelte';
import './app.css';
import App from './App.svelte';
import { DeskStore } from '$lib/desk/store.svelte';
import { isTauri, type DeskTransport } from '$lib/desk/transport';
import { BrowserTransport } from '$lib/desk/browser-transport';
import { FakeVoice } from '$lib/voice/fake-voice';
import type { VoiceApi } from '$lib/voice/voice';
import { setSystemLanguage, t } from '$lib/i18n';
import { applyTheme } from '$lib/theme.svelte';

async function boot() {
  applyTheme();
  const transport: DeskTransport = isTauri()
    ? new (await import('$lib/desk/tauri-transport')).TauriTransport()
    : new BrowserTransport();
  // Before the first paint and before the core is told the language.
  try {
    const lang = await transport.systemLanguage?.();
    if (lang) setSystemLanguage(lang);
  } catch (e) {
    console.warn('system language', e);
  }
  // The core's voice when it has one; otherwise a voice without engines
  // that still keeps and sends the draft (docs/desk-voice-app.md).
  let store!: DeskStore;
  const fake = new FakeVoice({
    sendText: (id, req) => transport.sendText(id, req),
    preview: (id) => store.answerIsPreview(id),
    statusText: (id) => {
      const n = store.tree?.sessions.flatMap((s) => s.nodes).find((x) => x.id === id);
      return n ? `${n.title || n.agentType}: ${t(`state.${n.state}`)}` : '';
    },
    get noEngineMessage() {
      return t('voice.noEngines');
    },
  });
  const voice: VoiceApi = (isTauri() ? await (await import('$lib/voice/tauri-voice')).probeTauriVoice() : null) ?? fake;
  store = new DeskStore(transport, voice);
  if (voice === fake) {
    // Development aid, from the console or a test: deskDebug.speak("<node id>", 3000),
    // deskDebug.dictate({ text, nodeId, target: null, needsTarget: false }), deskDebug.engines("ready").
    (window as unknown as { deskDebug: unknown }).deskDebug = {
      speak: (nodeId: string | null, ms?: number) => fake.speak(nodeId, ms),
      dictate: (d: Parameters<FakeVoice['dictate']>[0]) => fake.dictate(d),
      engines: (...a: Parameters<FakeVoice['setEngines']>) => fake.setEngines(...a),
      choose: (ids: string[]) => fake.choose(ids),
      panel: (openOnly = false) => (store.panelClick = { openOnly }),
      sentAloud: (...a: Parameters<FakeVoice['sentAloud']>) => fake.sentAloud(...a),
    };
  }
  // ?view=expanded|pill&select=<node id>|waiting: for screenshots and checks in a browser.
  const q = new URLSearchParams(location.search);
  const view = isTauri() ? 'pill' : q.get('view');
  if (view === 'expanded' || view === 'pill') store.view = view;
  mount(App, { target: document.getElementById('app')!, props: { store, select: q.get('select') ?? '' } });
  await store.start();
  if (view === 'expanded' || view === 'pill') store.setView(view);
}

void boot();
