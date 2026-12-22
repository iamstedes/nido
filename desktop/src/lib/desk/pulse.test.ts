import { describe, expect, it } from 'vitest';
import { pulseChanges } from './pulse';

describe('pulseChanges', () => {
  const n = (id: string, state: 'working' | 'needs_attention' | 'completed' | 'idle') => ({ id, state });

  it('does not pulse what it sees for the first time', () => {
    const { next, pulsed } = pulseChanges(new Map(), [n('a', 'completed'), n('b', 'working')]);
    expect(pulsed).toEqual([]);
    expect(next.get('a')).toBe('completed');
  });
  it('pulses when a node finishes, also after waiting for the user', () => {
    const prev = new Map<string, 'working' | 'needs_attention'>([['a', 'working'], ['b', 'needs_attention']]);
    expect(pulseChanges(prev, [n('a', 'completed'), n('b', 'completed')]).pulsed).toEqual(['a', 'b']);
  });
  it('does not pulse for working or waiting: those are states', () => {
    const prev = new Map<string, 'completed'>([['a', 'completed'], ['b', 'completed']]);
    expect(pulseChanges(prev, [n('a', 'working'), n('b', 'needs_attention')]).pulsed).toEqual([]);
  });
  it('does not pulse again while nothing changes', () => {
    const prev = new Map<string, 'completed'>([['a', 'completed']]);
    expect(pulseChanges(prev, [n('a', 'completed')]).pulsed).toEqual([]);
  });
  it('forgets a node that left, so it is new when it comes back', () => {
    const first = pulseChanges(new Map(), [n('a', 'working')]);
    const gone = pulseChanges(first.next, []);
    expect(gone.next.size).toBe(0);
    expect(pulseChanges(gone.next, [n('a', 'completed')]).pulsed).toEqual([]);
  });
});
