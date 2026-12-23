import en from './en.json';
import { it, type Dict } from './it';
import { localePref, type Locale } from './locale.svelte';

export { asChoice, localePref, numberLocale, setLanguage, setSystemLanguage, systemLocale, LOCALES, type Locale, type LanguageChoice } from './locale.svelte';

// Dotted keys of the dictionary: "inspector.focus", "permission.closed.denied"…
type Leaves<T, P extends string = ''> = {
  [K in keyof T & string]: T[K] extends string ? `${P}${K}` : Leaves<T[K], `${P}${K}.`>;
}[keyof T & string];
export type Key = Leaves<Dict>;

// The Italian file defines the keys; the compiler refuses an English one that lacks any.
export const DICTS: Record<Locale, Dict> = { it, en };

/** t('permission.expiresIn', { s: 12 }) → "Expires in 12 s", in the person's language. An unknown key comes back as is. */
export function t(key: Key | string, params: Record<string, string | number> = {}): string {
  let v: unknown = DICTS[localePref.current];
  for (const part of key.split('.')) v = (v as Record<string, unknown> | undefined)?.[part];
  if (typeof v !== 'string') return key;
  return v.replace(/\{(\w+)\}/g, (m, name: string) => (name in params ? String(params[name]) : m));
}
