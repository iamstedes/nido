// The transport in a plain browser, for development: EventSource and fetch
// on /desk/v1, which Vite proxies to the daemon's loopback listener
// (vite.config.ts). EventSource reconnects by itself and sends
// Last-Event-ID; the backoff and the 40 s watchdog of the contract are the
// Rust core's job (src-tauri), not this page's.

import type { Answer, ChoiceRequest, ChoiceResult, Decision, Diagnosis, FocusTarget, Harness, History, TextRequest, TextResult, Tree } from '$contract/desk-api';
import { DeskError, type DeskTransport, type FocusResult, type HistoryFilter, type HooksChange, type SystemNotice, type Handlers, type Settings, type ViewMode } from './transport';

async function post<T>(path: string, body?: unknown): Promise<T> {
  let res: Response;
  try {
    res = await fetch(path, {
      method: 'POST',
      headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (e) {
    throw new DeskError(0, (e as Error).message);
  }
  if (!res.ok) {
    let msg = res.statusText;
    try {
      msg = ((await res.json()) as { error?: string }).error ?? msg;
    } catch {
      /* not JSON */
    }
    throw new DeskError(res.status, msg);
  }
  return (res.status === 204 ? undefined : await res.json()) as T;
}

const nodePath = (nodeId: string, action: string) =>
  // Node ids hold "/": each segment is escaped, the slashes stay (the action is the last segment).
  `/desk/v1/nodes/${nodeId.split('/').map(encodeURIComponent).join('/')}/${action}`;

export class BrowserTransport implements DeskTransport {
  readonly kind = 'browser' as const;
  readonly nativeFocus = false;
  private es: EventSource | null = null;

  constructor(private base = '') {}

  async start(h: Handlers): Promise<void> {
    const endpoint = `${location.origin}${this.base}/desk/v1/events`;
    h.connection({ state: 'connecting', endpoint });
    h.sidecar({ state: 'external' });
    const es = new EventSource(`${this.base}/desk/v1/events`);
    this.es = es;
    es.onopen = () => h.connection({ state: 'connected', endpoint });
    es.onerror = () => h.connection({ state: es.readyState === EventSource.CLOSED ? 'disconnected' : 'connecting', endpoint });
    es.addEventListener('tree', (e) => h.tree(JSON.parse((e as MessageEvent).data)));
    es.addEventListener('journal', (e) => h.journal(JSON.parse((e as MessageEvent).data)));
    es.addEventListener('permission', (e) => h.permission(JSON.parse((e as MessageEvent).data)));
  }

  tree(): Promise<Tree> {
    return this.read('/desk/v1/tree');
  }

  diagnosis(): Promise<Diagnosis> {
    return this.read('/desk/v1/diagnosis');
  }

  private async read<T>(path: string): Promise<T> {
    let res: Response;
    try {
      res = await fetch(this.base + path, { cache: 'no-store' });
    } catch (e) {
      throw new DeskError(0, (e as Error).message);
    }
    if (!res.ok) throw new DeskError(res.status, res.statusText);
    return (await res.json()) as T;
  }

  decide(id: string, d: Decision): Promise<void> {
    return post(`${this.base}/desk/v1/permissions/${encodeURIComponent(id)}`, d);
  }

  /** The browser cannot bring windows forward: it only asks where the node is. */
  async focus(nodeId: string): Promise<FocusResult> {
    const target = await post<FocusTarget>(this.base + nodePath(nodeId, 'focus-target'));
    return { target, outcome: 'notImplemented' };
  }

  seen(nodeId: string): Promise<void> {
    return post(this.base + nodePath(nodeId, 'seen'));
  }

  sendText(nodeId: string, req: TextRequest): Promise<TextResult> {
    return post(this.base + nodePath(nodeId, 'text'), req);
  }

  async answer(nodeId: string): Promise<Answer> {
    let res: Response;
    try {
      res = await fetch(this.base + nodePath(nodeId, 'answer'));
    } catch (e) {
      throw new DeskError(0, (e as Error).message);
    }
    if (!res.ok) throw new DeskError(res.status, res.statusText);
    return (await res.json()) as Answer;
  }

  installHooks(tool: Harness, dryRun: boolean): Promise<HooksChange> {
    return post(`${this.base}/hooks/v1/install`, { tool, dryRun });
  }

  choose(nodeId: string, req: ChoiceRequest): Promise<ChoiceResult> {
    return post(this.base + nodePath(nodeId, 'choice'), req);
  }

  async history(filter: HistoryFilter): Promise<History> {
    const query = new URLSearchParams();
    for (const [k, v] of Object.entries(filter)) if (v !== undefined && v !== '') query.set(k, String(v));
    const qs = query.toString();
    let res: Response;
    try {
      res = await fetch(`/desk/v1/history${qs ? `?${qs}` : ''}`);
    } catch (e) {
      throw new DeskError(0, (e as Error).message);
    }
    if (!res.ok) {
      let msg = res.statusText;
      try {
        msg = ((await res.json()) as { error?: string }).error ?? msg;
      } catch {
        /* not JSON */
      }
      throw new DeskError(res.status, msg);
    }
    return (await res.json()) as History;
  }

  async openSession(_program: Harness, _cwd: string): Promise<void> {
    throw new DeskError(0, 'a terminal is opened by the app, not the browser');
  }

  async setView(_mode: ViewMode): Promise<void> {}

  async fit(_height: number): Promise<void> {}

  async getSettings(): Promise<Settings | null> {
    return null;
  }

  async saveSettings(_s: Settings): Promise<void> {
    throw new DeskError(0, 'settings are saved by the app, not the browser');
  }

  async hide(): Promise<void> {}

  async notify(_n: SystemNotice): Promise<boolean> {
    return false;
  }

  copy(text: string): Promise<void> {
    return navigator.clipboard.writeText(text);
  }
}
