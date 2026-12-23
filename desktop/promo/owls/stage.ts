import { back, bird, cap, cl, cursor, drawCaps, el, hex, inn, io, mix, out, p, paintSky, put, rnd, stage } from '../scene';
import { BEAT, CUES, DUR, STR, b } from './script';
const W = window as any; W.__log = [];
type XY = [number, number]; type Spot = { x: number; y: number; s: number }; // x: middle, y: feet, s: size of a pixel

// --- sky: every mood has its own light
const look = (pal: string, h1: string, h2: string, glow: number) => ({ pal: pal.split(' ').map((c) => hex('#' + c)), h1: hex('#' + h1), h2: hex('#' + h2), glow });
const DAY = look('163a70 1f4f82 2d6a90 4f8f9b a9b98f f5b673', '2b5f6b', '173f50', 0);
const SKY: [number, ReturnType<typeof look>][] = [
  [-1, DAY],
  [CUES.work, look('1a2a5e 2a3a78 454a8c 745a98 b8748f f0a07e', '3a3568', '201f45', .2)],
  [CUES.think, look('190f36 281a52 3b2872 523a8c 7552a5 a77abf', '33225f', '1c1340', .8)],
  [CUES.wait, look('2c0b1c 481222 681a2b 8c2a32 b8443c e27c4c', '4d1526', '2c0b1a', 0)],
  [CUES.cheer, look('0b3340 0f4a4c 17655a 2f866a 76b07c d8d98c', '175045', '0c3330', 0)],
  [CUES.sleep, look('060814 0a0e1e 10142c 171a38 1e1d44 25224c', '12132a', '090a18', 1)],
  [CUES.pill, DAY],
  [CUES.end, look('1a2456 2b387c 4a4c94 7c62a0 c97f97 ffb98c', '4a3f7c', '2a2656', .5)],
];
function sky(t: number) {
  const i = SKY.findLastIndex((s) => s[0] <= t), B = SKY[i][1], A = SKY[Math.max(0, i - 1)][1], m = p(t, SKY[i][0], .16), c = (x: number[], y: number[]) => x.map((v, j) => mix(v, y[j], m));
  paintSky(t, A.pal.map((v, j) => c(v, B.pal[j])), c(A.h1, B.h1), c(A.h2, B.h2), mix(A.glow, B.glow, m));
}

// --- words
const T = CUES, gap = .02;
cap(STR.hook, -1, T.owl + .08, 176, 132);
cap(STR.owl, T.owl + .1, T.chicks[0] - gap, 176, 104);
cap(STR.chicks, T.chicks[0], T.work - gap, 176, 104);
([['work', T.think], ['think', T.wait], ['wait', T.cheer], ['cheer', T.sleep], ['sleep', T.pill]] as const).forEach(([k, z]) => cap(STR[k], T[k], z - gap, 236, 138));
cap(STR.pill, T.pill + .05, T.end - gap, 236, 104);

// --- the tree: the session on top, a branch for each subagent
const TOP = 832, ROWS = [1092, 1426], SIDE = 232;
const px = () => { const c = document.createElement('canvas'); c.width = 270; c.height = 480; c.className = 'abs full'; stage.append(c); return { c, g: c.getContext('2d')! }; };
const bark = ['#2c1a2b', '#4d2d3b', '#70444a', '#946057'], leaf = ['#4c5a2c', '#74843a', '#a2b352'];
/** A branch from x0 towards x1 (canvas pixels), thinner at the tip; q: how much of it has grown. */
function branch(g: CanvasRenderingContext2D, x0: number, x1: number, y: number, thick: number, q: number) {
  const n = Math.round(Math.abs(x1 - x0) * q), d = Math.sign(x1 - x0);
  for (let i = 0; i < n; i++) {
    const h = Math.max(2, Math.round(thick * (1 - .6 * i / Math.abs(x1 - x0)) + .6 * Math.sin(i / 5))), x = x0 + d * i;
    for (let j = 0; j < h; j++) { g.fillStyle = bark[j === 0 ? 3 : j === 1 ? 2 : j < h - 1 ? 1 : 0]; g.fillRect(x, y + j, 1, 1); }
    if (i % 23 === 14) { g.fillStyle = leaf[0]; g.fillRect(x, y + h, 5, 4); g.fillStyle = leaf[1]; g.fillRect(x - 1, y + h, 4, 3); g.fillStyle = leaf[2]; g.fillRect(x - 1, y + h, 2, 2); }
  }
}
const tree = px();
function drawTree(t: number) {
  const on = t >= T.owl - .05 && t < T.work + .4; tree.c.style.visibility = on ? 'visible' : 'hidden'; if (!on) return;
  const g = tree.g, top = TOP / 4; g.clearRect(0, 0, 270, 480);
  for (let y = top; y < 480; y++) {
    const w = Math.round(9 + (y - top) / 26 + 1.2 * Math.sin(y / 9)), x = 135 - w;
    for (let i = 0; i < 2 * w; i++) { const k = i / (2 * w), knot = (Math.floor(y / 7) * 13 + i * 5) % 17 < 2; g.fillStyle = bark[k < .16 ? 0 : k > .82 ? 0 : knot ? 1 : k > .3 && k < .62 ? 3 : 2]; g.fillRect(x + i, y, 1, 1); }
  }
  branch(g, 126, 88, top, 7, 1); branch(g, 144, 182, top, 7, 1);
  T.chicks.forEach((c, i) => branch(g, i % 2 ? 142 : 128, i % 2 ? 228 : 42, ROWS[i >> 1] / 4, 8, out(p(t, c - .16, .26))));
  put(tree.c, 0, mix(1200, 0, out(p(t, T.owl - .05, .42))) + inn(p(t, T.work, .3)) * 1500);
}
const roost = px(); // two branches for the moods
branch(roost.g, 0, 236, 0, 11, 1); branch(roost.g, 270, 12, 78, 9, 1);
const MOOD_Y = 1064, ROW_Y = MOOD_Y + 312;
function drawRoost(t: number) {
  const q = out(p(t, T.work + .05, .35)), z = inn(p(t, T.pill, .3)), on = q > 0 && z < 1;
  put(roost.c, 0, MOOD_Y - 8 + mix(900, 0, q) + z * 1100, 1, on ? 1 : 0);
}

// --- hook: a terminal with an owl on it
const term = el('', '<header><i></i><i></i><i></i><span>web-shop</span></header><p><b>~/web-shop $</b> claude</p>'); term.id = 'term';

// --- the screen, with the real app
const desk = el('', '<div class="stand"></div><div class="foot"></div><div class="wall"></div>'); desk.id = 'desk';
{ // the wallpaper: a quiet dithered dawn, in the same pixels
  const c = document.createElement('canvas'); c.width = 236; c.height = 150; c.style.cssText = 'width:944px;height:600px'; desk.querySelector('.wall')!.append(c);
  const g = c.getContext('2d')!, pal = ['#2b2a57', '#4a3a6b', '#7a4d75', '#b96a6c', '#e79a68'];
  for (let y = 0; y < 150; y++) for (let x = 0; x < 236; x++) {
    const k = Math.min(4, Math.floor(y / 34 + ((x * 3 + y * 5) % 8) / 9)), hill = 112 + 9 * Math.sin(x / 26 + 2) + 4 * Math.sin(x / 8), near = 130 + 6 * Math.sin(x / 17);
    g.fillStyle = y > near ? '#241a3d' : y > hill ? '#3c2852' : pal[k]; g.fillRect(x, y, 1, 1);
  }
}
const frame = el('', '', stage, 'iframe') as HTMLIFrameElement; frame.id = 'app'; frame.src = '/owls/app.html';
const ring = el(''); ring.style.cssText = 'width:120px;height:120px;border-radius:50%;border:7px solid #ff9a3d';
const appY = 602, away = 1500;
const appScale = (t: number) => mix(mix(3.5, 2.22, io(p(t, T.ask - .12, .4))), 3.3, io(p(t, T.approve + .3, .4)));
const slide = (t: number) => (1 - out(p(t, T.pill, .42))) * away + inn(p(t, T.end, .3)) * away;
const inApp = (sel: string, n: number, t: number, fy: number): Spot | null => {
  const r = frame.contentDocument?.querySelectorAll(sel)[n]?.getBoundingClientRect(); if (!r?.width) return null;
  const s = appScale(t); return { x: 540 + (r.left + r.width / 2 - 230) * s, y: appY + (r.top + r.height * fy) * s, s: r.width / 40 * s };
};
const LAND = T.pill + .5, OFF = T.end; // between these the birds are the app's own
const seats: Spot[] = [];
const seat = (i: number, t: number) => { const q = inApp('.critter canvas', i, t, 32 / 34); if (q) seats[i] = q; return seats[i]; };

// --- the last scene: they perch on the name
const word = el('', [...'Nidō'].map((c) => `<span>${c}</span>`).join('')); word.id = 'word'; word.style.zIndex = '2';
const WORD_Y = 545; let perch: Spot[] = [], wordX = 0;
function measure() {
  const box = word.getBoundingClientRect(), spans = [...word.children].map((s) => s.getBoundingClientRect()), g = document.createElement('canvas').getContext('2d')!;
  g.font = '800 380px "Inter Display"'; const m = [...'Nidō'].map((c) => g.measureText(c)), M = m[0];
  wordX = 540 - box.width / 2;
  // the baseline of a line-height:1 box, then the top of each letter's ink
  const base = WORD_Y + (380 - M.fontBoundingBoxAscent - M.fontBoundingBoxDescent) / 2 + M.fontBoundingBoxAscent;
  const at = (i: number, dx: number, s: number): Spot => ({ x: wordX + spans[i].left - box.left + (m[i].actualBoundingBoxRight - m[i].actualBoundingBoxLeft) / 2 + dx, y: base - m[i].actualBoundingBoxAscent + 4, s });
  perch = [at(0, 0, 8), at(1, 0, 5), at(2, 40, 5), at(3, -58, 5), at(3, 66, 5)];
}
const tag = el('line', STR.tag); tag.style.cssText += 'font:700 52px "Inter Display";letter-spacing:-.02em;text-shadow:0 3px 14px #10143099';
const chip = el('line', `<span style="display:inline-block;padding:18px 42px 20px;border-radius:99px;background:#ff7a1a;color:#000;font:800 50px 'Inter Display';letter-spacing:-.015em">${STR.free}</span>`);
const os = el('line', STR.os); os.style.cssText += 'font:700 46px "Inter Display";text-shadow:0 3px 14px #10143099';
const url = el('line', `<span style="display:inline-block;padding:16px 36px 18px;border-radius:18px;background:#141830">${STR.url}</span>`); url.style.cssText += 'font:52px STM,monospace';

// --- the flock: the owl, then explorer, builder, reviewer, planner
const flock = [0, 1, 2, 3, 5].map((id) => ({ id, b: bird(1) }));
const names = STR.names.map((n) => { const e = el('name', n); return e; });
const HOOK: Spot = { x: 540, y: 1256, s: 19 }, OWL: Spot = { x: 540, y: TOP + 6, s: 12 }, MOOD: Spot = { x: 540, y: MOOD_Y, s: 17 };
const onTree = (i: number): Spot => ({ x: 540 + (i % 2 ? SIDE : -SIDE), y: ROWS[i >> 1] + 6, s: 8 });
const onRoost = (i: number): Spot => ({ x: 540 + (i - 1.5) * 206, y: ROW_Y, s: 5 });
/** From A to B along an arc that rises by `up`. */
const fly = (A: Spot, B: Spot, q: number, up: number): Spot => { const e = io(q); return { x: mix(A.x, B.x, e), y: mix(A.y, B.y, e) - Math.sin(Math.PI * q) * up, s: mix(A.s, B.s, e) }; };
function spot(i: number, t: number): Spot | null {
  const late = i * .035;
  if (t >= OFF) return fly(seat(i, OFF), perch[i], p(t, OFF + late, .5), 160);
  if (t >= T.pill) { const to = seat(i, t); return t >= LAND ? null : fly(i ? onRoost(i - 1) : MOOD, to, p(t, T.pill + late, .5 - 4 * .035), 120); }
  if (t >= T.work) return fly(i ? onTree(i - 1) : OWL, i ? onRoost(i - 1) : MOOD, p(t, T.work, .36), 90);
  if (i) { const c = T.chicks[i - 1]; return t < c - .2 ? null : fly({ ...OWL, y: OWL.y - 60, s: 2 }, onTree(i - 1), p(t, c - .2, .32), 190); }
  return fly(HOOK, OWL, p(t, T.owl, .4), 60);
}
/** The pose and since when: 0 still, 1 at work, 2 thinks, 3 needs you, 4 cheers, 5 sleeps (birds.ts). */
function pose(i: number, t: number): [number, number] {
  if (t >= T.end) { const land = T.end + i * .035 + .5, k = Math.floor((t - b(30)) / (2 * BEAT)); if (t < land) return [4, t - T.end]; return k >= 0 && (i + k) % 2 === 0 && k < 3 ? [4, t - b(30 + 2 * k)] : [0, 9]; }
  if (t >= T.pill) return [1, 9];
  if (t >= T.sleep) return [5, t - T.sleep - i * .05];
  if (t >= T.cheer) return [4, t - T.cheer - i * .06];
  if (t >= T.wait) return i ? [0, 9] : [3, t - T.wait];
  if (t >= T.think) return [2, t - T.think - i * .04];
  if (t >= T.work) return [1, t - T.work - i * .04];
  if (i) return t < T.chicks[i - 1] + .12 ? [4, .3] : [0, 9];
  return t < b(2) ? [0, 9] : t < T.owl ? [4, t - b(2)] : [1, t - T.owl - .1];
}
// Birds move in the app's steps of 80 ms. The steps start again at every change of pose and the last,
// shorter one is skipped: otherwise a drawing could last a single frame.
const starts = [0, b(2), T.owl, T.work, T.think, T.wait, T.cheer, T.sleep, T.pill, T.end, b(30), b(32), b(34), DUR + 1];
function step(t: number) {
  const i = starts.findLastIndex((x) => x <= t), a = starts[i], n = (x: number) => Math.floor((x - a) / .08 + 1e-6);
  return a + Math.min(n(t), n(starts[i + 1]) - 1) * .08 + 1e-6;
}
function drawFlock(t: number) {
  const k = step(t);
  flock.forEach(({ id, b: { c, draw } }, i) => {
    const q = spot(i, t); if (!q) return put(c, 0, 0, 1, 0);
    const [s, age] = pose(i, k);
    draw(id, s, k, age, true);
    // On the beat everyone dips by one of its own pixels; not asleep, not in the air.
    const dip = s !== 5 && s !== 4 && t < T.end && (k / BEAT) % 1 < .3 && k > .1 ? q.s : 0;
    c.style.width = 40 * q.s + 'px'; c.style.height = 34 * q.s + 'px'; c.style.zIndex = i ? '2' : '3';
    put(c, q.x - 20 * q.s, q.y - 32 * q.s + dip);
  });
  names.forEach((e, i) => { const c = T.chicks[i] + .12, q = onTree(i), k = back(p(t, c, .2)), on = t >= c && t < T.work; e.style.zIndex = '4'; put(e, q.x - e.offsetWidth / 2, q.y + 22, k, on ? 1 - p(t, T.work - .1, .1) : 0); });
}

// The mark of the pose sits on the owl's ear, orange on orange: at this size a balloon says it better.
const ask = (() => {
  const rows = ['..########..', '.#oooooooo#.', '#ooo####ooo#', '#oo##oo##oo#', '#ooooooo##o#', '#oooooo##oo#', '#ooooo##ooo#', '#oooooooooo#', '#ooooo##ooo#', '.#oooooooo#.', '..##oo####..', '...#o#......', '...##.......'];
  const c = document.createElement('canvas'); c.width = 12; c.height = rows.length; c.className = 'abs'; c.style.cssText = `width:216px;height:${rows.length * 18}px;transform-origin:30% 100%;z-index:4`; stage.append(c);
  const g = c.getContext('2d')!; rows.forEach((r, y) => [...r].forEach((v, x) => { if (v !== '.') { g.fillStyle = v === 'o' ? '#fff4dc' : '#171420'; g.fillRect(x, y, 1, 1); } })); return c;
})();
// --- pointer, confetti
const cur = cursor(); let button: XY = [430, 860];
function pointer(t: number): XY {
  const home: XY = [900, 1130]; if (t < T.approve) { const q = inApp('.perm .allow', 0, t, .55); if (q) button = [q.x, q.y]; }
  const k = t < T.approve + .2 ? io(p(t, T.ask + .4, .5)) : 1 - io(p(t, T.approve + .2, .4));
  return [mix(home[0], button[0], k), mix(home[1], button[1], k) - Math.sin(Math.PI * k) * 40];
}
const bits = Array.from({ length: 80 }, (_, i) => { const e = el(''), s = [12, 16, 20][i % 3]; e.style.cssText = `width:${s}px;height:${s}px;z-index:1;background:${['#ff7a1a', '#ffce37', '#76bdff', '#68e8b3', '#f8e1c4', '#b67ddd'][i % 6]}`; return { e, a: rnd(i + 9) * 6.28, v: 500 + rnd(i + 50) * 1300 }; });
/** Confetti between the heights a and z only: never over words. */
function burst(t: number, t0: number, x: number, y: number, a0: number, z0: number) {
  const q = t - t0; if (q < 0 || q > .95) return false;
  bits.forEach(({ e, a, v }) => { const d = v * (1 - Math.exp(-3.4 * q)) / 2.1; const Y = y + Math.sin(a) * d + 640 * q * q; put(e, x + Math.cos(a) * d, Y, 1, (1 - p(q, .6, .35)) * p(Y, a0, 60) * (1 - p(Y, z0 - 60, 60))); }); return true;
}

function render(t: number) {
  sky(t); drawTree(t); drawRoost(t);
  const down = inn(p(t, T.owl, .28)); put(term, 0, 1244 + down * 800, 1, down < 1 ? 1 : 0);
  // the screen
  const on = t >= T.pill && t < T.end + .3, y = slide(t);
  put(desk, 0, y, 1, on ? 1 : 0); put(frame, 0, appY + y, appScale(t), on ? 1 : 0);
  frame.contentDocument!.body.classList.toggle('empty', t < LAND || t >= OFF);
  const v = p(t, T.ask + .3, .1) * (1 - p(t, T.approve + .6, .12)), [cx, cy] = pointer(t), hit = t > T.approve - .07 && t < T.approve + .12;
  cur.style.zIndex = '5'; put(cur, cx - 7, cy - 7, hit ? .82 : 1, v);
  const r = t >= T.approve && t < T.approve + .4; ring.style.zIndex = '5'; put(ring, cx - 60, cy - 60, r ? .3 + out(p(t, T.approve, .4)) * 1.3 : 0, r ? 1 - p(t, T.approve, .4) : 0);
  drawFlock(t);
  put(ask, 706, 446 - 14 * Math.abs(Math.sin((t - T.wait) / BEAT * Math.PI)), back(p(t, T.wait + .06, .2)), t > T.wait + .06 && t < T.cheer ? 1 : 0);
  // the name
  const e = t >= T.end; put(word, wordX, mix(WORD_Y + 1300, WORD_Y, back(p(t, T.end + .06, .42))), 1, e ? 1 : 0);
  const up = (x: HTMLElement, y: number, n: number) => { const q = p(t, b(n), .32); put(x, 0, y + (1 - out(q)) * 60, 1, e ? cl(q * 2) : 0); };
  up(tag, 958, 29); up(chip, 1060, 29.5); up(os, 1200, 30); up(url, 1290, 30.5);
  drawCaps(t);
  if (!burst(t, T.cheer + .02, 540, 760, 400, 1700) && !burst(t, b(30), 540, 480, 130, 930)) bits.forEach((q) => put(q.e, 0, 0, 1, 0));
}
W.__step = async (t: number, shot = true) => {
  const f = frame.contentWindow as any, live = t >= T.pill - .05 && t < T.end + .4; W.__tick(t * 1000); f.__tick(t * 1000);
  if (shot || live) render(t); await new Promise((r) => W.__realRaf(r)); f.__anim(); if (shot || live) render(t);
  W.__cursor = t > T.ask + .35 && t < T.approve + .6 ? pointer(t) : null;
};
W.__meta = { DUR, clicks: [T.approve] };
frame.addEventListener('load', async () => {
  await document.fonts.load('30px STM'); await document.fonts.load('800 100px "Inter Display"');
  const f = frame.contentWindow as any; while (!f.__ready) await new Promise((r) => W.__realRaf(r));
  const css = f.document.createElement('style'); css.textContent = '.empty .critter canvas{visibility:hidden}'; f.document.head.append(css);
  measure(); W.__go = true;
});
