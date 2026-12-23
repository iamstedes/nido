// What the videos share: easing, sky, birds, captions, pointer. The page has #sky and #stage.
import { birdFrame } from '$lib/pixel/birds';
export const stage = document.getElementById('stage')!;
export const cl = (x: number, a = 0, b = 1) => Math.min(b, Math.max(a, x));
export const p = (t: number, a: number, d: number) => cl((t - a) / d);
export const out = (x: number) => 1 - (1 - x) ** 4, inn = (x: number) => x ** 3, io = (x: number) => (x < .5 ? 4 * x ** 3 : 1 - (-2 * x + 2) ** 3 / 2);
export const back = (x: number) => 1 + 2.4 * (x - 1) ** 3 + 1.4 * (x - 1) ** 2;
export const mix = (a: number, b: number, x: number) => a + (b - a) * x;
export const el = (cls: string, html = '', parent: Element = stage, tag = 'div') => { const e = document.createElement(tag); e.className = 'abs ' + cls; e.innerHTML = html; parent.append(e); return e as HTMLElement; };
export const put = (e: HTMLElement, x: number, y: number, s = 1, o = 1, r = 0) => { e.style.transform = `translate(${x}px,${y}px) scale(${s}) rotate(${r}deg)`; e.style.opacity = String(o); e.style.visibility = o <= .001 || s <= .001 ? 'hidden' : 'visible'; };

// --- sky: dithered bands over two lines of pines. `glow`: how much stars and moon show.
const sky = (document.getElementById('sky') as HTMLCanvasElement).getContext('2d')!, img = sky.createImageData(270, 480);
export const hex = (h: string) => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16));
const bayer = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5];
export const rnd = (n: number) => { const x = Math.sin(n * 127.1) * 43758.5453; return x - Math.floor(x); };
const stars = Array.from({ length: 90 }, (_, i) => [Math.floor(rnd(i) * 270), Math.floor(rnd(i + 200) ** 1.3 * 300), rnd(i + 400) * 6.28, rnd(i + 600)]);
const hill = (x: number, k: number) => k === 0 ? 392 + 14 * Math.sin(x / 34 + 1) + 6 * Math.sin(x / 11) : 424 + 11 * Math.sin(x / 27 + 3) + 5 * Math.sin(x / 9 + 1);
const pine = (x: number, k: number) => { const g = k ? 21 : 15, c = Math.floor(x / g), m = (c + .5) * g; const h = (k ? 34 : 20) * (.55 + rnd(c + k * 77) * .7), d = Math.abs(x - m); const w = k ? 8 : 5.5; return d > w ? 0 : h * (1 - d / w) + (Math.floor(d) % 3 ? 0 : 2); };
const HX = [0, 1].map((k) => Array.from({ length: 270 }, (_, x) => Math.floor(hill(x, k) - pine(x, k))));
export function paintSky(t: number, pal: number[][], h1: number[], h2: number[], glow = 1) {
  const d = img.data;
  for (let y = 0; y < 480; y++) {
    const g = cl(y / 400) * 5;
    for (let x = 0; x < 270; x++) {
      const i = (y * 270 + x) * 4, k = Math.min(5, Math.floor(g + (bayer[(y & 3) * 4 + (x & 3)] + .5) / 16));
      let c = pal[k]; if (y >= HX[1][x]) c = h2; else if (y >= HX[0][x]) c = h1;
      d[i] = c[0]; d[i + 1] = c[1]; d[i + 2] = c[2]; d[i + 3] = 255;
    }
  }
  const mx = 232, my = 30; for (let y = -13; y <= 13; y++) for (let x = -13; x <= 13; x++) if (x * x + y * y < 165 && (x + 5) ** 2 + (y + 3) ** 2 > 120) { const i = ((my + y) * 270 + mx + x) * 4; [255, 236, 200].forEach((v, j) => { d[i + j] = mix(d[i + j], v, glow); }); }
  for (const [x, y, ph, b] of stars) { const a = glow * (.35 + .65 * Math.max(0, Math.sin(t * 2.2 + ph))) * (.4 + .6 * b), i = (y * 270 + x) * 4; for (let j = 0; j < 3; j++) d[i + j] = mix(d[i + j], 255, a); }
  sky.putImageData(img, 0, 0);
}
// --- birds
export function bird(scale: number, parent: Element = stage) {
  const c = document.createElement('canvas'); c.width = 40; c.height = 34; c.className = 'abs'; c.style.width = 40 * scale + 'px'; c.style.height = 34 * scale + 'px'; parent.append(c);
  const g = c.getContext('2d')!, im = g.createImageData(40, 34);
  return { c, draw(id: number, s: number, t: number, age = 1, everyPose = false) { const q = Math.floor(t * 12.5) / 12.5, f = birdFrame(id, s, q, s === 4 || everyPose ? Math.max(0, age) : 1); f.forEach((v, i) => { const o = i * 4; im.data[o] = v >>> 16; im.data[o + 1] = (v >>> 8) & 255; im.data[o + 2] = v & 255; im.data[o + 3] = v ? 255 : 0; }); g.putImageData(im, 0, 0); } };
}
// --- captions: whole lines. One leaves completely before the next comes in, and lines never cross.
type Cap = { e: HTMLElement; l: HTMLElement[]; a: number; b: number; y: number };
const caps: Cap[] = [];
export function cap(text: string, a: number, b: number, y: number, size = 104) {
  if (caps.some((c) => a < c.b && b > c.a)) throw new Error('captions overlap: ' + text);
  const html = text.split('\n').map((l) => `<div>${l.replace(/\*([^*]+)\*/g, '<span class="hl">$1</span>')}</div>`).join('');
  const e = el('cap', html); e.style.fontSize = size + 'px'; caps.push({ e, l: [...e.children] as HTMLElement[], a, b, y });
}
export function drawCaps(t: number) {
  for (const c of caps) {
    const on = t >= c.a && t < c.b;
    put(c.e, 0, c.y, 1, on ? 1 - p(t, c.b - .12, .12) : 0); if (!on) continue;
    c.l.forEach((l, i) => { const q = out(p(t, c.a + i * .16, .26)); l.style.transform = `translateY(${(1 - q) * 16}px)`; l.style.opacity = String(q); });
  }
}
// --- the mouse pointer
export function cursor() {
  const cur = el('', '<svg width="72" height="86" viewBox="0 0 20 24"><path d="M2 2v17l4.6-4.2 3 6.7 3-1.3-3-6.5H16z" fill="#111" stroke="#fff" stroke-width="1.6"/></svg>');
  cur.style.transformOrigin = '7px 7px';
  return cur;
}
