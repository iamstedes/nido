import { describe, expect, it } from 'vitest';
import { repeatLine } from './repeat';
import { pendingQuestion, sessionState, waitingNodes } from './derive';
import { node, session, tree } from './fixtures';

describe('going in circles', () => {
  it('says what was repeated and how many times', () => {
    expect(repeatLine({ tool: 'Bash', failures: 4 })).toBe('Ha ripetuto 4 volte lo stesso comando senza riuscirci');
    expect(repeatLine({ tool: 'Edit', failures: 3 })).toBe('Ha ripetuto 3 volte la stessa operazione (Edit) senza riuscirci');
  });

  it('leaves the node at work: nobody is waiting and nothing opens', () => {
    const s = session('claude:a', [node('claude:a', { repeat: { tool: 'Bash', failures: 5 } })]);
    expect(sessionState(s)).toBe('working');
    expect(waitingNodes(tree([s]))).toEqual([]);
    expect(pendingQuestion(tree([s]))).toBeNull();
  });
});
