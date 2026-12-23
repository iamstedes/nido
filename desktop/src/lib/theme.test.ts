import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { it as dict } from '$lib/i18n/it';
import { asTheme, THEMES } from './theme.svelte';

const css = readFileSync(new URL('../themes.css', import.meta.url), 'utf8');
const tokens = (name: string) => {
  const block = css.match(new RegExp(`data-theme='${name}'\\] \\{([^}]*)\\}`))![1];
  return Object.fromEntries([...block.matchAll(/--([\w-]+): ([^;]+);/g)].map((m) => [m[1], m[2]]));
};
const lum = (hex: string) => {
  const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255).map((v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
const contrast = (a: string, b: string) => {
  const [hi, lo] = [lum(a), lum(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
};

describe('themes', () => {
  it('falls back to the first theme for a name it does not know', () => {
    expect(asTheme(null)).toBe('essenziale');
    expect(asTheme('gone')).toBe('essenziale');
    expect(asTheme('carta')).toBe('carta');
  });

  it.each(THEMES)('%s has a name and every token', (name) => {
    expect(dict.settings.themes[name]).toBeTruthy();
    expect(Object.keys(tokens(name)).sort()).toEqual(Object.keys(tokens(THEMES[0])).sort());
  });

  // WCAG AA for small text, on every background a text can be on.
  it.each(THEMES)('%s can be read', (name) => {
    const c = tokens(name);
    const card = c.card.startsWith('#') ? c.card : c.ground;
    for (const text of ['ink', 'text', 'soft', 'muted', 'orange', 'err'])
      for (const [on, bg] of Object.entries({ ground: c.ground, island: c['island-solid'], card, term: c.term }))
        expect(contrast(c[text], bg), `${text} on ${on}`).toBeGreaterThanOrEqual(4.5);
    for (const text of ['ink', 'text', 'soft']) expect(contrast(c[text], c.raised), `${text} on raised`).toBeGreaterThanOrEqual(4.5);
    expect(contrast(c['on-main'], c.main)).toBeGreaterThanOrEqual(4.5);
    expect(contrast(c['on-main'], c['main-hover'])).toBeGreaterThanOrEqual(4.5);
    expect(contrast(c['on-orange'], c.orange)).toBeGreaterThanOrEqual(4.5);
    // Marks and the focus ring: 3:1.
    for (const mark of ['ok', 'done', 'finish', 'focus']) expect(contrast(c[mark], card), mark).toBeGreaterThanOrEqual(3);
    expect(contrast(c.finish, c['island-solid']), 'finish on the pill').toBeGreaterThanOrEqual(3);
  });
});
