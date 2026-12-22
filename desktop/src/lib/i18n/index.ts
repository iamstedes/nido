import { it, type Dict } from './it';

// Dotted keys of the dictionary: "inspector.focus", "permission.closed.denied"…
type Leaves<T, P extends string = ''> = {
  [K in keyof T & string]: T[K] extends string ? `${P}${K}` : Leaves<T[K], `${P}${K}.`>;
}[keyof T & string];
export type Key = Leaves<Dict>;

const dict: Dict = it;

/** t('permission.expiresIn', { s: 12 }) → "Scade tra 12 s". An unknown key comes back as is. */
export function t(key: Key | string, params: Record<string, string | number> = {}): string {
  let v: unknown = dict;
  for (const part of key.split('.')) v = (v as Record<string, unknown> | undefined)?.[part];
  if (typeof v !== 'string') return key;
  return v.replace(/\{(\w+)\}/g, (m, name: string) => (name in params ? String(params[name]) : m));
}
