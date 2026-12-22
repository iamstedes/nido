import { describe, expect, it } from 'vitest';
import type { Attention } from '$contract/desk-api';
import { at, node, session, T0 } from './fixtures';
import { markTwins } from './pill';
import { hasOwnAnswers, shortName, stateLine } from './panel';

const now = (s: number) => Date.parse(at(s));
const asks = (kind: Attention['kind']) => node('c:1', { state: 'needs_attention', attention: { kind, title: '', detail: '', context: '' } });

describe('the line under the title', () => {
  it('counts from when the state began, in minutes', () => {
    const n = node('c:1', { state: 'needs_attention', stateSince: at(600), startedAt: T0 });
    expect(stateLine(n, now(630))).toBe('ti aspetta da poco');
    expect(stateLine(n, now(600 + 125))).toBe('ti aspetta da 2 min');
    expect(stateLine(node('c:1'), now(3600 * 2))).toMatch(/^al lavoro da 2 h/);
  });
  it('gives no time to a state at rest, nor when it is unknown or ahead', () => {
    expect(stateLine(node('c:1', { state: 'completed' }), now(600))).toBe('finito');
    expect(stateLine(node('c:1', { stateSince: '' }), now(600))).toBe('al lavoro');
    expect(stateLine(node('c:1', { stateSince: at(900) }), now(600))).toBe('al lavoro da poco');
  });
});

describe('the short name of a recipient', () => {
  const a = session('c:1', [node('c:1')], { folder: 'shop' });
  it('is the folder, when only one open session has it', () => {
    expect(shortName([a, session('c:2', [node('c:2')], { folder: 'site' })], a)).toBe('shop');
    expect(shortName([a, session('c:2', [node('c:2')], { folder: 'shop', ended: true })], a)).toBe('shop');
  });
  it('is not enough with two open sessions in one folder, or without a folder', () => {
    expect(shortName([a, session('c:2', [node('c:2')], { folder: 'shop' })], a)).toBeNull();
    // As in the app: twins without a title get a time in their label, and the whole name stays in sight.
    const twins = [session('c:1', [node('c:1')], { folder: 'shop' }), session('c:2', [node('c:2')], { folder: 'shop', startedAt: at(600) })];
    markTwins(twins);
    expect(shortName(twins, twins[0])).toBeNull();
    const none = session('c:3', [node('c:3')], { folder: '' });
    expect(shortName([none], none)).toBeNull();
  });
});

it('only a question and a permission have their own answers', () => {
  expect((['question', 'permission', 'input', 'error'] as const).map((k) => hasOwnAnswers(asks(k)))).toEqual([true, true, false, false]);
  expect(hasOwnAnswers(node('c:1'))).toBe(false);
});
