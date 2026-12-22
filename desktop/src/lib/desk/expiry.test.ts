import { describe, expect, it } from 'vitest';
import { expiryFraction } from './expiry';
import { at } from './fixtures';

describe('expiryFraction', () => {
  const p = { createdAt: at(0), expiresAt: at(40) };
  it('runs from 1 to 0 over the life of the request', () => {
    expect(expiryFraction(p, Date.parse(at(0)))).toBe(1);
    expect(expiryFraction(p, Date.parse(at(10)))).toBe(0.75);
    expect(expiryFraction(p, Date.parse(at(39.5)))).toBe(0.025);
  });
  it('is 0 once the request is over, and never above 1 before it began', () => {
    expect(expiryFraction(p, Date.parse(at(40)))).toBe(0);
    expect(expiryFraction(p, Date.parse(at(90)))).toBe(0);
    expect(expiryFraction(p, Date.parse(at(-5)))).toBe(1);
  });
  it('copes with a garbage date', () => {
    expect(expiryFraction({ createdAt: 'x', expiresAt: 'y' }, 0)).toBe(0);
  });
});
