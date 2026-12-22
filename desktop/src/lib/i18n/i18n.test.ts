import { describe, expect, it } from 'vitest';
import { t } from './index';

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
