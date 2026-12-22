import { describe, expect, it, vi } from 'vitest';
import { AUTO_OPEN_GUARD_MS, guarded, sourceOf } from './open-guard';
import { RoundGuard } from './round-guard';
import { answered, currentEntry, startRound, type RoundItem } from './round';

const item = (n: number): RoundItem => ({ key: `p:${n}`, nodeId: `c:${n}`, kind: 'permission', requestId: `${n}`, expiresAt: n, since: 0, folder: 'x', who: 'x', title: 'x', detail: '' });

/** A round of permissions with «Approva» always under the pointer and in focus: the worst case. */
function setup(count = 4) {
  let now = 1000;
  const guard = new RoundGuard(() => now);
  let round = startRound(Array.from({ length: count }, (_, i) => item(i + 1)))!;
  const approved: string[] = [];
  const ignored = vi.fn();
  const click = (detail: number) => guarded(guard, sourceOf({ detail }), ignored, () => {
    const e = currentEntry(round);
    if (!e) return;
    approved.push(e.item.requestId!);
    round = answered(round, e.id);
    guard.arm();
  });
  let x = 0;
  return {
    guard, approved, ignored,
    wait: (ms = AUTO_OPEN_GUARD_MS) => { now += ms; },
    move: () => { for (const d of [0, 20]) guard.pointer({ clientX: (x += d), clientY: 0, pointerType: 'mouse' }); },
    mouse: (detail = 1) => { guard.pointerDown(); guard.pointer({ clientX: x, clientY: 0, pointerType: 'mouse' }); guard.pointerUp(); click(detail); },
    enter: (repeat = false) => { guard.keyDown({ key: 'Enter', repeat }); click(0); },
    enterUp: () => guard.keyUp({ key: 'Enter' }),
    spaceDown: (repeat = false) => guard.keyDown({ key: ' ', repeat }),
    spaceUp: () => { guard.keyUp({ key: ' ' }); click(0); },
    assist: () => click(0),
  };
}

describe('the round: one gesture answers one request', () => {
  it('a double click, quick or slow, approves only the first', () => {
    for (const gap of [0, 80, 399, 450, 900]) {
      const s = setup();
      s.wait(); s.move(); s.mouse(1);
      s.wait(gap); s.mouse(2);
      expect(s.approved, `gap ${gap}`).toEqual(['1']);
      expect(s.ignored).toHaveBeenCalledTimes(1);
    }
  });
  it('a burst of clicks on the same spot approves only the first', () => {
    const s = setup();
    s.wait(); s.move();
    for (let i = 0; i < 20; i++) { s.mouse(i + 1); s.wait(100); }
    expect(s.approved).toEqual(['1']);
  });
  it('the wait starts again at every request: two rules, each time', () => {
    const s = setup();
    for (const want of [['1'], ['1', '2'], ['1', '2', '3']]) {
      s.mouse(); // too early
      s.wait(); s.mouse(); // it did not move
      expect(s.approved).toHaveLength(want.length - 1);
      s.move(); s.mouse();
      expect(s.approved).toEqual(want);
    }
  });
  it('a held Enter approves only the first, with the repeat flag or without it', () => {
    for (const flag of [true, false]) {
      const s = setup();
      s.wait(); s.enter();
      s.wait(500);
      for (let i = 0; i < 60; i++) { s.enter(flag); s.wait(33); }
      expect(s.approved, `flag ${flag}`).toEqual(['1']);
      s.enterUp(); s.wait(200); s.enter();
      expect(s.approved).toEqual(['1', '2']);
    }
  });
  it('a double Enter approves only the first', () => {
    const s = setup();
    s.wait(); s.enter(); s.enterUp(); s.wait(120); s.enter(); s.enterUp();
    expect(s.approved).toEqual(['1']);
  });
  it('a Space pressed too early does not answer when it is released later', () => {
    const s = setup();
    s.wait(); s.spaceDown(); s.spaceUp();
    expect(s.approved).toEqual(['1']);
    s.wait(200); s.spaceDown(); s.wait(500); s.spaceDown(true); s.spaceUp();
    expect(s.approved).toEqual(['1']);
    s.wait(200); s.spaceDown(); s.spaceUp();
    expect(s.approved).toEqual(['1', '2']);
  });
  it('a key held from before the round (the start button) answers nothing', () => {
    const s = setup();
    for (let i = 0; i < 40; i++) { s.enter(true); s.wait(33); }
    expect(s.approved).toEqual([]);
  });
  it('a mouse button held across the passage answers nothing', () => {
    const s = setup();
    s.guard.pointerDown(); s.guard.arm(); s.move(); s.wait(1000);
    expect(s.guard.allows('pointer')).toBe(false);
  });
  it('a form sent with the mouse has no click detail, but follows the rules of the mouse', () => {
    const s = setup();
    s.wait(); s.guard.pointerDown();
    expect(s.guard.allows('keyboard')).toBe(false);
    s.move();
    expect(s.guard.allows('keyboard')).toBe(true);
  });
  it('a screen reader activates without a press: the time rule only', () => {
    const s = setup();
    s.assist();
    expect(s.approved).toEqual([]);
    s.wait(); s.assist(); s.assist();
    expect(s.approved).toEqual(['1']);
  });
  it('a release lost with the window focus does not block the next press', () => {
    const s = setup();
    s.wait(); s.enter(); s.guard.release(); s.wait(); s.enter();
    expect(s.approved).toEqual(['1', '2']);
  });
});
