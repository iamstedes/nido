import { describe, expect, it } from 'vitest';
import { node, session } from './fixtures';
import { pillBirds, birdLabel, birdName, whoAsks, nodeName, markTwins, folderLabel } from './pill';

describe('pill', () => {
  it('keeps waiting and speaking birds visible without rearranging the rest', () => {
    const ids = ['a','b','c','d','e','f','g'];
    const nodes = ids.map(id => node(id, { state: id === 'g' ? 'needs_attention' : 'working' }));
    const {shown, extra} = pillBirds([session('work',nodes)], {f:true});
    expect(shown.map(b=>b.node.id)).toEqual(['a','b','c','f','g']);
    expect(extra).toBe(2);
  });
  it('holds the same birds while one is dragged, whoever turns up', () => {
    const nodes = ['a','b','c','d','e','f','g'].map(id => node(id, { state: id === 'a' ? 'idle' : 'working' }));
    const {shown, extra} = pillBirds([session('work',nodes)], {}, ['a','c','gone']);
    expect(shown.map(b=>b.node.id)).toEqual(['a','c']);
    expect(extra).toBe(5);
  });
  it('excludes closed sessions from the count', () => {
    expect(pillBirds([session('a',[node('a')],{ended:true})],{})).toEqual({shown:[],extra:0});
  });
  it('names the session and distinguishes children even without titles', () => {
    const s = session('a', [], { title: ' Fix auth ' });
    expect(birdLabel(s, node('a'))).toBe('Fix auth');
    expect(birdLabel(s, node('a/b'))).toBe('Fix auth · task a/b');
    expect(birdLabel(session('a', []), node('a/b', {title:''}))).toBe('example · general-purpose');
  });
  it('says who asks only when the folder is not enough', () => {
    expect(whoAsks(session('a', []), node('a'))).toBe('');
    expect(whoAsks(session('a', []), node('a/b'))).toBe('example · task a/b');
    expect(whoAsks(session('a', [], { title: 'Fix auth' }), node('a'))).toBe('Fix auth');
  });
  it('keeps the session and the subagent apart, so a long session name can be cut alone', () => {
    const s = session('a', [], { title: 'Fix auth' });
    expect(birdName(s, node('a'))).toEqual({ session: 'Fix auth', own: '' });
    expect(birdName(s, node('a/b'))).toEqual({ session: 'Fix auth', own: 'task a/b' });
  });
});

describe('a cloud session without a title (contract 1.9)', () => {
  it('is named as a cloud session, not "main"', () => {
    const s = { ...session('claude:served:session_01Example', []), title: '', folder: 'example', surface: 'cloud' as const };
    expect(birdLabel(s, node('claude:served:session_01Example', { title: '' }))).toBe('example · sessione cloud');
    expect(nodeName(s, node('claude:served:session_01Example', { title: '' }))).toBe('sessione cloud');
    expect(nodeName({ surface: 'cli' }, node('a', { title: '' }))).toBe('main');
  });
});

describe('two sessions of one folder without a title', () => {
  const at = (h: number, m: number, s = 0) => new Date(2026, 0, 2, h, m, s).toISOString();
  const open = (key: string, startedAt: string, over = {}) => session(key, [node(key)], { startedAt, ...over });
  const labels = (list: ReturnType<typeof open>[]) => {
    markTwins(list);
    return list.map(folderLabel);
  };

  it('are told apart by when they started', () => {
    expect(labels([open('a', at(9, 5)), open('b', at(14, 30))])).toEqual(['example · dalle 09:05', 'example · dalle 14:30']);
    expect(labels([open('a', at(9, 5, 1)), open('b', at(9, 5, 40))])).toEqual(['example · dalle 09:05:01', 'example · dalle 09:05:40']);
  });
  it('are left as they are with a title, alone, in another folder, of another tool or closed', () => {
    const list = [open('a', at(9, 0)), open('b', at(9, 1), { title: 'Fix' }), open('c', at(9, 2), { folder: 'other' }), open('d', at(9, 3), { ended: true }), open('codex:e', at(9, 4))];
    expect(labels(list)).toEqual(['example', 'example', 'other', 'example', 'example']);
  });
});
