import { afterEach, describe, expect, it, vi } from 'vitest';
import type { TextRequest, TextResult } from '$contract/desk-api';
import { DeskStore } from '$lib/desk/store.svelte';
import { DeskError, type DeskTransport, type Handlers } from '$lib/desk/transport';
import { node, session, tree } from '$lib/desk/fixtures';
import { FakeVoice } from './fake-voice';
import { acceleratorOf, showAccelerator, validAccelerator } from './shortcut';

function setup(opts: { send?: (id: string, r: TextRequest) => Promise<TextResult>; engines?: 'ready' | 'off'; transcript?: () => { text: string; nodeId: string | null } } = {}) {
  let h!: Handlers;
  const sendText = vi.fn(opts.send ?? (async () => ({ status: 'sent' }) as TextResult));
  const t = {
    kind: 'tauri', nativeFocus: false,
    start: async (handlers: Handlers) => { h = handlers; },
    decide: vi.fn(), focus: vi.fn(), sendText,
    setView: vi.fn(async () => {}), fit: vi.fn(async () => {}),
    getSettings: async () => null, saveSettings: vi.fn(), hide: vi.fn(),
  } as unknown as DeskTransport;
  const voice = new FakeVoice({ sendText, engines: opts.engines, transcript: opts.transcript, readMs: 1000, preview: () => true });
  const copy = vi.fn(async (_: string) => {});
  const store = new DeskStore(t, voice, copy);
  return { store, voice, sendText, copy, handlers: () => h };
}

const twoSessions = () =>
  tree([
    session('claude:1', [node('claude:1', { title: 'checkout' })], { capabilities: { status: true, answer: true, focus: true, copy: true, send: false, choose: false } }),
    session('codex:2', [node('codex:2', { title: 'api' })], { surface: 'cli', capabilities: { status: true, answer: false, focus: true, copy: true, send: true, choose: false } }),
  ]);

afterEach(() => vi.useRealTimers());

describe('voice draft', () => {
  it('a dictated draft opens its recipient, editable, and is sent only on request, once', async () => {
    const { store, voice, sendText, handlers } = setup();
    store.view = 'expanded';
    await store.start();
    handlers().tree(twoSessions());
    voice.dictate({ text: 'aggiungi il test del logout', nodeId: 'codex:2', target: null, needsTarget: false });
    expect(store.view).toBe('expanded');
    expect(store.selected).toBe('codex:2');
    expect(store.draft).toMatchObject({ nodeId: 'codex:2', text: 'aggiungi il test del logout', dictated: true, needsTarget: false });
    expect(store.draft?.target).toBe('example · api (Codex, terminale)');
    expect(sendText).not.toHaveBeenCalled();

    store.setDraft('codex:2', store.draft!.target, 'aggiungi il test del logout e del login');
    const r = await store.sendDraft();
    expect(r).toEqual({ kind: 'sent', target: 'example · api (Codex, terminale)' });
    expect(sendText).toHaveBeenCalledTimes(1);
    expect(sendText).toHaveBeenCalledWith('codex:2', { text: 'aggiungi il test del logout e del login', submit: true });
    expect(store.draft).toBeNull();
    store.stop();
  });

  it('with the clipboard fallback copies, says so and keeps the draft', async () => {
    const { store, voice, copy } = setup({ send: async () => ({ status: 'fallback', fallback: 'clipboard', reason: 'x' }) });
    await store.start();
    voice.dictate({ text: 'ciao', nodeId: 'claude:1', target: 'checkout', needsTarget: false });
    const r = await store.sendDraft();
    expect(r).toEqual({ kind: 'copied' });
    expect(copy).toHaveBeenCalledWith('ciao');
    expect(store.draft?.text).toBe('ciao');
    store.stop();
  });

  it('when the recipient disappears keeps the draft and asks for a new one', async () => {
    const { store, voice, sendText, handlers } = setup({ send: async () => { throw new DeskError(404, 'unknown node'); } });
    await store.start();
    handlers().tree(twoSessions());
    voice.dictate({ text: 'ciao', nodeId: 'claude:1', target: null, needsTarget: false });
    expect(await store.sendDraft()).toEqual({ kind: 'needsTarget' });
    expect(store.draft).toMatchObject({ text: 'ciao', needsTarget: true });
    expect(store.orphanDraft?.text).toBe('ciao');
    // Nothing is sent until the user picks the recipient again.
    expect(await store.sendDraft()).toEqual({ kind: 'needsTarget' });
    expect(sendText).toHaveBeenCalledTimes(1);
    // Typing for another node does not move it.
    store.setDraft('codex:2', 'api', 'altro');
    expect(store.draft?.text).toBe('ciao');
    store.retarget('codex:2', 'example · api');
    expect(store.draft).toMatchObject({ nodeId: 'codex:2', needsTarget: false });
    await vi.waitFor(() => expect(voice.draft).toMatchObject({ nodeId: 'codex:2', needsTarget: false }));
    store.stop();
  });

  it('a draft dictated without a clear recipient waits for one', async () => {
    const { store, sendText, handlers } = setup({ engines: 'ready', transcript: () => ({ text: 'come va?', nodeId: null }) });
    await store.start();
    handlers().tree(twoSessions());
    store.pttDown();
    await vi.waitFor(() => expect(store.listening?.state).toBe('start'));
    store.pttUp();
    await vi.waitFor(() => expect(store.draft?.text).toBe('come va?'));
    expect(store.listening?.state).toBe('end');
    expect(store.selected).toBeNull();
    expect(store.orphanDraft?.text).toBe('come va?');
    expect(store.draftFor('claude:1')).toBe('');
    expect(await store.sendDraft()).toEqual({ kind: 'needsTarget' });
    expect(sendText).not.toHaveBeenCalled();
    store.stop();
  });

  it('a blank draft for A gives way to one for B on both sides', async () => {
    const { store, voice, sendText } = setup();
    await store.start();
    store.setDraft('claude:1', 'checkout', '   ');
    await vi.waitFor(() => expect(voice.draft?.nodeId).toBe('claude:1'));
    store.setDraft('codex:2', 'api', 'ciao');
    await vi.waitFor(() => expect(voice.draft).toMatchObject({ nodeId: 'codex:2', text: 'ciao' }));
    expect(await store.sendDraft()).toMatchObject({ kind: 'sent' });
    expect(sendText).toHaveBeenCalledWith('codex:2', { text: 'ciao', submit: true });
    store.stop();
  });

  it('discard clears the draft on both sides', async () => {
    const { store, voice } = setup();
    await store.start();
    store.setDraft('claude:1', 'checkout', 'testo');
    await vi.waitFor(() => expect(voice.draft?.text).toBe('testo'));
    store.clearDraft();
    await vi.waitFor(() => expect(voice.draft).toBeNull());
    expect(store.draft).toBeNull();
    store.stop();
  });

  it('push-to-talk says why dictation is not ready, as the core reports it', async () => {
    const { store, voice } = setup();
    await store.start();
    voice.setEngines('missing', 'sto preparando il modello di trascrizione: riprova tra poco');
    await vi.waitFor(() => expect(store.voiceStatus?.sttError).toContain('preparando'));
    store.pttDown();
    expect(store.listening).toEqual({ state: 'error', message: 'sto preparando il modello di trascrizione: riprova tra poco' });
    voice.setEngines('missing', 'ggml-medium.bin: manca lo SHA-256 da verificare');
    await vi.waitFor(() => expect(store.voiceStatus?.sttError).toContain('SHA-256'));
    store.pttDown();
    expect(store.listening?.message).toContain('SHA-256');
    // Ready: the stale error goes, and the key listens.
    voice.setEngines('ready');
    await vi.waitFor(() => expect(store.listening).toBeNull());
    store.pttDown();
    await vi.waitFor(() => expect(store.listening?.state).toBe('start'));
    store.stop();
  });

  it('push-to-talk without engines reports an error and does not listen', async () => {
    const { store } = setup();
    await store.start();
    store.pttDown();
    expect(store.listening?.state).toBe('error');
    store.stop();
  });
});

describe('speaking and reading', () => {
  it('reads an answer with a stop, labelled as a preview, and animates the avatar', async () => {
    const { store } = setup({ engines: 'ready' });
    await store.start();
    store.readAnswer('codex:2');
    await vi.waitFor(() => expect(store.readback).toEqual({ nodeId: 'codex:2', state: 'start', preview: true }));
    expect(store.speaking['codex:2']).toBe(true);
    store.stopSpeaking();
    await vi.waitFor(() => expect(store.readback?.state).toBe('stopped'));
    expect(store.speaking['codex:2']).toBeUndefined();
    store.stop();
  });

  it('a text asked for is read as a sentence about the project, and can be stopped', async () => {
    const { store, voice } = setup({ engines: 'ready' });
    await store.start();
    expect(voice.readTexts).toEqual([]);
    store.readText('Lavori finiti: shop-web.');
    await vi.waitFor(() => expect(store.speakingProject).toBe(true));
    expect(voice.readTexts).toEqual(['Lavori finiti: shop-web.']);
    expect(store.speaking).toEqual({});
    expect(store.readback).toBeNull();
    store.stopSpeaking();
    await vi.waitFor(() => expect(store.speakingProject).toBe(false));
    store.stop();
  });

  it('a sentence about the project does not animate a node', async () => {
    const { store, voice } = setup();
    await store.start();
    voice.speak(null, 10);
    expect(store.speakingProject).toBe(true);
    expect(store.speaking).toEqual({});
    await vi.waitFor(() => expect(store.speakingProject).toBe(false));
    store.stop();
  });

  it('returns the status sentence, to show it written', async () => {
    let h!: Handlers;
    const t = { kind: 'tauri', nativeFocus: false, start: async (x: Handlers) => { h = x; }, getSettings: async () => null } as unknown as DeskTransport;
    const voice = new FakeVoice({ sendText: vi.fn(), statusText: (id) => `${id}: al lavoro` });
    const store = new DeskStore(t, voice);
    await store.start();
    expect(h).toBeDefined();
    expect(await store.sayStatus('claude:1')).toBe('claude:1: al lavoro');
    store.stop();
  });

  it('knows when only a preview can be read', async () => {
    const { store, handlers } = setup();
    await store.start();
    handlers().tree(twoSessions());
    expect(store.answerIsPreview('claude:1')).toBe(false);
    expect(store.answerIsPreview('codex:2')).toBe(true);
    store.stop();
  });
});

describe('core sync', () => {
  it('tells the core which node is selected, and clears a choice once one is picked', async () => {
    const { store, voice, handlers } = setup();
    await store.start();
    handlers().tree(twoSessions());
    store.select('codex:2');
    await vi.waitFor(() => expect(voice.selected).toBe('codex:2'));
    voice.choose(['claude:1', 'codex:2']);
    expect(store.choose).toEqual(['claude:1', 'codex:2']);
    store.select('claude:1');
    expect(store.choose).toEqual([]);
    await vi.waitFor(() => expect(voice.selected).toBe('claude:1'));
    handlers().tree(tree([]));
    expect(store.selected).toBeNull();
    await vi.waitFor(() => expect(voice.selected).toBeNull());
    store.stop();
  });

  it('a send said aloud with fallback copies the draft and keeps it', async () => {
    const { store, voice, copy, handlers } = setup();
    await store.start();
    handlers().tree(twoSessions());
    voice.dictate({ text: 'ciao', nodeId: 'claude:1', target: null, needsTarget: false });
    voice.sentAloud('claude:1', { status: 'fallback', fallback: 'clipboard' });
    await vi.waitFor(() => expect(copy).toHaveBeenCalledWith('ciao'));
    expect(store.draft?.text).toBe('ciao');
    expect(store.voiceNote?.ok).toBe(true);
    voice.sentAloud('claude:1', { status: 'sent' });
    expect(store.draft).toBeNull();
    store.stop();
  });

  it('a send said aloud to a node that is gone keeps the draft and asks for a recipient', async () => {
    const { store, voice } = setup();
    await store.start();
    voice.dictate({ text: 'ciao', nodeId: 'claude:1', target: 'checkout', needsTarget: false });
    voice.sentAloud('claude:1', null, { status: 404, message: 'unknown node' });
    await vi.waitFor(() => expect(store.voiceNote?.ok).toBe(false));
    expect(store.draft).toMatchObject({ text: 'ciao', needsTarget: true });
    store.stop();
  });
});

describe('copy done by the core (copied / copyError)', () => {
  it('trusts copied: true and does not copy again from the webview', async () => {
    const { store, voice, copy } = setup({ send: async () => ({ status: 'fallback', fallback: 'clipboard', copied: true }) as TextResult });
    await store.start();
    voice.dictate({ text: 'ciao', nodeId: 'claude:1', target: 'checkout', needsTarget: false });
    expect(await store.sendDraft()).toEqual({ kind: 'copied' });
    expect(copy).not.toHaveBeenCalled();
    expect(store.draft?.text).toBe('ciao');
    store.stop();
  });

  it('says not copied with copied: false, keeps the draft, and does not retry from the webview', async () => {
    const { store, voice, copy } = setup({ send: async () => ({ status: 'fallback', fallback: 'clipboard', copied: false, copyError: 'no clipboard' }) as TextResult });
    await store.start();
    voice.dictate({ text: 'ciao', nodeId: 'claude:1', target: 'checkout', needsTarget: false });
    expect(await store.sendDraft()).toEqual({ kind: 'copyFailed', error: 'no clipboard' });
    expect(copy).not.toHaveBeenCalled();
    expect(store.draft?.text).toBe('ciao');
    store.stop();
  });

  it('a send said aloud with copied: true shows «copiato» without copying again', async () => {
    const { store, voice, copy } = setup();
    await store.start();
    voice.dictate({ text: 'ciao', nodeId: 'claude:1', target: 'checkout', needsTarget: false });
    voice.sentAloud('claude:1', { status: 'fallback', fallback: 'clipboard', copied: true } as TextResult);
    await vi.waitFor(() => expect(store.voiceNote?.ok).toBe(true));
    voice.sentAloud('claude:1', { status: 'fallback', fallback: 'clipboard', copied: false, copyError: 'no clipboard' } as TextResult);
    await vi.waitFor(() => expect(store.voiceNote?.ok).toBe(false));
    expect(copy).not.toHaveBeenCalled();
    store.stop();
  });
});

describe('settings', () => {
  it('announcements start off and are saved through the voice layer', async () => {
    const { store } = setup();
    await store.start();
    expect(store.voiceStatus?.announcements).toBe(false);
    await store.saveVoiceSettings({ announcements: true, ptt: 'Ctrl+Alt+V' });
    expect(store.voiceStatus?.announcements).toBe(true);
    expect(store.ptt).toBe('Ctrl+Alt+V');
    store.stop();
  });
});

describe('shortcut', () => {
  const k = (code: string, m: Partial<Record<'ctrlKey' | 'altKey' | 'shiftKey' | 'metaKey', boolean>> = {}) =>
    ({ code, ctrlKey: false, altKey: false, shiftKey: false, metaKey: false, ...m });
  it('builds accelerators from key presses', () => {
    expect(acceleratorOf(k('Space', { ctrlKey: true, shiftKey: true }))).toBe('Ctrl+Shift+Space');
    expect(acceleratorOf(k('KeyV', { metaKey: true, altKey: true }))).toBe('Alt+Super+V');
    expect(acceleratorOf(k('F9'))).toBe('F9');
    expect(acceleratorOf(k('KeyV'))).toBeNull();
    expect(acceleratorOf(k('ShiftLeft', { shiftKey: true }))).toBeNull();
  });
  it('validates and shows them', () => {
    expect(validAccelerator('CommandOrControl+Shift+Space')).toBe(true);
    expect(validAccelerator('F9')).toBe(true);
    expect(validAccelerator('V')).toBe(false);
    expect(validAccelerator('Ctrl+Shift')).toBe(false);
    expect(showAccelerator('CommandOrControl+Shift+Space')).toBe('Ctrl/Cmd+Shift+Space');
  });
});
