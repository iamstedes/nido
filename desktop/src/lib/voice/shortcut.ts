// The push-to-talk shortcut as a Tauri accelerator string (the global
// shortcut plugin's format): modifiers, then one key, joined by "+".

export interface KeyLike {
  code: string;
  ctrlKey: boolean;
  altKey: boolean;
  shiftKey: boolean;
  metaKey: boolean;
}

const MODIFIER_CODES = /^(Control|Shift|Alt|Meta|OS)(Left|Right)?$/;

function keyOf(code: string): string | null {
  let m: RegExpMatchArray | null;
  if ((m = code.match(/^Key([A-Z])$/))) return m[1];
  if ((m = code.match(/^Digit(\d)$/))) return m[1];
  if ((m = code.match(/^F(\d{1,2})$/)) && +m[1] >= 1 && +m[1] <= 24) return code;
  if ((m = code.match(/^Numpad(\d)$/))) return `Num${m[1]}`;
  const named: Record<string, string> = {
    Space: 'Space', Enter: 'Enter', Tab: 'Tab', Backspace: 'Backspace', Delete: 'Delete', Insert: 'Insert',
    Home: 'Home', End: 'End', PageUp: 'PageUp', PageDown: 'PageDown',
    ArrowUp: 'Up', ArrowDown: 'Down', ArrowLeft: 'Left', ArrowRight: 'Right',
    Minus: '-', Equal: '=', Comma: ',', Period: '.', Slash: '/', Backslash: '\\', Semicolon: ';', Quote: "'",
    BracketLeft: '[', BracketRight: ']', Backquote: '`',
  };
  return named[code] ?? null;
}

/**
 * The accelerator for a key press, or null while only modifiers are held or
 * when there is no modifier (a bare key would steal typing everywhere).
 */
export function acceleratorOf(e: KeyLike): string | null {
  if (MODIFIER_CODES.test(e.code)) return null;
  const key = keyOf(e.code);
  if (!key) return null;
  const mods = [e.ctrlKey && 'Ctrl', e.altKey && 'Alt', e.shiftKey && 'Shift', e.metaKey && 'Super'].filter(Boolean) as string[];
  if (!mods.length && !/^F\d+$/.test(key)) return null;
  return [...mods, key].join('+');
}

/** Whether a typed accelerator looks usable: at least one modifier (or an F key) and one key. */
export function validAccelerator(s: string): boolean {
  const parts = s.split('+').map((p) => p.trim()).filter(Boolean);
  if (!parts.length) return false;
  const mods = /^(CommandOrControl|CmdOrCtrl|CommandOrCtrl|CmdOrControl|Control|Ctrl|Alt|Option|Shift|Super|Cmd|Command|Meta)$/i;
  const key = parts[parts.length - 1];
  if (mods.test(key)) return false;
  if (parts.slice(0, -1).some((p) => !mods.test(p))) return false;
  return parts.length > 1 || /^F([1-9]|1\d|2[0-4])$/.test(key);
}

/** The shortcut as people read it: "Ctrl/Cmd+Shift+Space". */
export function showAccelerator(s: string): string {
  return s
    .split('+')
    .map((p) => (/^(CommandOrControl|CmdOrCtrl)$/i.test(p) ? 'Ctrl/Cmd' : /^Super$/i.test(p) ? 'Cmd/Win' : p))
    .join('+');
}
