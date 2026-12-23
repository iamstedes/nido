import { afterEach, describe, expect, it } from 'vitest';
import { asChoice, DICTS, setLanguage, setSystemLanguage, systemLocale, t } from './index';

const flat = (d: object, prefix = ''): [string, string][] =>
  Object.entries(d).flatMap(([k, v]) => (typeof v === 'string' ? [[prefix + k, v]] : flat(v, `${prefix}${k}.`)));
const holes = (s: string) => [...s.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort().join();

describe('two languages', () => {
  afterEach(() => setLanguage('it'));

  it('have the same keys and placeholders', () => {
    const en = flat(DICTS.en);
    expect(en.map(([k]) => k).sort()).toEqual(flat(DICTS.it).map(([k]) => k).sort());
    const it_ = new Map(flat(DICTS.it));
    for (const [k, v] of en) expect(holes(v), k).toBe(holes(it_.get(k)!));
  });
  it('switches without a restart', () => {
    setLanguage('en');
    expect(t('permission.expiresIn', { s: 12 })).toBe('Expires in 12 s');
    setLanguage('it');
    expect(t('permission.expiresIn', { s: 12 })).toBe('Scade tra 12 s');
  });
  it('follows the system: Italian, else English', () => {
    expect([systemLocale('it-IT'), systemLocale('en-GB'), systemLocale('fr-FR'), systemLocale(undefined)]).toEqual(['it', 'en', 'en', 'en']);
    expect(asChoice('de')).toBe('system');
  });
  it("takes the system's language from the core, unless the person chose one", () => {
    setLanguage('system');
    setSystemLanguage('it');
    expect(t('tray.quit')).toBe('Esci');
    setSystemLanguage('en');
    expect(t('tray.quit')).toBe('Quit');
    setLanguage('it');
    setSystemLanguage('en');
    expect(t('tray.quit')).toBe('Esci');
    setLanguage('system');
    expect(t('tray.quit')).toBe('Quit');
  });
});

describe('t', () => {
  it('fills placeholders', () => {
    expect(t('permission.expiresIn', { s: 12 })).toBe('Scade tra 12 s');
    expect(t('permission.closed.denied')).toBe('Negato');
  });
  it('returns unknown keys as they are', () => {
    expect(t('nope.nothing')).toBe('nope.nothing');
  });
});

describe('what the UI no longer says', () => {
  it('has no cost or spend text: users on a subscription are not billed per use', () => {
    for (const key of ['spend.label', 'inspector.cost', 'inspector.costInexact', 'inspector.sessionCost']) {
      expect(t(key), key).toBe(key);
    }
  });
  it('has no copy hint under the send form', () => {
    expect(t('inspector.copyHint')).toBe('inspector.copyHint');
  });
  it('names the copy-only button as a copy, never as a send', () => {
    expect(t('inspector.copy')).toBe('Copia negli appunti');
    expect(t('inspector.copiedOnly')).toMatch(/^Copiato negli appunti: incollalo tu/);
    expect(t('inspector.copiedOnly')).toMatch(/La bozza resta qui\.$/);
  });
});
