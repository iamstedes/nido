import { describe, expect, it, vi } from 'vitest';
import type { Node } from '$contract/desk-api';
import { answerKey, answerShown, loadAnswer } from './answer';
import { answer, node } from './fixtures';
import { DeskError } from './transport';

describe('answerShown', () => {
  it('a whole final answer is markdown and not labelled', () => {
    expect(answerShown(answer('claude:1'), 'anteprima')).toEqual({ text: answer('claude:1').text, markdown: true, preview: false });
  });

  it('source "preview" is labelled anteprima even when complete', () => {
    expect(answerShown(answer('claude:1', { source: 'preview', complete: true }), '')).toMatchObject({ markdown: true, preview: true });
  });

  it('an answer cut at 64 KiB (complete: false) is labelled anteprima', () => {
    expect(answerShown(answer('claude:1', { complete: false }), '')).toMatchObject({ markdown: true, preview: true });
  });

  it('a transcript answer counts as whole when complete', () => {
    expect(answerShown(answer('claude:1', { source: 'transcript' }), '')).toMatchObject({ preview: false });
  });

  it('no answer from the daemon: the bounded lastMessage, plain and labelled anteprima', () => {
    expect(answerShown(null, 'fatto **così**')).toEqual({ text: 'fatto **così**', markdown: false, preview: true });
  });

  it('source "none" or an empty text falls back to lastMessage', () => {
    expect(answerShown(answer('claude:1', { source: 'none', text: '', plain: '', complete: false }), 'ciao')).toEqual({ text: 'ciao', markdown: false, preview: true });
    expect(answerShown(answer('claude:1', { text: '  \n' }), 'ciao')).toMatchObject({ markdown: false, preview: true });
  });

  it('nothing to show when there is neither', () => {
    expect(answerShown(null, undefined)).toBeNull();
    expect(answerShown(null, '  ')).toBeNull();
    expect(answerShown(answer('claude:1', { source: 'none', text: '' }), '')).toBeNull();
  });
});

describe('answerKey', () => {
  it('changes with the message, the state and the end, not with other fields', () => {
    const base = node('claude:1', { lastMessage: 'a' }) as Node;
    expect(answerKey(base)).toBe(answerKey(node('claude:1', { lastMessage: 'a', costUsd: 9, tokens: { input: 9, output: 9, cacheRead: 9, cacheWrite: 9 } })));
    expect(answerKey(base)).not.toBe(answerKey({ ...base, lastMessage: 'b' }));
    expect(answerKey(base)).not.toBe(answerKey({ ...base, state: 'completed' }));
    expect(answerKey(base)).not.toBe(answerKey({ ...base, endedAt: '2026-12-10T14:40:00Z' }));
    expect(answerKey(base)).not.toBe(answerKey({ ...base, id: 'claude:2' }));
  });
});

describe('loadAnswer', () => {
  it('returns the answer', async () => {
    const a = answer('claude:1');
    const answerFn = vi.fn(async () => a);
    expect(await loadAnswer({ answer: answerFn }, 'claude:1')).toBe(a);
    expect(answerFn).toHaveBeenCalledWith('claude:1');
  });

  it('is null when the daemon is old, the node unknown or the connection is gone', async () => {
    expect(await loadAnswer({ answer: async () => { throw new DeskError(404, 'not found'); } }, 'x')).toBeNull();
    expect(await loadAnswer({ answer: async () => { throw new DeskError(0, 'down'); } }, 'x')).toBeNull();
    expect(await loadAnswer({ answer: async () => ({}) as never }, 'x')).toBeNull();
  });
});
