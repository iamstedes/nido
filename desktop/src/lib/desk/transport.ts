// How the UI reaches the daemon. Inside the app (Tauri) the Rust core holds
// the connection, on the daemon's unix socket, and forwards its events;
// in a plain browser (npm run dev) the page talks HTTP to the daemon's
// loopback listener through Vite's proxy. The UI only sees this interface.

import type { TouchBarAnswer, TouchBarView } from './touch-bar';
import type {
  Answer, ChoiceRequest, ChoiceResult, Decision, Diagnosis, FocusTarget, Harness, History, JournalEvent, PermissionRequest, TextRequest, TextResult, Tree,
} from '$contract/desk-api';

// What POST /hooks/v1/install (the daemon's `desk.Change`, not part of the api package's types) did (or, with dryRun, would do): the answer of `agentctl install-hooks`.
// The app asks the person before it calls it without dryRun.
export interface HooksChange {
  tool: Harness;
  file: string;
  changed: boolean; // the file is (or would be) different
  written: boolean; // …and it was written
  backup?: string; // the copy made before writing
  diff?: string; // the lines that change
  note?: string; // what the person should know (Codex asks to trust the hooks)
}

/** What the "Oggi" panel asks of GET /desk/v1/history (docs/desk-protocol.md). Empty = no filter. */
export interface HistoryFilter {
  since?: string; // RFC 3339
  kind?: string;
  session?: string;
  q?: string;
  limit?: number;
}

export type ViewMode = 'expanded' | 'pill';

export interface ConnectionStatus {
  state: 'connecting' | 'connected' | 'disconnected';
  /** Where it connects: "unix:/path" or "http://127.0.0.1:7351". */
  endpoint?: string;
  retryInMs?: number;
  error?: string;
}

export type DaemonMode = 'mock' | 'serve' | 'external';

/** The app's settings (src-tauri/src/settings.rs). */
export interface Settings {
  daemonMode: DaemonMode;
  transport: 'socket' | 'http';
  socketPath: string; // "" for the default of the chosen daemon mode
  httpUrl: string;
  serveArgs: string[];
  view: ViewMode;
  /** Automatic spoken announcements (the voice layer reads it): off by default. */
  announcements: boolean;
  /** System notifications for needs_you and task_done: off by default. */
  notifications?: boolean;
  /** Which events notify when `notifications` is on: each one unless it is false (notices.ts). */
  notifyPermissions?: boolean;
  notifyErrors?: boolean;
  notifyCompletions?: boolean;
  /** The Mac's Touch Bar, where there is one (docs/touch-bar.md): on unless it is false. */
  touchBar?: boolean;
  /** Voice engines (docs/desk-voice-app.md): "" for none / look in the PATH. Saving restarts the voice. */
  piperModel?: string;
  piperProgram?: string;
  whisperModel?: string;
  whisperProgram?: string;
}

export interface SidecarStatus {
  state: 'running' | 'stopped' | 'restarting' | 'external' | 'adopted';
  pid?: number;
  restartInMs?: number;
  error?: string;
}

/** What focus_node did (src-tauri/src/focus): where the daemon said to look, and the outcome. */
export type FocusOutcome =
  | { outcome: 'focused'; pid: number; name: string }
  | { outcome: 'deepLink' }
  | { outcome: 'noWindow' }
  | { outcome: 'ambiguous'; name: string }
  | { outcome: 'notImplemented' };
export type FocusResult = { target: FocusTarget } & FocusOutcome;

/** A system notification (tauri-plugin-notification). */
export interface SystemNotice {
  title: string;
  body: string;
}

export interface Handlers {
  tree(t: Tree): void;
  journal(e: JournalEvent): void;
  permission(p: PermissionRequest): void;
  connection(c: ConnectionStatus): void;
  sidecar(s: SidecarStatus): void;
  view(mode: ViewMode): void;
  openSettings(): void;
  /** The tray's icon was clicked: open the panel, or close it if it is open (unless `openOnly`). */
  togglePanel(openOnly: boolean): void;
  /** The deck's window got the focus (after a click on a system notification, say). */
  windowFocused?(): void;
}

/** An HTTP error from the daemon: status 0 when it could not be reached. */
export class DeskError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

export interface DeskTransport {
  readonly kind: 'tauri' | 'browser';
  /** Whether the app brings windows forward itself (src-tauri/src/focus): Windows and macOS. Known after start. */
  readonly nativeFocus: boolean;
  start(h: Handlers): Promise<void>;
  /** GET /desk/v1/tree: the daemon's tree now, not the last one the events brought. */
  tree(): Promise<Tree>;
  /** POST /desk/v1/permissions/{id}: resolves on 204, throws DeskError otherwise (409: no longer open). */
  decide(id: string, d: Decision): Promise<void>;
  /** Asks the daemon where the node lives and brings that window forward (the native part is the app's). */
  /** Rejects (DeskError) when the window could not be brought forward. Never types into it. */
  focus(nodeId: string): Promise<FocusResult>;
  /** POST /desk/v1/nodes/{id}/seen (contract 1.16): the person read the error there. Rejects (DeskError) with 404 on an old daemon and for another computer's session. */
  seen(nodeId: string): Promise<void>;
  sendText(nodeId: string, req: TextRequest): Promise<TextResult>;
  /** GET /desk/v1/nodes/{id}/answer (contract 1.1): the last final answer, whole. Rejects (DeskError) on an old daemon (404/405) or an unknown node. */
  answer(nodeId: string): Promise<Answer>;
  /** POST /hooks/v1/install: with `dryRun` only says what would change. Call it for real only after the person said yes. */
  installHooks(tool: Harness, dryRun: boolean): Promise<HooksChange>;
  /** GET /desk/v1/diagnosis (contract 1.15): the tools and the hooks, read now. Rejects (DeskError) on an old daemon (404). */
  diagnosis(): Promise<Diagnosis>;
  /** The same checks made by the app's own agentctl, for when the daemon can't. Only in the app. */
  localDiagnosis?(): Promise<Diagnosis>;
  /** GET /desk/v1/history (contract 1.5): the events the daemon holds in memory. Rejects (DeskError) on an old daemon (404/405) or a bad filter (400). */
  history(filter: HistoryFilter): Promise<History>;
  /** POST /desk/v1/nodes/{id}/choice (contract 1.6): presses an option of the question, after the person confirmed it. `not_sent` carries the reason; rejects (DeskError) on an old daemon (404/405) or a bad option (400). */
  choose(nodeId: string, req: ChoiceRequest): Promise<ChoiceResult>;
  /** Opens a new terminal window in `cwd` running `agentctl run <program>`. Resolves when the system was asked for the window, not when the tool started. App only. */
  openSession(program: Harness, cwd: string): Promise<void>;
  /** The system's own folder window, starting from `from` when it exists. Null: the person cancelled. Only in the app. */
  chooseFolder?(from: string): Promise<string | null>;
  setView(mode: ViewMode): Promise<void>;
  /** The pill's window follows its content. */
  fit(height: number, width?: number, centered?: boolean): Promise<void>;
  getSettings(): Promise<Settings | null>;
  saveSettings(s: Settings): Promise<void>;
  /** The system's language, from the core: "it" or "en". Only in the app. */
  systemLanguage?(): Promise<string>;
  /** Tells the core the language of the interface (tray, dictation, daemon). Only in the app. */
  setLanguage?(lang: string): Promise<void>;
  hide(): Promise<void>;
  /** Copies text to the clipboard: the draft that could not be sent. Rejects when it did not copy. */
  copy(text: string): Promise<void>;
  /** This Mac has a Touch Bar. Known after start; absent everywhere else, like the two calls under it. */
  readonly touchBar?: boolean;
  /** Draws on the Touch Bar, or takes Nidō's away (null). */
  showTouchBar?(view: TouchBarView | null): Promise<void>;
  /** A touch on Approve or Deny. Resolves with the way to stop listening. */
  onTouchBar?(touched: (a: TouchBarAnswer) => void): Promise<() => void>;
  /** Shows a system notification; resolves false when it could not (no permission, no support). */
  notify(n: SystemNotice): Promise<boolean>;
}

export const isTauri = (): boolean =>
  typeof window !== 'undefined' && '__TAURI_INTERNALS__' in window;
