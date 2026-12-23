// The real Nidō UI, fed by a scripted transport instead of a daemon.
import { mount } from 'svelte';
import '$app/app.css';
import App from '$app/App.svelte';
import { DeskStore } from '$lib/desk/store.svelte';
import { FakeVoice } from '$lib/voice/fake-voice';
import { setLanguage } from '$lib/i18n';
import { applyTheme } from '$lib/theme.svelte';
import { node, session, tree } from '$lib/desk/fixtures';
import { CUES, STR } from './script';
const lang = new URLSearchParams(location.search).get('lang') === 'it' ? 'it' : 'en';
const S = STR[lang];
setLanguage(lang); applyTheme();
const iso = (ms = 0) => new Date(Date.now() + ms).toISOString();
const start = iso(-190000);
const cap = { status: true, answer: true, focus: true, copy: true, send: true, choose: true, chooseText: true };
const n = (id: string, o: any = {}) => node(id, { startedAt: start, stateSince: start, activity: { tool: 'Edit', detail: 'src/cart.ts' }, ...o });
const nodes: any = {
  shop: n('claude:shop', { title: S.shop }), a: n('claude:shop/a', { role: 'explore', agentType: 'Explore', title: S.explore }),
  b: n('claude:shop/b', { role: 'coder', title: S.coder }), c: n('claude:shop/c', { role: 'reviewer', agentType: 'reviewer', title: S.reviewer }),
  api: n('claude:api', { title: S.api }), docs: n('claude:docs', { title: S.docs }),
};
let permissions: any[] = [], h: any, seq = 0;
const push = () => {
  const mk = (k: string, folder: string, ns: any[]) => session(k, ns.map((x) => ({ ...x })), { folder, cwd: '/home/me/' + folder, title: ns[0].title, surface: 'cli', startedAt: start, lastActive: start, capabilities: { ...cap, choose: ns[0].attention?.kind === 'question', chooseText: ns[0].attention?.kind === 'question' } } as any);
  const t = tree([mk('claude:shop', 'web-shop', [nodes.shop, nodes.a, nodes.b]), mk('claude:api', 'checkout-api', [nodes.api]), mk('claude:docs', 'docs-site', [nodes.docs])], { permissions: [...permissions], journalSeq: seq });
  t.server.time = iso(); t.server.apiVersion = '1.15'; h.tree(t);
};
const journal = (kind: string, node: any, folder: string, o = {}) => h.journal({ seq: ++seq, at: iso(), kind, nodeId: node.id, sessionKey: node.sessionKey, harness: 'claude', folder, agentType: 'main', role: 'main', title: node.title, ...o });
const work = (x: any, tool = 'Edit') => Object.assign(x, { state: 'working', stateSince: iso(), attention: null, activity: { tool, detail: '' } });
const known: any = {
  kind: 'browser', nativeFocus: false,
  async start(x: any) {
    h = x; h.connection({ state: 'connected', endpoint: 'demo' }); h.sidecar({ state: 'external' }); push();
    setInterval(push, 1000);
    setTimeout(() => {
      const p = { id: 'p1', nodeId: 'claude:api', sessionKey: 'claude:api', harness: 'claude', tool: 'Bash', title: 'npm test', detail: 'npm test -- checkout', context: '', createdAt: iso(), expiresAt: iso(45000), state: 'open' };
      permissions = [p];
      Object.assign(nodes.api, { state: 'needs_attention', stateSince: iso(), activity: null, attention: { kind: 'permission', title: 'npm test', detail: p.detail, context: '', requestId: 'p1' } });
      h.permission(p); push(); journal('needs_you', nodes.api, 'checkout-api', { reason: 'permission', requestId: 'p1', tool: 'Bash' });
    }, CUES.ask * 1000);
    setTimeout(() => {
      Object.assign(nodes.docs, { state: 'needs_attention', stateSince: iso(), activity: null, attention: { kind: 'question', title: S.q, detail: S.opts, context: '' } });
      push(); journal('needs_you', nodes.docs, 'docs-site', { reason: 'question' });
    }, CUES.question * 1000);
    setTimeout(() => {
      Object.assign(nodes.api, { state: 'completed', stateSince: iso(), activity: null, endedAt: null, lastMessage: 'ok' });
      push(); journal('task_done', nodes.api, 'checkout-api', { durationMs: 200000 });
    }, CUES.done * 1000);
  },
  async tree() { return null; },
  async decide(id: string) { const p = permissions[0]; permissions = []; h.permission({ ...p, state: 'allowed', decidedBy: 'deck' }); work(nodes.api, 'Bash'); push(); (parent as any).__log.push('decide ' + id + ' @' + performance.now()); },
  async choose(_: string, r: any) { work(nodes.docs); setTimeout(push, 60); (parent as any).__log.push('choose ' + r.option + ' @' + performance.now()); return { status: 'sent' }; },
  async getSettings() { return null; }, async setView() {}, async fit() {}, async notify() { return false; }, async saveSettings() {}, async hide() {},
};
const transport: any = new Proxy(known, { get: (o, k) => o[k], has: (o, k) => k in o });
const store = new DeskStore(transport, new FakeVoice({ sendText: async () => ({ status: 'sent' }), preview: () => false, statusText: () => '', noEngineMessage: '' } as any));
store.view = 'pill';
mount(App, { target: document.getElementById('app')!, props: { store, select: '' } });
await store.start(); store.setView('pill');
(window as any).__ready = true;
