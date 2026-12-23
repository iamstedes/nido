import { CUES, STR, DUR } from './script';
import { back, bird, cap, cl, cursor, drawCaps, el, hex, inn, io, mix, out, p, paintSky, put, rnd, stage } from './scene';
const lang = new URLSearchParams(location.search).get('lang') === 'it' ? 'it' : 'en', S = STR[lang], W = window as any;
W.__log = [];

// --- sky: from night to dusk
const night = ['#080a16', '#0d1122', '#141832', '#1c1f40', '#252450', '#2c2856'].map(hex), dusk = ['#171e3f', '#2b2a57', '#4a3a6b', '#7a4d75', '#b96a6c', '#e79a68'].map(hex);
function drawSky(t: number) {
  const m = io(p(t, 3.9, 1.1));
  paintSky(t, night.map((c, i) => c.map((v, j) => mix(v, dusk[i][j], m))), [mix(18, 60, m), mix(19, 40, m), mix(42, 82, m)], [mix(9, 26, m), mix(10, 22, m), mix(24, 50, m)]);
}
// --- 1. hook
const it = lang === 'it';
// The text of the terminals stands still: only the seconds change.
const terms = [
  ['web-shop', '<b class="s">●</b> Edit(src/cart.ts)\n  ⎿ ' + (it ? '14 righe aggiunte' : '14 lines added')],
  ['checkout-api', null],
  ['docs-site', '<b class="s">●</b> Write(guide/start.md)\n  ⎿ ' + (it ? '48 righe scritte' : '48 lines written')],
].map(([name, lines]: any, i) => { const e = el('term', `<header><i></i><i></i><i></i><span>${name}</span></header><div class="body"><pre></pre></div><div class="tag ${i === 1 ? 'o' : ''}">${i === 1 ? S.waiting : S.working}</div>`); return { e, lines, pre: e.querySelector('pre')!, tag: e.querySelector<HTMLElement>('.tag')! }; });
cap(S.hook1, -1, 1.92, 270, 124); cap(S.hook2, 2.0, 2.94, 330, 170); cap(S.hook3, 3.0, 3.88, 270, 124);
function drawHook(t: number) {
  terms.forEach(({ e, lines, pre, tag }, i) => {
    const y0 = 670 + i * 282, look = [2, 3, 2.5][i], f = i === 1 ? out(p(t, 3, .3)) : out(p(t, look, .18)) * (1 - p(t, look + .42, .12));
    const dim = t > 2 ? mix(1, .38, out(p(t, 2, .2)) * (1 - f)) : 1, gone = p(t, 3.74, .16);
    put(e, 0, y0, 1 + f * .03, t < 4 ? 1 - gone : 0); e.style.filter = `brightness(${dim})`;
    e.style.zIndex = f > 0 ? '3' : '1'; e.style.borderColor = f > .01 ? (i === 1 ? '#ff7a1a' : '#ffffffcc') : '#ffffff1f';
    e.style.boxShadow = i === 1 && f ? `0 0 ${90 * f}px #ff7a1a88` : '0 24px 60px #0007';
    const tp = back(p(t, look + .06, .2)); tag.style.transform = `scale(${t > look + .06 ? tp : 0})`;
    pre.innerHTML = lines ? `${lines}\n<b class="k">✻ ${it ? 'Al lavoro' : 'Working'}… (${3 + i}m ${12 + Math.floor(t)}s)</b>`
      : `<b class="s">●</b> Bash(npm test)\n  ${it ? 'Vuoi procedere?' : 'Do you want to proceed?'}\n<b class="f">❯ 1. ${it ? 'Sì' : 'Yes'}</b>   2. No`;
  });
}
// --- 3. editor and the real app
const ed = el('', '<header><i></i><i></i><i></i><span>cart.ts</span></header><pre></pre>'); ed.id = 'ed';
const code = `<span class="k">import</span> { lineTotal } <span class="k">from</span> <span class="s">'./price'</span>;

<span class="k">export function</span> <span class="f">checkout</span>(cart: Cart) {
  <span class="k">const</span> prices = cart.items.<span class="f">map</span>(lineTotal);
  <span class="k">const</span> sum = prices.<span class="f">reduce</span>((a, b) => a + b, 0);
  <span class="k">const</span> shipping = sum > 50 ? 0 : 4.9;
  <span class="k">return</span> { sum, shipping, total: sum + shipping };
}

<span class="k">export function</span> <span class="f">isEmpty</span>(cart: Cart) {
  <span class="k">return</span> cart.items.length === 0;
}`;
const tok = code.replace(/=> /g, '=&gt; ').replace(/ > /g, ' &gt; ').match(/<[^>]+>|&gt;|\w+|[\s\S]/g)!; const vis = tok.filter((x) => !x.startsWith('<')).length;
const typedFrom = Math.floor(vis * .58);
const edPre = ed.querySelector('pre')!;
const frame = el('', '', stage, 'iframe') as HTMLIFrameElement; frame.id = 'app'; frame.src = '/app.html?lang=' + lang;
const ring = el(''); ring.style.cssText = 'width:120px;height:120px;border-radius:50%;border:7px solid #ff9a3d';
const cur = cursor();
const Y = 1165;
cap(S.see, 6.5, 9.4, Y); cap(S.ask, 9.6, 12.05, Y); cap(S.approved, 12.2, 13.9, Y); cap(S.question, 14.1, 17.75, Y); cap(S.done, 17.95, 19.55, Y);
// where the app sits, and the way of the cursor (stage pixels; targets are measured on the real buttons)
const appScale = (t: number) => mix(mix(3.05, 2.36, io(p(t, 9.15, .45))), 2.7, io(p(t, 17.2, .5)));
const appY = 262;
const at = (sel: string, t: number, n = 0): [number, number] | null => { const b = frame.contentDocument?.querySelectorAll(sel)[n]?.getBoundingClientRect(); if (!b || !b.width) return null; const s = appScale(t); return [540 + (b.left + Math.min(b.width / 2, 120) - 230) * s, appY + (b.top + b.height / 2) * s]; };
const memo: Record<string, [number, number]> = {};
const aim = (key: string, sel: string, t: number, n = 0) => { const q = at(sel, t, n); if (q) memo[key] = q; return memo[key] ?? [540, 700]; };
function cursorAt(t: number): [number, number] {
  const home: [number, number] = [830, 960];
  type K = [number, () => [number, number]];
  const ks: K[] = [[6.7, () => [980, 1000]], [7.25, () => aim('b0', '.critter', t, 0)], [7.75, () => aim('b0', '.critter', t, 0)], [7.98, () => aim('b2', '.critter', t, 2)], [8.4, () => aim('b2', '.critter', t, 2)], [8.95, () => home], [CUES.ask + 1.3, () => home], [CUES.approve - .25, () => aim('ok', '.perm .allow', t)], [CUES.approve + .45, () => memo.ok ?? home], [CUES.approve + 1.1, () => home], [CUES.question + 1.35, () => home], [CUES.choose - .25, () => aim('q', '.details section button', t, 0)], [CUES.choose + .4, () => memo.q ?? home], [CUES.choose + 1.1, () => home]];
  let i = ks.findIndex((k) => k[0] > t); if (i === 0) return ks[0][1](); if (i < 0) return home;
  const a = ks[i - 1], b = ks[i], A = a[1](), B = b[1](), x = io((t - a[0]) / (b[0] - a[0])), far = Math.hypot(B[0] - A[0], B[1] - A[1]);
  return [mix(A[0], B[0], x) + Math.sin(x * Math.PI) * far * .08, mix(A[1], B[1], x)];
}
// --- 2. logo, 5. end
const owl = bird(18); owl.c.style.transformOrigin = '50% 50%';
cap(S.meet, 4.25, 5.75, 1130, 170);
const flock = [[1, 6, 0, 8], [2, 6, 840, 8], [0, 11, 320, 0], [3, 6, 160, 2], [5, 6, 680, 2]].map(([id, sc, x]) => ({ id, sc, x, b: bird(sc) }));
const branch = document.createElement('canvas'); branch.width = 270; branch.height = 40; branch.className = 'abs'; branch.style.cssText = 'width:1080px;height:160px'; stage.append(branch);
{ const g = branch.getContext('2d')!; const cols = ['#3a2030', '#5b3440', '#7c4a4c', '#9c6455']; for (let x = 0; x < 270; x++) { const y = Math.round(9 + 3 * Math.sin(x / 40 + .6)), h = Math.round(8 - x / 60 + Math.sin(x / 7)); for (let j = 0; j < h; j++) { g.fillStyle = cols[j === 0 ? 3 : j === 1 ? 2 : j < h - 1 ? 1 : 0]; g.fillRect(x, y + j, 1, 1); } } for (const [x, d, c] of [[34, 1, '#a2ae50'], [38, 1, '#778039'], [118, 1, '#a2ae50'], [196, 1, '#778039'], [201, 1, '#a2ae50'], [246, 1, '#a2ae50']] as any) { g.fillStyle = c; const y = Math.round(16 + 3 * Math.sin(x / 40 + .6)); g.fillRect(x, y, 2, 3); g.fillRect(x + 1, y + 2 * d, 5, 3); g.fillRect(x + 3, y + 4 * d, 5, 3); g.fillStyle = '#59622b'; g.fillRect(x + 3, y + 3, 4, 1); } }
const word = el('', 'Nidō'); word.id = 'word';
const tag = el('line', S.tag); tag.style.cssText += 'font:600 50px "Inter Display";letter-spacing:-.02em';
const chips = el('line', `<span style="display:inline-block;padding:16px 38px 18px;border-radius:99px;background:#ff7a1a;color:#000;font:800 44px 'Inter Display';letter-spacing:-.015em">${S.free}</span>`);
const os = el('line', 'Windows · macOS · Linux'); os.style.cssText += 'font:600 42px "Inter Display";color:#ffffffe0';
const url = el('line', '<span style="display:inline-block;padding:14px 34px 16px;border-radius:18px;background:#141830e6">github.com/iamstedes/nido</span>'); url.style.cssText += 'font:48px STM,monospace;color:#fff';
const flash = el(''); flash.id = 'flash';
// pixel confetti
const bits = Array.from({ length: 70 }, (_, i) => { const e = el(''); const s = [12, 16, 20][i % 3]; e.style.cssText = `width:${s}px;height:${s}px;background:${['#ff7a1a', '#ffce37', '#76bdff', '#68e8b3', '#f8e1c4', '#b67ddd'][i % 6]}`; return { e, a: rnd(i + 9) * 6.28, v: 500 + rnd(i + 50) * 1100 }; });
function burst(t: number, t0: number, x: number, y: number, k = 1) { const q = t - t0; if (q < 0 || q > 1.1) return false; bits.forEach(({ e, a, v }) => { const d = v * k * (1 - Math.exp(-3.2 * q)) / 2.2; put(e, x + Math.cos(a) * d, y + Math.sin(a) * d + 620 * q * q, 1, 1 - p(q, .7, .4)); }); return true; }

function render(t: number) {
  drawSky(t); drawHook(t);
  // logo
  const go = io(p(t, 5.6, .5)), o1 = t >= 4 && t < 6.12;
  if (o1) owl.draw(0, t < 5.0 ? 4 : 0, t, t - 4.15);
  put(owl.c, 540 - 360, mix(480, 40, go), mix(back(p(t, 4, .38)), .09, go), o1 ? 1 - p(t, 6.0, .1) : 0, Math.sin((t - 4) * 9) * 5 * Math.exp(-(t - 4) * 4));
  // app
  const inn1 = out(p(t, 5.85, .55)), leave = inn(p(t, 19.6, .35)), on = t > 5.8 && t < 19.96;
  put(ed, 0, mix(1520, 0, inn1) + leave * 1300, 1, on ? 1 : 0);
  if (on) { let n = Math.floor(mix(typedFrom, vis, p(t, 6.8, 11.5))), s = '', open = ''; for (const x of tok) { if (x.startsWith('</')) { s += x; open = ''; } else if (x.startsWith('<')) { if (!n) break; s += x; open = x; } else { if (!n) break; s += x; n--; } } edPre.innerHTML = s + (open ? '</span>' : '') + `<span style="opacity:${t % .8 < .5 ? 1 : 0};color:#ff9a3d">▍</span>`; }
  const sc = appScale(t); frame.style.top = '0px'; put(frame, 0, mix(-420, appY, back(p(t, 5.95, .45))) - leave * 700, sc, on && t > 5.95 ? 1 : 0);
  // cursor
  const [cx, cy] = cursorAt(t), press = [CUES.approve, CUES.choose].reduce((m, c) => Math.max(m, t > c - .07 && t < c + .12 ? 1 : 0), 0);
  const cv = p(t, 6.7, .2) * (1 - p(t, 17.3, .2)); put(cur, cx - 7, cy - 7, press ? .82 : 1, cv);
  const rc = [CUES.approve, CUES.choose].find((c) => t >= c && t < c + .4); put(ring, cx - 60, cy - 60, rc ? .3 + out(p(t, rc, .4)) * 1.3 : 0, rc ? 1 - p(t, rc, .4) : 0);
  W.__cursor = cv > .5 ? [cx, cy] : null;
  // end
  const e = t >= 19.8, T = CUES.end;
  flock.forEach(({ id, sc, x, b }, i) => { const d = [.18, .26, 0, .34, .42][i], q = p(t, T + d, .4), land = 700 - 32 * sc + [18, 14, 14, 20, 18][i]; if (e) { const beat = (t - T - d - .4) % 1; b.draw(id, t < T + d + .4 || (t > T + d + .4 && i % 2 === Math.floor(t - T) % 2) ? 4 : 0, t, t < T + d + .4 ? .3 : beat); } put(b.c, x, mix(-400, land, back(q)), 1, e && q > 0 ? 1 : 0); });
  const pb = out(p(t, 19.8, .4)); put(branch, mix(-1080, 0, pb), 672 + 5 * Math.sin((t - 20) * 12) * Math.exp(-Math.max(0, t - 20.1) * 4) * (t > 20.1 ? 1 : 0), 1, e ? 1 : 0);
  const up = (x: HTMLElement, y: number, d: number) => { const q = p(t, T + d, .4); put(x, 0, y + (1 - back(q)) * 80, 1, e ? cl(q * 2.5) : 0); };
  up(word, 812, .3); up(tag, 1058, .55); up(chips, 1172, .8); up(os, 1302, 1.0); up(url, 1390, 1.2);
  drawCaps(t);
  if (!burst(t, 4.02, 540, 760) && !burst(t, 20.35, 540, 560, .9)) bits.forEach((b) => put(b.e, 0, 0, 1, 0));
  put(flash, 0, 0, 1, t >= 3.96 && t < 4.3 ? .9 * (1 - p(t, 3.98, .3)) : 0);
}
W.__step = async (t: number) => { const f = frame.contentWindow as any; W.__tick(t * 1000); f.__tick(t * 1000); render(t); await new Promise((r) => W.__realRaf(r)); f.__anim(); render(t); };
W.__meta = { DUR, clicks: [CUES.approve, CUES.choose] };
frame.addEventListener('load', async () => { await document.fonts.load('30px STM'); await document.fonts.load('800 100px "Inter Display"'); const f = frame.contentWindow as any; while (!f.__ready) await new Promise((r) => W.__realRaf(r)); W.__go = true; });
