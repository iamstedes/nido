import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import type { PermissionRequest } from '$contract/desk-api';
import { node, session, tree } from '$lib/desk/fixtures';
import { DeskStore } from '$lib/desk/store.svelte';
import type { DeskTransport } from '$lib/desk/transport';
import PermissionActions from './PermissionActions.svelte';

function draw() {
  const asking = node('a', { state: 'needs_attention', attention: { kind: 'permission', title: '', detail: '', context: '', requestId: 'p' } });
  const request: PermissionRequest = {
    id: 'p', nodeId: 'a', sessionKey: 'a', harness: 'claude', tool: 'Bash', title: '', detail: 'ls', context: '',
    createdAt: new Date(Date.now()).toISOString(), expiresAt: new Date(Date.now() + 3_600_000).toISOString(), state: 'open',
  };
  const store = new DeskStore({ kind: 'browser', nativeFocus: false } as unknown as DeskTransport);
  store.tree = tree([session('a', [asking])], { permissions: [request] });
  return render(PermissionActions, { props: { store, node: asking } }).body;
}

describe('PermissionActions', () => {
  it('does not have a screen reader say the seconds left one by one', () => {
    const left = draw().match(/<span class="left[^>]*>/)?.[0];
    expect(left).toContain('role="timer"');
    expect(left).not.toContain('aria-live');
  });
});
