import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import type { Attention, SessionTree } from '$contract/desk-api';
import { node, session, tree } from '$lib/desk/fixtures';
import { DeskStore, type Draft } from '$lib/desk/store.svelte';
import { FakeVoice } from '$lib/voice/fake-voice';
import type { DeskTransport } from '$lib/desk/transport';
import Inspector from './Inspector.svelte';

const caps = { status: true, answer: false, focus: true, copy: true, send: true, choose: false };
const ask = (kind: Attention['kind']) => ({ state: 'needs_attention' as const, attention: { kind, title: 'quale colore?', detail: 'npm test', context: 'bash · ~/dev/example' } });

function panel(s: SessionTree, opts: { others?: SessionTree[]; draft?: Partial<Draft>; id?: string } = {}) {
  const transport = { kind: 'tauri', nativeFocus: false } as unknown as DeskTransport;
  const store = new DeskStore(transport, new FakeVoice({ sendText: async () => ({ status: 'sent' }) } as never));
  store.tree = tree([s, ...(opts.others ?? [])]);
  if (opts.draft) store.draft = { nodeId: s.rootId, target: 'example', text: 'ciao', ...opts.draft } as Draft;
  const n = s.nodes.find((x) => x.id === (opts.id ?? s.rootId))!;
  return render(Inspector, { props: { store, node: n, session: s } }).body;
}
const one = (over = {}, s: Partial<SessionTree> = {}) => session('claude:1', [node('claude:1', over)], { capabilities: caps, ...s });

describe('one thing to do at a time', () => {
  it('at work: a field to write, and the technical data away', () => {
    const out = panel(one({ model: 'model-x' }));
    expect(out).toContain('Scrivi a example…');
    expect(out).toContain('Dettagli');
    for (const s of ['model-x', 'Token', 'Porta in primo piano', 'Dimmi lo stato']) expect(out).not.toContain(s);
  });
  it('a question or a permission: no second field', () => {
    for (const kind of ['question', 'permission'] as const) expect(panel(one(ask(kind)))).not.toContain('Scrivi a example');
  });
  it('a free prompt and an error have no answers of their own: the field stays', () => {
    for (const kind of ['input', 'error'] as const) expect(panel(one(ask(kind)))).toContain('Scrivi a example…');
  });
  it('a permission says what runs and where', () => {
    const out = panel(one(ask('permission')));
    expect(out).toContain('npm test');
    expect(out).toContain('bash · ~/dev/example');
  });
});

describe('nothing is lost out of sight', () => {
  it('Discard never takes the place of “Send when it finishes”, which goes away with the turn', () => {
    const out = panel(one(), { draft: {} });
    expect(out.indexOf('Scarta')).toBeGreaterThan(-1);
    expect(out.indexOf('Scarta')).toBeLessThan(out.indexOf('Invia quando finisce'));
  });
  it('a draft put away by a question leaves a line to open it', () => {
    const out = panel(one(ask('question')), { draft: {} });
    expect(out).toContain('Hai una bozza');
    expect(out).toContain('Apri');
  });
  it('so does a draft for someone else, with its name', () => {
    const other = session('claude:2', [node('claude:2')], { folder: 'altro' });
    expect(panel(one(ask('question')), { others: [other], draft: { nodeId: 'claude:2', target: 'altro · task' } })).toContain('Hai una bozza per altro · task');
  });
  it('a dictated draft is always open, with its whole recipient', () => {
    const out = panel(one(ask('question')), { draft: { dictated: true } });
    expect(out).toContain('ciao');
    expect(out).toContain('A: example · task claude:1 (Claude, app)');
  });
  it('a preview is still called a preview', () => {
    expect(panel(one({ state: 'completed', lastMessage: 'fatto' }))).toContain('anteprima');
  });
});

it('a double click on «Invia» sends once', () => {
  expect(panel(one(), { draft: {} })).toMatch(/<button type="submit"[^>]* data-once/);
});

describe('who receives the text', () => {
  it('two open sessions in one folder: the whole name', () => {
    expect(panel(one(), { others: [session('claude:2', [node('claude:2')])] })).toContain('A: example · task claude:1 (Claude, app)');
    expect(panel(one())).not.toContain('A: example');
  });
  it('a subagent: said that the main agent gets it', () => {
    const s = session('claude:1', [node('claude:1'), node('claude:1/a')], { capabilities: caps });
    expect(panel(s, { id: 'claude:1/a' })).toContain('Il testo va all&#39;agente principale di example'.replace('&#39;', "'"));
  });
  it('where it can only copy, the button says so and the reason is one click away', () => {
    const out = panel(one({}, { surface: 'editor', capabilities: { ...caps, send: false, sendBlock: 'not_run' } as never }));
    expect(out).toContain('Copia negli appunti');
    expect(out).toContain('Perché?');
    expect(out).not.toMatch(/>\s*Invia\s*</);
  });
});
