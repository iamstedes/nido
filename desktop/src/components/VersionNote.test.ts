import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import VersionNote from './VersionNote.svelte';
import AgentsPanel from './AgentsPanel.svelte';
import type { Tree } from '$contract/desk-api';

const note = (props: { tested?: string; list?: string }) => render(VersionNote, { props }).body;

describe('Claude Code version note', () => {
  it('says so, plainly, for a version not tried yet', () => {
    const out = note({ tested: 'no', list: '2.1.346, 2.1.352, 2.1.353' });
    expect(out).toContain('Versione non ancora provata con Nidō (provate: 2.1.346, 2.1.352, 2.1.353)');
    expect(out).toContain('può dipendere da questo');
  });
  it('still says it when the daemon names no list', () => {
    expect(note({ tested: 'no' })).toContain('Versione non ancora provata con Nidō.');
  });
  it('shows nothing for a tried or an unknown version', () => {
    expect(note({ tested: 'yes', list: 'x' })).not.toContain('provata');
    expect(note({ list: 'x' })).not.toContain('provata');
  });
});

function tree(version: string | undefined, tested: 'yes' | 'no' | undefined, found = true): Tree {
  return {
    server: {
      version: 't', apiVersion: '1.11', time: '2026-12-19T10:00:00Z', hooksClaude: 'installed', hooksCodex: 'missing',
      claudeTested: '2.1.346, 2.1.352, 2.1.353',
      agents: [{ harness: 'claude', found, version, versionTested: tested }, { harness: 'codex', found: true }],
    },
    sessions: [], permissions: [], journalSeq: 0, pendingRuns: [],
  } as Tree;
}
const panel = (t: Tree) => render(AgentsPanel, { props: { store: { tree: t, nativeFocus: false } as never } }).body;

describe('Settings, Strumenti', () => {
  it('shows the installed version and the note when it is not tried', () => {
    const out = panel(tree('2.2.0', 'no'));
    expect(out).toContain('Versione 2.2.0');
    expect(out).toContain('Versione non ancora provata con Nidō');
  });
  it('shows the version without a note when it is tried', () => {
    const out = panel(tree('2.1.353', 'yes'));
    expect(out).toContain('Versione 2.1.353');
    expect(out).not.toContain('non ancora provata');
  });
  it('still renders for a daemon older than 1.4, which sends no agents', () => {
    const old = tree(undefined, undefined);
    delete (old.server as { agents?: unknown }).agents;
    const out = panel(old);
    expect(out).not.toContain('data-claude-version');
    expect(out).not.toContain('non ancora provata');
  });
  it('shows no version line when it is not known', () => {
    const out = panel(tree(undefined, undefined));
    expect(out).not.toContain('data-claude-version');
    expect(out).not.toContain('non ancora provata');
  });
});
