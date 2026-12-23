// The language of the app: the system's (Italian, else English) or the one the
// person chose in the settings, kept in localStorage.
const KEY = 'nido.language';

export const LOCALES = ['en', 'it'] as const;
export type Locale = (typeof LOCALES)[number];
export type LanguageChoice = Locale | 'system';

/** A stored value that is not a language (any more) follows the system. */
export const asChoice = (v: string | null | undefined): LanguageChoice => LOCALES.find((x) => x === v) ?? 'system';

export const systemLocale = (tag: string | undefined = globalThis.navigator?.language): Locale =>
  tag?.toLowerCase().split(/[-_]/)[0] === 'it' ? 'it' : 'en';

// What the core says the system's language is; without it, the webview's word.
let system: Locale | undefined;

const resolve = (choice: LanguageChoice): Locale => (choice === 'system' ? (system ?? systemLocale()) : choice);

const stored = asChoice(globalThis.localStorage?.getItem(KEY));

export const localePref = $state({ choice: stored, current: resolve(stored) });

/** The core knows the system's language better than the webview: on macOS
 * navigator.language can follow the languages the app's bundle declares. */
export function setSystemLanguage(tag: string): void {
  system = systemLocale(tag);
  localePref.current = resolve(localePref.choice);
}

export function setLanguage(choice: LanguageChoice): void {
  localePref.choice = choice;
  localePref.current = resolve(choice);
  try {
    globalThis.localStorage?.setItem(KEY, choice);
  } catch {
    /* no storage: the choice lasts until the next start */
  }
}

/** For Intl and toLocaleString: numbers follow the language of the text around them. */
export const numberLocale = (): string => (localePref.current === 'it' ? 'it-IT' : 'en-US');
