// The transport inside the app: Tauri events from the Rust core
// (src-tauri/src/events.rs names them) and its commands.

import { invoke } from '@tauri-apps/api/core';
import { listen } from '@tauri-apps/api/event';
import type { Answer, ChoiceRequest, ChoiceResult, Decision, Diagnosis, Harness, History, JournalEvent, PermissionRequest, TextRequest, TextResult, Tree } from '$contract/desk-api';
import {
  DeskError, type ConnectionStatus, type DeskTransport, type FocusResult, type Handlers, type HistoryFilter, type HooksChange, type Settings,
  type SidecarStatus, type SystemNotice, type ViewMode,
} from './transport';
import type { TouchBarAnswer, TouchBarView } from './touch-bar';

interface CommandError {
  status: number;
  message: string;
}

async function call<T>(cmd: string, args?: Record<string, unknown>): Promise<T> {
  try {
    return await invoke<T>(cmd, args);
  } catch (e) {
    const err = e as Partial<CommandError> | string;
    if (typeof err === 'string') throw new DeskError(0, err);
    throw new DeskError(err.status ?? 0, err.message ?? String(e));
  }
}

export class TauriTransport implements DeskTransport {
  readonly kind = 'tauri' as const;
  /** From the core's snapshot: true on Windows and macOS. */
  nativeFocus = false;
  touchBar = false;

  private freePill?: { width: number; height: number };
  private lastFit?: [height: number, width?: number, centered?: boolean];

  async start(h: Handlers): Promise<void> {
    await Promise.all([
      listen<Tree>('desk://tree', (e) => h.tree(e.payload)),
      listen<JournalEvent>('desk://journal', (e) => h.journal(e.payload)),
      listen<PermissionRequest>('desk://permission', (e) => h.permission(e.payload)),
      listen<ConnectionStatus>('desk://connection', (e) => h.connection(e.payload)),
      listen<SidecarStatus>('desk://sidecar', (e) => h.sidecar(e.payload)),
      listen<ViewMode>('app://view', (e) => h.view(e.payload)),
      listen('app://settings', () => h.openSettings()),
      listen<boolean>('app://panel', (e) => h.togglePanel(e.payload)),
    ]);
    // Whatever arrived before the listeners were up.
    // A click on a system notification brings the app forward: the store opens the node it was about.
    if (h.windowFocused) {
      const { getCurrentWindow } = await import('@tauri-apps/api/window');
      await getCurrentWindow().onFocusChanged(({ payload }) => payload && h.windowFocused?.());
    }
    // Windows rescales the window keeping its left edge, and nothing in the page changes size:
    // a pill at rest stays off centre until it is fitted again.
    if (navigator.userAgent.includes('Windows')) {
      const { getCurrentWindow } = await import('@tauri-apps/api/window');
      let timer: ReturnType<typeof setTimeout>;
      await getCurrentWindow().onScaleChanged(() => {
        clearTimeout(timer);
        timer = setTimeout(() => {
          if (this.lastFit) void this.fit(...this.lastFit).catch(console.warn);
        }, 300);
      });
    }
    // X11 can discard a resize while the window manager owns a drag.
    // Reconcile the latest unlocked size once movement has stopped.
    if (navigator.userAgent.includes('Linux')) {
      const { getCurrentWindow } = await import('@tauri-apps/api/window');
      let timer: ReturnType<typeof setTimeout>;
      await getCurrentWindow().onMoved(() => {
        clearTimeout(timer);
        if (!this.freePill) return;
        timer = setTimeout(() => {
          const target = this.freePill;
          if (target && (innerHeight !== target.height || innerWidth !== Math.max(420, target.width))) {
            void this.fit(target.height, target.width, false).catch(console.warn);
          }
        }, 450);
      });
    }
    const snap = await call<{ tree: Tree | null; connection: ConnectionStatus; sidecar: SidecarStatus; nativeFocus?: boolean; touchBar?: boolean }>('desk_snapshot');
    this.nativeFocus = !!snap.nativeFocus;
    this.touchBar = !!snap.touchBar;
    h.connection(snap.connection);
    h.sidecar(snap.sidecar);
    if (snap.tree) h.tree(snap.tree);
  }

  tree(): Promise<Tree> {
    return call('desk_tree');
  }

  decide(id: string, d: Decision): Promise<void> {
    return call('decide_permission', { id, decision: d });
  }

  focus(nodeId: string): Promise<FocusResult> {
    return call('focus_node', { nodeId });
  }

  seen(nodeId: string): Promise<void> {
    return call('mark_seen', { nodeId });
  }

  sendText(nodeId: string, req: TextRequest): Promise<TextResult> {
    return call('send_text', { nodeId, request: req });
  }

  answer(nodeId: string): Promise<Answer> {
    return call('desk_answer', { nodeId });
  }

  installHooks(tool: Harness, dryRun: boolean): Promise<HooksChange> {
    return call('install_hooks', { tool, dryRun });
  }

  diagnosis(): Promise<Diagnosis> {
    return call('desk_diagnosis');
  }

  localDiagnosis(): Promise<Diagnosis> {
    return call('local_diagnosis');
  }

  choose(nodeId: string, req: ChoiceRequest): Promise<ChoiceResult> {
    return call('choose_option', { nodeId, request: req });
  }

  history(filter: HistoryFilter): Promise<History> {
    return call('desk_history', { filter });
  }

  openSession(program: Harness, cwd: string): Promise<void> {
    return call('open_session', { program, cwd });
  }

  chooseFolder(from: string): Promise<string | null> {
    return call('choose_folder', { from });
  }

  setView(mode: ViewMode): Promise<void> {
    return call('set_view_mode', { mode });
  }

  fit(height: number, width?: number, centered?: boolean): Promise<void> {
    this.lastFit = [height, width, centered];
    this.freePill = width && centered === false ? { width, height } : undefined;
    return call('fit_window', { height, width, centered });
  }

  getSettings(): Promise<Settings | null> {
    return call('get_settings');
  }

  saveSettings(s: Settings): Promise<void> {
    return call('save_settings', { settings: s });
  }

  systemLanguage(): Promise<string> {
    return call('system_language');
  }

  setLanguage(lang: string): Promise<void> {
    return call<void>('set_language', { lang });
  }

  hide(): Promise<void> {
    return call('hide_window');
  }

  showTouchBar(view: TouchBarView | null): Promise<void> {
    return call('show_touch_bar', { view });
  }

  onTouchBar(touched: (a: TouchBarAnswer) => void): Promise<() => void> {
    return listen<TouchBarAnswer>('desk://touch-bar', (e) => touched(e.payload));
  }

  async notify(n: SystemNotice): Promise<boolean> {
    try {
      const p = await import('@tauri-apps/plugin-notification');
      let ok = await p.isPermissionGranted();
      if (!ok) ok = (await p.requestPermission()) === 'granted';
      if (ok) p.sendNotification({ title: n.title, body: n.body });
      return ok;
    } catch (e) {
      console.warn('notification:', e);
      return false;
    }
  }

  /** Through the core's clipboard plugin: no user gesture needed, unlike navigator.clipboard in WKWebView. */
  async copy(text: string): Promise<void> {
    const { writeText } = await import('@tauri-apps/plugin-clipboard-manager');
    await writeText(text);
  }
}
