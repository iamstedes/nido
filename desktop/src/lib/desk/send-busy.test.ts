import { describe, expect, it, vi } from 'vitest';
import type { TextRequest, TextResult } from '$contract/desk-api';
import { DeskStore } from './store.svelte';
import type { DeskTransport, Handlers } from './transport';
import { node, session, tree } from './fixtures';
import { FakeVoice } from '$lib/voice/fake-voice';

function setup() {
  let h!: Handlers;
  let release!: (r: TextResult) => void;
  const sendText = vi.fn((_id: string, _r: TextRequest) => new Promise<TextResult>((res) => (release = res)));
  const t = {
    kind: 'tauri', nativeFocus: false,
    start: async (x: Handlers) => { h = x; },
    decide: vi.fn(), focus: vi.fn(), sendText,
    setView: vi.fn(async () => {}), fit: vi.fn(async () => {}),
    getSettings: async () => null, saveSettings: vi.fn(), hide: vi.fn(), copy: vi.fn(async () => {}), notify: vi.fn(async () => false),
  } as unknown as DeskTransport;
  const voice = new FakeVoice({ sendText });
  const store = new DeskStore(t, voice);
  return { store, voice, sendText, release: (r: TextResult) => release(r), handlers: () => h };
}

describe('editing while a send is on its way', () => {
  it('the draft cannot change during the send, and after «sent» only the sent draft goes', async () => {
    const { store, voice, sendText, release, handlers } = setup();
    await store.start();
    handlers().tree(tree([session('c:1', [node('c:1')]), session('c:2', [node('c:2')])]));
    store.setDraft('c:1', 'example · c:1', 'prima versione');
    const sending = store.sendDraft();
    await vi.waitFor(() => expect(sendText).toHaveBeenCalled());
    expect(store.sending).toBe(true);
    // Typing, discarding or moving the draft while it is sent: refused.
    store.setDraft('c:1', 'example · c:1', 'seconda versione');
    store.clearDraft();
    store.retarget('c:2', 'example · c:2');
    expect(store.draft).toMatchObject({ nodeId: 'c:1', text: 'prima versione' });
    release({ status: 'sent' });
    expect(await sending).toMatchObject({ kind: 'sent' });
    expect(store.draft).toBeNull();
    expect(voice.draft).toBeNull();
    store.stop();
  });

  it('a core null for the sent text does not wipe a different, newer draft', async () => {
    const { store, voice, sendText, release, handlers } = setup();
    await store.start();
    handlers().tree(tree([session('c:1', [node('c:1')])]));
    store.setDraft('c:1', 'example · c:1', 'inviata');
    const sending = store.sendDraft();
    await vi.waitFor(() => expect(sendText).toHaveBeenCalled());
    // Should a newer text be there when the core says "sent, draft gone"…
    (store as unknown as { draft: unknown }).draft = { nodeId: 'c:1', target: 'example · c:1', text: 'nuova' };
    release({ status: 'sent' });
    await sending;
    // …the fake core emitted voice://draft null: the newer text stays.
    expect(store.draft?.text).toBe('nuova');
    voice.dictate(null);
    store.stop();
  });
});
