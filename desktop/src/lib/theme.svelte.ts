// The theme the person chose in the settings: a name, kept in localStorage and
// put on <html> as data-theme. The colours are in themes.css.
const KEY = 'nido.theme';

export const THEMES = ['essenziale', 'carta', 'tramonto'] as const;
export type Theme = (typeof THEMES)[number];

/** A stored name that is not a theme (any more) gives the first one. */
export const asTheme = (name: string | null | undefined): Theme => THEMES.find((x) => x === name) ?? THEMES[0];

export const themePref = $state({ name: asTheme(globalThis.localStorage?.getItem(KEY)) });

export function applyTheme(): void {
  document.documentElement.dataset.theme = themePref.name;
}

export function setTheme(name: Theme): void {
  themePref.name = name;
  applyTheme();
  try {
    globalThis.localStorage?.setItem(KEY, name);
  } catch {
    /* no storage: the choice lasts until the next start */
  }
}
