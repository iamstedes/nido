import { describe, expect, it, vi } from 'vitest';
import { DeskStore } from './store.svelte';
import type { DeskTransport, Handlers } from './transport';
import { node, session, tree } from './fixtures';
import { AUTO_OPEN_GUARD_MS, OpenGuard, guarded, sourceOf } from './open-guard';
import { t } from '$lib/i18n';

function clock() {
  let t = 1000;
  return { now: () => t, tick: (ms: number) => { t += ms; } };
}
const at = (x: number, y = 0) => ({ clientX: x, clientY: y, pointerType: 'mouse' });

describe('OpenGuard (the pill opened by itself)', () => {
  it('ignores a click right after the opening, even with the pointer already inside', () => {
    const c = clock();
    const g = new OpenGuard(c.now);
    g.pointer(at(10)); g.pointer(at(40));
    c.tick(AUTO_OPEN_GUARD_MS - 1);
    expect(g.allows('pointer')).toBe(false);
    expect(g.allows('keyboard')).toBe(false);
  });

  it('ignores a click after the delay when the pointer never moved inside', () => {
    const c = clock();
    const g = new OpenGuard(c.now);
    c.tick(5000);
    expect(g.allows('pointer')).toBe(false);
    g.pointer(at(10)); // one event only: the pointer rests (or the layout moved under it)
    g.pointer(at(11));
    expect(g.allows('pointer')).toBe(false);
  });

  it('accepts a click after the delay once the pointer moved inside', () => {
    const c = clock();
    const g = new OpenGuard(c.now);
    g.pointer(at(10)); g.pointer(at(30));
    c.tick(AUTO_OPEN_GUARD_MS);
    expect(g.allows('pointer')).toBe(true);
  });

  it('the keyboard follows the time rule only', () => {
    const c = clock();
    const g = new OpenGuard(c.now);
    expect(g.allows('keyboard')).toBe(false);
    c.tick(AUTO_OPEN_GUARD_MS);
    expect(g.allows('keyboard')).toBe(true);
    expect(g.allows('pointer')).toBe(false);
  });

  it('a touch counts as entered', () => {
    const c = clock();
    const g = new OpenGuard(c.now);
    g.pointer({ clientX: 5, clientY: 5, pointerType: 'touch' });
    c.tick(AUTO_OPEN_GUARD_MS);
    expect(g.allows('pointer')).toBe(true);
  });

  it('a click event without a pointer (Enter, Space) is a keyboard action', () => {
    expect(sourceOf({ detail: 0 })).toBe('keyboard');
    expect(sourceOf({ detail: 1 })).toBe('pointer');
  });
});

describe('OpenGuard with the store (the same path as Question.svelte)', () => {
  const setup = async () => {
    const choose = vi.fn(async () => ({ status: 'sent' as const }));
    const t = {
      kind: 'tauri', nativeFocus: false, start: async () => {}, choose,
      getSettings: async () => null, saveSettings: vi.fn(), setView: vi.fn(async () => {}), fit: vi.fn(async () => {}),
    } as unknown as DeskTransport;
    const store = new DeskStore(t);
    await store.start();
    const c = clock();
    const guard = new OpenGuard(c.now);
    // What the row's onclick does.
    const click = (detail: number) => {
      if (!guard.allows(sourceOf({ detail }))) return Promise.resolve();
      return store.answerQuestion('claude:s1', 'quale?', 'a', { option: 1 });
    };
    return { store, choose, c, guard, click };
  };

  it('a click right after the opening sends nothing; after the delay and a move it sends once', async () => {
    const { store, choose, c, guard, click } = await setup();
    try {
      await click(1);
      expect(choose).not.toHaveBeenCalled();
      guard.pointer(at(10)); guard.pointer(at(50));
      c.tick(AUTO_OPEN_GUARD_MS);
      await click(1);
      expect(choose).toHaveBeenCalledTimes(1);
    } finally { store.stop(); }
  });

  it('a double click answers once', async () => {
    const { store, choose, c, guard, click } = await setup();
    try {
      guard.pointer(at(10)); guard.pointer(at(50));
      c.tick(AUTO_OPEN_GUARD_MS);
      await Promise.all([click(1), click(2)]);
      expect(choose).toHaveBeenCalledTimes(1);
    } finally { store.stop(); }
  });

  it('a panel opened by the person has no guard and no delay', async () => {
    const { store, choose } = await setup();
    try {
      const guard: OpenGuard | null = null; // Pill passes no guard for the full view
      if (!guard) await store.answerQuestion('claude:s1', 'quale?', 'a', { option: 1 });
      expect(choose).toHaveBeenCalledTimes(1);
    } finally { store.stop(); }
  });
});

describe('the sign of an ignored click', () => {
  it('an ignored click gives the sign and runs nothing', () => {
    const c = clock();
    const g = new OpenGuard(c.now);
    const sign = vi.fn(); const act = vi.fn();
    expect(guarded(g, 'pointer', sign, act)).toBe(false);
    expect(sign).toHaveBeenCalledTimes(1);
    expect(act).not.toHaveBeenCalled();
  });

  it('an accepted click runs and gives no sign', () => {
    const c = clock();
    const g = new OpenGuard(c.now);
    g.pointer(at(10)); g.pointer(at(50));
    c.tick(AUTO_OPEN_GUARD_MS);
    const sign = vi.fn(); const act = vi.fn();
    expect(guarded(g, 'pointer', sign, act)).toBe(true);
    expect(act).toHaveBeenCalledTimes(1);
    expect(sign).not.toHaveBeenCalled();
  });

  it('without a guard (a panel the person opened) it always runs', () => {
    const sign = vi.fn(); const act = vi.fn();
    expect(guarded(null, 'pointer', sign, act)).toBe(true);
    expect(act).toHaveBeenCalledTimes(1);
    expect(sign).not.toHaveBeenCalled();
  });

  it('says why in plain words, for questions and for permissions', () => {
    for (const key of ['question.ignored', 'permission.ignored']) {
      expect(t(key)).toBe('Clic ignorato: la richiesta si è appena aperta. Riprova.');
    }
  });
});

describe('a request that arrives in a panel already open', () => {
  const asking = (title: string) => tree([session('c:1', [node('c:1', { state: 'needs_attention', attention: { kind: 'question', title, detail: 'sì\nno', context: '' } })])]);
  it('waits before it takes an answer, once; one that was there at the start does not', async () => {
    vi.useFakeTimers();
    let h!: Handlers;
    const store = new DeskStore({ kind: 'browser', start: async (x: Handlers) => { h = x; }, getSettings: async () => null } as unknown as DeskTransport);
    await store.start();
    h.tree(asking('una?'));
    expect(store.arrivalOf('c:1')).toBeNull();
    h.tree(asking('due?'));
    const guard = store.arrivalOf('c:1')!;
    expect([guard.allows('pointer'), guard.allows('keyboard')]).toEqual([false, false]);
    vi.advanceTimersByTime(AUTO_OPEN_GUARD_MS);
    h.tree(asking('due?'));
    expect(store.arrivalOf('c:1')).toBe(guard);
    expect(guard.allows('pointer')).toBe(true);
    h.tree(tree([session('c:1', [node('c:1')])]));
    expect(store.arrivalOf('c:1')).toBeNull();
    store.stop();
    vi.useRealTimers();
  });
});
