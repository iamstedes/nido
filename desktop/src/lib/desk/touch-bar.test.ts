import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import type { PermissionRequest } from '$contract/desk-api';
import { THEMES } from '$lib/theme.svelte';
import { firstRow, STILL_ROWS } from '$lib/pixel/still';
import { at, node, session, T0, tree } from './fixtures';
import { answered, BAR_COLOURS, barNode, barView, stateColour } from './touch-bar';

const now = Date.parse(at(10));
const permission = (id: string, nodeId: string, over: Partial<PermissionRequest> = {}): PermissionRequest => ({
  id, nodeId, sessionKey: nodeId, harness: 'claude', tool: 'Bash', title: 'run this command?', detail: 'npm test', context: '',
  createdAt: T0, expiresAt: at(45), state: 'open', ...over,
});
const asking = (key: string, requestId: string) =>
  session(key, [node(key, { state: 'needs_attention', attention: { kind: 'permission', title: '', detail: '', context: '', requestId } })], { folder: key });
const plain = (key: string, state: 'working' | 'idle' | 'completed', since = T0) => session(key, [node(key, { state, stateSince: since })], { folder: key });
const draw = (t: ReturnType<typeof tree>, over: Partial<Parameters<typeof barView>[2]> = {}, selected: string | null = null) =>
  barView(t, barNode(t, selected, null, now)!, { now, theme: 'essenziale', bird: '', sending: false, note: '', ...over });

describe('which agent is on the bar', () => {
  it('a permission first, the oldest; another one does not take its place', () => {
    const t = tree([plain('a', 'working'), asking('c', 'p2'), asking('b', 'p1')], { permissions: [permission('p1', 'b'), permission('p2', 'c')] });
    expect(barNode(t, null, null, now)?.request?.id).toBe('p1');
    expect(barNode(t, 'a', 'c', now)?.request?.id).toBe('p1');
    // The one open in the pill is the one the person is reading.
    expect(barNode(t, 'c', null, now)?.request?.id).toBe('p2');
  });
  it('an expired or closed request has no buttons', () => {
    const t = tree([asking('b', 'p1')], { permissions: [permission('p1', 'b', { expiresAt: at(9) })] });
    expect(barNode(t, null, null, now)?.request).toBeUndefined();
    expect(draw(t).ask).toBeNull();
  });
  it('stays on the same agent among equals', () => {
    const t = tree([plain('a', 'working'), plain('b', 'working')]);
    expect(barNode(t, null, null, now)?.node.id).toBe('a');
    expect(barNode(t, null, 'b', now)?.node.id).toBe('b');
  });
  it('shows the end of a session before going to one still at work', () => {
    const t = tree([plain('b', 'working'), plain('a', 'completed', at(8))]);
    expect(barNode(t, null, 'a', now)?.node.id).toBe('a');
    expect(barNode(t, null, 'a', now + 10_000)?.node.id).toBe('b');
  });
  it('nothing without open sessions', () => {
    expect(barNode(null, null, null, now)).toBeNull();
    expect(barNode(tree([session('a', [node('a')], { ended: true })]), null, null, now)).toBeNull();
  });
});

describe('what it says', () => {
  it('a permission: what it wants to do, on one line, with the two answers of the contract', () => {
    const v = draw(tree([asking('shop', 'p1')], { permissions: [permission('p1', 'shop', { detail: 'npm test\n  -- --watch' })] }));
    expect(v.line).toBe('Vuole eseguire un comando: npm test -- --watch');
    expect(v.ask).toMatchObject({ id: 'p1', approve: 'Approva', deny: 'Nega', enabled: true });
  });
  it('no buttons, no tokens and no money otherwise', () => {
    const v = draw(tree([plain('shop', 'working'), plain('b', 'idle')]));
    expect(v).toMatchObject({ line: 'al lavoro da poco', lineColor: '#ffffff', ask: null, count: '2 sessioni aperte' });
    expect(JSON.stringify(v)).not.toMatch(/token|\$/);
  });
  it('disables both buttons while an answer leaves', () => {
    const t = tree([asking('b', 'p1')], { permissions: [permission('p1', 'b')] });
    expect(draw(t, { sending: true }).ask?.enabled).toBe(false);
  });
});

describe('a touch', () => {
  it('answers only the request it was drawn for, while it is open', () => {
    const t = tree([asking('b', 'p2')], { permissions: [permission('p2', 'b')] });
    expect(answered(t, { id: 'p1', decision: 'allow' })).toBeUndefined();
    expect(answered(t, { id: 'p2', decision: 'allow' })?.id).toBe('p2');
  });
});

describe('the colours', () => {
  const css = readFileSync(new URL('../../themes.css', import.meta.url), 'utf8');
  it.each(THEMES)('%s: those of the pill, Essential for the light one', (name) => {
    const block = css.match(new RegExp(`data-theme='${name === 'carta' ? 'essenziale' : name}'\\] \\{([^}]*)\\}`))![1];
    for (const [token, value] of Object.entries(BAR_COLOURS[name])) expect(block, token).toContain(`--${token}: ${value};`);
  });
  it('an error is not a plain wait', () => {
    const wait = (kind: 'error' | 'question') => stateColour({ state: 'needs_attention', attention: { kind, title: '', detail: '', context: '' } }, 'essenziale');
    expect([wait('error'), wait('question')]).toEqual(['#ff8a8a', '#ff7a1a']);
  });
});

describe('the still bird', () => {
  const frame = (row: number) => {
    const data = new Uint8ClampedArray(40 * 34 * 4);
    data[row * 40 * 4 + 3] = 255;
    return { data, width: 40, height: 34 };
  };
  it('starts at the first row drawn and always has 30', () => {
    expect([firstRow(frame(0)), firstRow(frame(3)), firstRow(frame(20))]).toEqual([0, 3, 34 - STILL_ROWS]);
  });
});
