import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import TokenTable from './TokenTable.svelte';

describe('token table', () => {
  it('leads with the whole input and says what it is made of', () => {
    const out = render(TokenTable, { props: { tokens: { input: 4, output: 256, cacheRead: 61_700, cacheWrite: 20_500 } } }).body.replace(/<[^>]*>/g, '|').replace(/\|+/g, '|');
    expect(out).toContain('|Input totale|82,2k|');
    expect(out).toContain('|Output|256|');
    expect(out).toContain('Input: 4 fuori cache, 20,5k scritti in cache, 61,7k riletti dalla cache');
  });
});
