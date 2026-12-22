// Italian UI strings. Every text the app shows lives in it.json and, with the
// same keys, in en.json: the webview reads them through index.ts, the Rust core
// (tray and voice notes, src-tauri/src/i18n.rs) reads the same files.
// Placeholders are {name}; index.ts fills them in.
import strings from './it.json';

export const it = strings;
export type Dict = typeof strings;
