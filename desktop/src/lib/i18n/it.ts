// Italian UI strings (decision D9). Every text the app shows lives in
// it.json: the webview reads it here, the Rust core (tray menu and tooltip,
// src-tauri/src/i18n.rs) reads the same file. A second language is one more
// file with the same keys. Placeholders are {name}; index.ts fills them in.
import strings from './it.json';

export const it = strings;
export type Dict = typeof strings;
