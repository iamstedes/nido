// Virtual time: installed in every frame before any script.
(() => {
  const RD = Date, base = RD.parse('2026-12-23T10:00:00Z'); let now = 0, id = 1;
  const timers = new Map(); let rafs = new Map();
  window.__realRaf = window.requestAnimationFrame.bind(window);
  window.Date = class extends RD { constructor(...a) { a.length ? super(...a) : super(base + now); } static now() { return base + now; } };
  performance.now = () => now;
  window.setTimeout = (f, d = 0, ...a) => { timers.set(id, { at: now + Math.max(0, d || 0), f, a }); return id++; };
  window.setInterval = (f, d = 0, ...a) => { d = Math.max(4, d || 0); timers.set(id, { at: now + d, f, a, d }); return id++; };
  window.clearTimeout = window.clearInterval = (i) => { timers.delete(i); };
  window.requestAnimationFrame = (f) => { rafs.set(id, f); return id++; };
  window.cancelAnimationFrame = (i) => { rafs.delete(i); };
  const seen = new WeakMap();
  window.__tick = (ms) => {
    const to = ms;
    for (;;) {
      let k = null, b = null;
      for (const [i, t] of timers) if (t.at <= to && (!b || t.at < b.at)) { k = i; b = t; }
      if (!b) break;
      now = Math.max(now, b.at);
      if (b.d) b.at += b.d; else timers.delete(k);
      b.f(...b.a);
    }
    now = to;
    const q = rafs; rafs = new Map(); for (const f of q.values()) f(now);
  };
  // An animation made by a script stands still from birth: until the next __anim it would run in real
  // time, and Svelte reads it (one frame of a closed panel at every click).
  const animate = Element.prototype.animate;
  Element.prototype.animate = function (...a) { const x = animate.apply(this, a); seen.set(x, now); x.playbackRate = 0; x.currentTime = 0; return x; };
  window.__anim = () => {
    for (const a of document.getAnimations()) {
      if (a.playState === 'finished') continue;
      if (!seen.has(a)) { seen.set(a, now); a.playbackRate = 0; }
      const c = now - seen.get(a), end = a.effect.getComputedTiming().endTime;
      if (Number.isFinite(end) && c >= end) { a.playbackRate = 1; a.finish(); } else a.currentTime = c;
    }
  };
  // The same for the transitions that the pointer starts (:hover): stopped before they are drawn.
  for (const e of ['pointermove', 'pointerdown', 'pointerup', 'click']) addEventListener(e, () => window.__anim());
})();
