import { describe, expect, it } from 'vitest';
import { node, session } from './fixtures';
import { restLine, splitSubagents } from './list';

const sub = (id: string, state: 'working' | 'completed' | 'idle' | 'needs_attention') => node(`claude:a/${id}`, { state });

describe('the session list', () => {
  it('keeps in sight the subagents that need the person and puts the others behind one line', () => {
    const s = session('claude:a', [node('claude:a'), sub('1', 'working'), sub('2', 'needs_attention'), sub('3', 'completed')]);
    const { shown, rest } = splitSubagents(s, (n) => n.state === 'needs_attention');
    expect(shown.map((n) => n.id)).toEqual(['claude:a/2']);
    expect(rest.map((n) => n.id)).toEqual(['claude:a/1', 'claude:a/3']);
  });

  it('says how many there are and how they are doing', () => {
    expect(restLine([sub('1', 'working'), sub('2', 'working'), sub('3', 'completed')], false)).toBe('3 subagenti: 2 al lavoro, 1 finito');
    expect(restLine([sub('1', 'working'), sub('2', 'completed'), sub('3', 'completed')], true)).toBe('Altri 3 subagenti: 1 al lavoro, 2 finiti');
  });

  it('is shorter when they all do the same', () => {
    expect(restLine([sub('1', 'idle')], false)).toBe('1 subagente, in pausa');
    expect(restLine([sub('1', 'completed')], true)).toBe('Un altro subagente, finito');
    expect(restLine([sub('1', 'completed'), sub('2', 'completed')], false)).toBe('2 subagenti, finiti');
  });
});
