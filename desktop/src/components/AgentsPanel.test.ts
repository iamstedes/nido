import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import { DeskStore } from '$lib/desk/store.svelte';
import { tree } from '$lib/desk/fixtures';
import type { DeskTransport } from '$lib/desk/transport';
import AgentsPanel from './AgentsPanel.svelte';

/** What the closed lines say: the text outside the inside of each section. */
function lines(server: Record<string, unknown>): string {
  const store = new DeskStore({ kind: 'browser', nativeFocus: false } as unknown as DeskTransport);
  const base = tree([]);
  store.tree = { ...base, server: { ...base.server, agents: undefined, ...server } } as unknown as typeof base;
  return render(AgentsPanel, { props: { store } }).body.replace(/<div class="inside[\s\S]*?<\/details>/g, '');
}

describe('the tools in the settings', () => {
  it('says which hooks are to be put right', () => {
    const agents = [{ harness: 'claude', found: true, version: '2.1.353' }, { harness: 'codex', found: false }];
    const out = lines({ agents, hooksClaude: 'outdated', hooksCodex: 'missing' });
    expect(out).toContain('Hook da reinstallare');
    // Not on this computer: nothing to put right.
    expect(out).not.toContain('mancanti');
  });

  it('says the state of the hooks also when the daemon does not say if the tool is there', () => {
    const out = lines({ hooksClaude: 'missing', hooksCodex: 'installed' });
    expect(out).toContain('hook mancanti');
    expect(out).toContain('hook installati');
  });
});
