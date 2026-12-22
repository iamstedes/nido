import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import type { Change, PermissionRequest } from '$contract/desk-api';
import { node, session, tree } from '$lib/desk/fixtures';
import { DeskStore } from '$lib/desk/store.svelte';
import { FakeVoice } from '$lib/voice/fake-voice';
import type { DeskTransport } from '$lib/desk/transport';
import ChangeView from './ChangeView.svelte';
import PermissionActions from './PermissionActions.svelte';

const change = (over: Partial<Change> = {}): Change => ({
  kind: 'edit', added: 1, removed: 1,
  lines: [{ op: 'same', text: 'a' }, { op: 'remove', text: 'old <b>' }, { op: 'add', text: 'new' }, { op: 'gap', text: '' }], ...over,
});
const view = (c: Change) => render(ChangeView, { props: { change: c } }).body;

describe('the change of a permission', () => {
  it('says each line in words too, and shows the text as text', () => {
    const out = view(change());
    expect(out).toContain('+1 −1');
    expect(out).toMatch(/tolta:.*old &lt;b/);
    expect(out).toMatch(/aggiunta:.*new/);
    expect(out).not.toContain('per intero');
  });
  it('says when it replaces a whole file, and when it could not compare it', () => {
    expect(view(change({ kind: 'overwrite' }))).toContain('Sostituisce tutto il file');
    expect(view(change({ kind: 'write' }))).toContain('non confrontato');
    expect(view(change({ kind: 'edit_all' }))).toContain('in tutto il file');
  });
  it('says what is not shown', () => {
    expect(view(change({ hidden: 1 }))).toContain('1 riga cambiata');
    expect(view(change({ hidden: 40 }))).toContain('40 righe cambiate');
  });
  it('says when no line changes', () => {
    expect(view(change({ added: 0, removed: 0, lines: [{ op: 'gap', text: '' }] }))).toContain('Nessuna riga cambia');
    expect(view(change({ kind: 'create', added: 0, removed: 0, lines: [] }))).toContain('resta vuoto');
  });
  it('comes with the buttons, before them; an older daemon sends none', () => {
    const body = (c?: Change) => {
      const store = new DeskStore({ kind: 'tauri', nativeFocus: false } as unknown as DeskTransport, new FakeVoice({ sendText: async () => ({ status: 'sent' }) } as never));
      const n = node('claude:1', { state: 'needs_attention', attention: { kind: 'permission', title: 'edit this file?', detail: 'a.ts', context: '', requestId: 'pr_1' } });
      const at = Date.now();
      const p: PermissionRequest = { id: 'pr_1', nodeId: 'claude:1', sessionKey: 'claude:1', harness: 'claude', tool: 'Edit', title: '', detail: 'a.ts', context: '',
        createdAt: new Date(at).toISOString(), expiresAt: new Date(at + 45_000).toISOString(), state: 'open', change: c };
      store.tree = { ...tree([session('claude:1', [n])]), permissions: [p] };
      return render(PermissionActions, { props: { store, node: n } }).body;
    };
    const out = body(change());
    expect(out).toContain('Approva');
    expect(out.indexOf('Modifica proposta')).toBeGreaterThan(0);
    expect(out.indexOf('Modifica proposta')).toBeLessThan(out.indexOf('Approva'));
    expect(body()).not.toContain('Modifica proposta');
  });
});
