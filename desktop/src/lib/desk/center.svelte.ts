// «Fissa in alto al centro»: one value shared by the pill and the settings,
// kept in localStorage under the key the pill has always used.
const KEY = 'nido.centered';

const read = () => globalThis.localStorage?.getItem(KEY) !== 'false';

export const centerPref = $state({ on: read() });

export function setCentered(on: boolean): void {
  centerPref.on = on;
  try {
    globalThis.localStorage?.setItem(KEY, String(on));
  } catch {
    /* no storage: the choice lasts until the next start */
  }
}
