import { describe, expect, it, vi } from 'vitest';
import type { TextRequest, TextResult } from '$contract/desk-api';
import { DeskStore } from './store.svelte';
import type { DeskTransport, Handlers } from './transport';
import { node, session, tree } from './fixtures';
import { recipientNode } from './derive';
import { FakeVoice } from '$lib/voice/fake-voice';

function setup() {
  let h!: Handlers;
  const sendText = vi.fn(async (_id: string, _r: TextRequest) => ({ status: 'sent' }) as TextResult);
  const t = {
    kind: 'tauri', nativeFocus: false,
    start: async (x: Handlers) => { h = x; },
    decide: vi.fn(), focus: vi.fn(), sendText,
    setView: vi.fn(async () => {}), fit: vi.fn(async () => {}),
    getSettings: async () => null, saveSettings: vi.fn(), hide: vi.fn(), copy: vi.fn(async () => {}), notify: vi.fn(async () => false),
  } as unknown as DeskTransport;
  const voice = new FakeVoice({ sendText });
  const retarget = vi.spyOn(voice, 'retargetDraft');
  const store = new DeskStore(t, voice);
  return { store, voice, sendText, retarget, handlers: () => h };
}

// A session with its main agent and two subagents (one nested).
const s1 = () => session('c:1', [node('c:1', { title: 'principale' }), node('c:1/a', { title: 'explore' }), node('c:1/a/b', { title: 'nested' })]);

describe('text goes to the main agent, never to a subagent', () => {
  it('recipientNode is the session root', () => {
    const s = s1();
    expect(recipientNode(s, s.nodes[1]).id).toBe('c:1');
    expect(recipientNode(s, s.nodes[2]).id).toBe('c:1');
    expect(recipientNode(s, s.nodes[0]).id).toBe('c:1');
  });

  it('a draft typed with a subagent selected is for the main agent, and is sent there', async () => {
    const { store, sendText, handlers } = setup();
    await store.start();
    handlers().tree(tree([s1()]));
    store.select('c:1/a');
    store.setDraft('c:1/a', 'example · explore', 'controlla anche il logout');
    expect(store.draft?.nodeId).toBe('c:1');
    expect(store.draftFor('c:1')).toBe('controlla anche il logout');
    expect(await store.sendDraft()).toMatchObject({ kind: 'sent' });
    expect(sendText).toHaveBeenCalledTimes(1);
    expect(sendText).toHaveBeenCalledWith('c:1', { text: 'controlla anche il logout', submit: true });
    store.stop();
  });

  it('a draft dictated for a subagent moves to the main agent, here and in the core', async () => {
    const { store, voice, sendText, retarget, handlers } = setup();
    await store.start();
    handlers().tree(tree([s1()]));
    voice.dictate({ text: 'ferma i test', nodeId: 'c:1/a/b', target: 'example · nested', needsTarget: false });
    expect(store.draft).toMatchObject({ nodeId: 'c:1', text: 'ferma i test', needsTarget: false });
    expect(store.draft?.target).toContain('principale');
    await vi.waitFor(() => expect(retarget).toHaveBeenCalledWith('c:1'));
    expect(await store.sendDraft()).toMatchObject({ kind: 'sent' });
    expect(sendText).toHaveBeenCalledWith('c:1', expect.anything());
    expect(sendText.mock.calls.some(([id]) => id !== 'c:1')).toBe(false);
    store.stop();
  });

  it('retargeting to a subagent lands on its main agent', async () => {
    const { store, handlers } = setup();
    await store.start();
    handlers().tree(tree([s1(), session('c:2', [node('c:2')])]));
    store.setDraft('c:2', 'example · c:2', 'ciao');
    store.retarget('c:1/a', 'example · explore');
    expect(store.draft?.nodeId).toBe('c:1');
    store.stop();
  });
});
