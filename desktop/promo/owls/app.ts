// The real pill, fed by a scripted transport: one Claude Code session and its four subagents.
import { mount } from 'svelte';
import '$app/app.css';
import App from '$app/App.svelte';
import { DeskStore } from '$lib/desk/store.svelte';
import { FakeVoice } from '$lib/voice/fake-voice';
import { setLanguage } from '$lib/i18n';
import { applyTheme } from '$lib/theme.svelte';
import { node, session, tree } from '$lib/desk/fixtures';
import { CUES, STR } from './script';
setLanguage('en'); applyTheme();
const iso = (ms = 0) => new Date(Date.now() + ms).toISOString();
const start = iso(-190000);
const n = (id: string, title: string, o: any = {}) => node(id, { title, startedAt: start, stateSince: start, activity: { tool: 'Edit', detail: 'src/cart.ts' }, ...o });
const owl: any = n('claude:shop', STR.title);
const chicks = [['explore', 'Explore'], ['coder', 'general-purpose'], ['reviewer', 'reviewer'], ['planner', 'Plan']]
  .map(([role, agentType], i) => n('claude:shop/' + 'abcd'[i], STR.subs[i], { role, agentType }));
let permissions: any[] = [], h: any, seq = 0;
const push = () => {
  const capabilities = { status: true, answer: true, focus: true, copy: true, send: true, choose: false, chooseText: false };
  const s = session('claude:shop', [owl, ...chicks].map((x) => ({ ...x })), { folder: 'web-shop', cwd: '/home/me/web-shop', title: STR.title, surface: 'cli', startedAt: start, lastActive: start, capabilities } as any);
  const t = tree([s], { permissions: [...permissions], journalSeq: seq });
  t.server.time = iso(); t.server.apiVersion = '1.15'; h.tree(t);
};
const known: any = {
  kind: 'browser', nativeFocus: false,
  async start(x: any) {
    h = x; h.connection({ state: 'connected', endpoint: 'demo' }); h.sidecar({ state: 'external' }); push();
    setInterval(push, 1000);
    setTimeout(() => {
      const p = { id: 'p1', nodeId: owl.id, sessionKey: owl.id, harness: 'claude', tool: 'Bash', title: 'npm test', detail: 'npm test', context: '', createdAt: iso(), expiresAt: iso(45000), state: 'open' };
      permissions = [p];
      Object.assign(owl, { state: 'needs_attention', stateSince: iso(), activity: null, attention: { kind: 'permission', title: p.title, detail: p.detail, context: '', requestId: p.id } });
      h.permission(p); push();
      h.journal({ seq: ++seq, at: iso(), kind: 'needs_you', nodeId: owl.id, sessionKey: owl.id, harness: 'claude', folder: 'web-shop', agentType: 'main', role: 'main', title: owl.title, reason: 'permission', requestId: p.id, tool: p.tool });
    }, CUES.ask * 1000);
  },
  async tree() { return null; },
  async decide(id: string) {
    const p = permissions[0]; permissions = []; h.permission({ ...p, state: 'allowed', decidedBy: 'deck' });
    Object.assign(owl, { state: 'working', stateSince: iso(), attention: null, activity: { tool: 'Bash', detail: '' } }); push();
    (parent as any).__log.push('decide ' + id + ' @' + performance.now());
  },
  async getSettings() { return null; }, async setView() {}, async fit() {}, async notify() { return false; }, async saveSettings() {}, async hide() {},
};
const transport: any = new Proxy(known, { get: (o, k) => o[k], has: (o, k) => k in o });
const store = new DeskStore(transport, new FakeVoice({ sendText: async () => ({ status: 'sent' }), preview: () => false, statusText: () => '', noEngineMessage: '' } as any));
store.view = 'pill';
mount(App, { target: document.getElementById('app')!, props: { store, select: '' } });
await store.start(); store.setView('pill');
(window as any).__ready = true;
