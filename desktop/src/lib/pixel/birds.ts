/* Pixelcore · anim/motion.js · https://github.com/xikhar/pixelcore
MIT License

Copyright (c) 2026 Shikhar

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
*/
import type { Bird, Ramp } from './species';

function waveAt(c: number, skew: number, ease: number) {
  c -= Math.floor(c);
  if (ease === 3)
    return 2 * Math.abs(Math.sin(Math.PI * c)) - 1; // bounce: leaves and lands at speed
  const up = c < skew, u = up ? c / skew : (c - skew) / (1 - skew);
  let e = u;
  if (ease === 0)
    e = 0.5 - 0.5 * Math.cos(Math.PI * u); // sine
  else if (ease === 2) {
    const s = u * u * (3 - 2 * u);
    e = s * s * (3 - 2 * s);
  } // hold: dwells at both ends
  else if (ease === 4)
    e = u * u;
  else if (ease === 5)
    e = 1 - (1 - u) * (1 - u);
  return up ? 2 * e - 1 : 1 - 2 * e;
}
const ramp = (s: string): Ramp => s.split(' ').map(h => parseInt(h, 16));
const ORANGE = ramp('4a2417 a13e10 eb7017 ff982d fbc650');
const WHITE = ramp('a9a3b4 cfc9d6 ebe6ee faf7fb ffffff');
const HATS = { explore: ramp('3d4925 59622b 778039 a2ae50 cad375'), coder: ramp('aa5711 d9810c f3a816 ffce37 ffea77'), planner: ramp('532e73 75439a 9457bb b67ddd e0a9ff') };
const TOUCAN_BILL = ramp('b8420f e0631a ff8b2b ffb04a ffd98a'), MALLARD_BILL = ramp('9c6a08 cf9412 f5bd2c ffd861 ffeda4');
const PARAKEET_BILL = ramp('8a7a5c b5a47f dccba2 f2e5c2 fff7de'), BARNOWL_BILL = ramp('8a5a3c b57c58 e0a582 f3c4a6 ffe0cc');
const RED = ramp('a3341a cf4c22 ee6a30 ff8f50 ffb37c'), TAIL_BLUE = ramp('1d4f9a 2b6dc4 3f8de8 74b4ff aad6ff');
const colors = [0xf1eddd, 0x68e8b3, 0xbfabff, 0xffbb60, 0x80e8be, 0x9caee0, 0xff6a69, 0x70ccff];
// Coordinates are in the native 40 × 34 grid. Time and pose age are in seconds.
export function birdFrame(bird: Bird, s: number, t: number, age = 1, note = false) {
  const buf = new Uint32Array(1360), round = Math.round, ink = 0x171420, white = 0xfffaf3;
  function r(x: number, y: number, w: number, h: number, c: number) { x = round(x); y = round(y); for (let b = Math.max(0, y); b < Math.min(34, y + h); b++)
    for (let a = Math.max(0, x); a < Math.min(x + w, 40); a++)
      buf[b * 40 + a] = c; }
  function oval(x: number, y: number, w: number, h: number, p: number | Ramp, rot = 0) {
    let a = Math.cos(rot), b = Math.sin(rot), rad = Math.ceil(Math.max(w, h));
    x = round(x);
    y = round(y);
    for (let j = -rad; j <= rad; j++)
      for (let i = -rad; i <= rad; i++) {
        let u = (a * i + b * j) / w, v = (a * j - b * i) / h, l = u * u + v * v;
        if (l > 1)
          continue;
        let shade = .74 * Math.sqrt(1 - l) - .32 * i / w - .53 * j / h;
        r(x + i, y + j, 1, 1, typeof p === 'number' ? p : p[Math.min(4, Math.max(0, Math.floor(1.65 + shade * 3)))]);
      }
  }
  const { kind, chick, body: p, head, belly, small: kid, beat } = bird;
  const flap = waveAt(t / .48, .42, 0), breathe = waveAt(t / 2.4 + beat * .17, .46, 2), transition = Math.min(1, age / .32);
  let hop = s === 4 ? Math.max(0, Math.sin(Math.PI * Math.min(1, age / .76))) * 6 : 0;
  let tap = s === 1 ? flap : 0, sleep = s === 5, think = s === 2 ? waveAt(t / 2.4, .53, 2) : 0;
  let alert = s === 3 || s === 6, chat = s === 7, open = chat ? Math.max(0, round((waveAt(t / .32, .39, 0) + 1) * 1.6)) : 0;
  // Going in circles: one lap in 2.4 s. From the first frame (front left, facing right) the
  // bird goes right, then away showing its back, then left and towards us again.
  const lap = s === 8, turn = Math.PI * (2 / 3 - t / 1.2), vx = Math.sin(turn), away = lap && Math.cos(turn) > .45;
  const look = lap ? round(vx * 4) : 0;
  if (lap)
    for (let k = 0; k < 16; k += 2) { // the worn track on the ground
      const a = k * Math.PI / 8;
      r(20 + 17 * Math.cos(a) - 1, 30.5 + 2.6 * Math.sin(a), 3, 1, 0xf1eddd);
    }
  let x = 20 + (lap ? round(5 * Math.cos(turn)) : 0) + (s === 6 && age < .55 ? round(1.5 * Math.sin(age * 32)) : 0);
  let y = round((kid ? 22 : 21) - hop + Math.sin(transition * Math.PI) * 1.6 + (sleep ? 1 : 0) + (lap ? 1.5 * Math.sin(turn) - 1.5 : 0));
  let hy = round(y - (kid ? 3 : 4) + breathe * .65 + tap * .85 + (sleep ? 2 : 0) + (alert ? 1 : 0) + (chat ? open * .3 : 0)), hx = x + round(think * 2) + (kind === 'bluebird' ? -1 : 0);
  const eyeY = hy + (s === 1 ? 1 : 0);
  let wing = s === 3 ? 4 + flap * 2 : s === 4 ? hop : 0;
  // Belly and face, seen from the front. `fx`: the middle of the face.
  function front(bx: number, fx: number) {
    if (kind === 'penguin') oval(bx, y + 3, 9, 7, belly);
    else if (kind === 'mallard') oval(bx, y + 6, 8, 3.8, belly);
    else if (kind === 'toucan') oval(bx, y + 1, 8.4, 7, belly);
    else oval(bx, y + 4, kid ? 7.3 : 8, 5.6, belly);
    if (kind === 'barnowl') { // a heart-shaped face with a darker rim, and a few speckles
      for (const f of [-1, 1]) oval(fx + f * 4, eyeY - 1, 6, 6.6, p[1]);
      oval(fx, eyeY + 4, 6, 4.6, p[1]);
      for (const f of [-1, 1]) oval(fx + f * 4, eyeY - 1, 5, 5.6, WHITE);
      oval(fx, eyeY + 3, 5.4, 4.2, WHITE);
      r(fx - 1, eyeY - 7, 2, 4, p[1]);
      for (const [i, j] of [[-4, 7], [3, 7], [0, 9]]) r(bx + i, y + j, 1, 1, p[1]);
    }
    if (kind === 'penguin') {
      for (const f of [-1, 1]) oval(fx + f * 4, eyeY + 1, 5, 5, WHITE);
      if (!look) for (const f of [-1, 1]) r(fx + f * 9 - (f < 0 ? 0 : 1), eyeY + 2, 2, 4, 0xffc53d);
    }
    if (kind === 'robin') oval(fx, eyeY + 3, 8.2, 6.4, RED);
    if (kind === 'parakeet') {
      for (const i of [-4, 0, 4]) r(fx + i - 1, hy - 6 - (i ? 0 : 1), 2, 2, p[1]);
      for (const f of [-1, 1]) r(fx + f * 6 - 1, eyeY + 4, 3, 2, 0x4b8df0);
    }
    if (kind === 'toucan') for (const f of [-1, 1]) oval(fx + f * (look ? 4 : 5), eyeY, 4, 4, 0x43c6d8);
  }
  function beak(bx: number) {
    if (kind === 'toucan') { // it points where the bird looks
      const d = look < 0 ? -1 : 1;
      oval(bx + d * 7, eyeY + 4, 9, 3.7, TOUCAN_BILL, d * .16);
      oval(bx + d * 14, eyeY + 6, 2.6, 2.4, ink);
      r(d > 0 ? bx + 1 : bx - 11, eyeY + 5, 11, 1, 0xa63a10);
      r(bx - 1, eyeY + 1, 2, 5, ink);
    }
    else if (kind === 'mallard') {
      oval(bx, eyeY + 4, 5.4, 2.2, MALLARD_BILL);
      r(bx - 5, eyeY + 5, 11, 1, 0xa9740c);
    }
    else if (kind === 'parakeet') {
      oval(bx, eyeY + 3, 2.4, 2.9, PARAKEET_BILL);
      r(bx - 1, eyeY + 1, 3, 1, 0x4b8df0);
    }
    else if (kind === 'robin') {
      r(bx - 1, eyeY + 1, 3, 2, 0x33231c);
      r(bx, eyeY + 3, 1, 1, 0x33231c);
      r(bx - 1, eyeY + 1, 1, 1, 0x7a5a48);
    }
    else if (kind === 'barnowl') oval(bx, eyeY + 3, 1.8, 2.4, BARNOWL_BILL);
    else oval(bx, eyeY + 3, 2.5, 1.8 + open * .55, ORANGE);
  }
  // Feet, tail, body, crest and wings.
  for (let side of [-1, 1]) {
    const step = lap && flap * side > 0 ? 1 : 0;
    const web = kind === 'mallard' || kind === 'penguin' ? 1 : 0;
    r(x + side * 5 - 2 - web, y + 9 - step, 4 + 2 * web, 2, 0xd9752f);
    r(x + side * 5 - 2 - web, y + 9 - step, 3 + 2 * web, 1, 0xffb550);
  }
  if (kind === 'bluebird')
    oval(x + 11, y + 3, 4, 2, p, .42);
  if (kind === 'robin')
    oval(x + 11, y + 4, 4.5, 1.8, p, -.45);
  if (kind === 'parakeet') {
    oval(x + 12, y + 6, 6, 1.8, TAIL_BLUE, .5);
    oval(x + 11, y + 4, 5, 1.8, p, .5);
  }
  if (kind === 'mallard') {
    oval(x + 12, y + 2, 4, 2.2, WHITE, -.5);
    r(x + 13, y - 2, 2, 2, 0x3c3a4a);
  }
  oval(x, y, kid ? 10 : 12, 9.8, p);
  if (kind === 'owl')
    for (let f of [-1, 1])
      for (let i = 0; i < 8; i++) {
        let xx = hx + f * (10 - Math.floor(i * .55));
        r(xx - 1 - Math.floor(i / 3), hy - 13 + i, 3 + Math.floor(i * .65), 2, p[i < 3 ? 3 : 2]);
      }
  if (kind === 'bluebird') {
    oval(hx + 6, hy - 8, 8, 2.7, p, -.48);
    oval(hx + 8, hy - 7, 5, 2, p, -.18);
  }
  if (kind === 'robin')
    r(hx + 1, hy - 9, 2, 2, p[2]);
  if (kind === 'parakeet') {
    r(hx - 1, hy - 10, 3, 3, head[3]);
    r(hx + 1, hy - 11, 2, 2, head[2]);
  }
  if (kind === 'penguin') {
    r(hx - 1, hy - 11, 3, 2, p[3]);
    r(hx + 1, hy - 12, 3, 2, p[2]);
  }
  if (kind === 'mallard') { // the white collar, then a narrower head
    oval(hx, hy + 5, 10, 5, WHITE);
    oval(hx, hy - 1, 9.6, 8.6, head);
  }
  else
    oval(hx, hy, kid ? 10 : 11, kid ? 8 : 9.35, head);
  if (!away)
    front(x + round(look / 2), hx + look);
  for (let f of [-1, 1]) {
    let a = wing > 1 ? f * .95 : -f * .32, wx = x + f * ((kid ? 9 : 10) + (wing > 1 ? 2 : 0)), wy = y + 2 - wing;
    if (s === 2 && f === 1) {
      wx = x + 5;
      wy = y + 2;
      a = .92;
    }
    if (s === 1)
      wy += tap * f;
    oval(wx, wy, kind === 'penguin' ? 2.5 : 3.2, 5.5, p, a);
    oval(wx - f, wy - 1, 2.6, 3.9, p, a);
    if (kind === 'mallard' && wing <= 1)
      r(wx - 1, wy + 2, 3, 2, 0x3f7fe0);
  }
  // Eyes, beak and role accessories follow the head.
  const blink = (t + beat * .31 + 1.6) % 2.4 < .1;
  if (!away) for (let f of [-1, 1]) {
    let ex = hx + look + f * (look || kind === 'barnowl' || kind === 'penguin' ? 4 : 5), ey = eyeY + round(think * 1.6 * f);
    if (chick === 'reviewer') {
      oval(ex, ey, 5, 5, ink);
      oval(ex, ey, 3.6, 3.6, 0xffead0);
      r(hx - 1, ey - 1, 3, 2, ink);
    }
    if (sleep || blink || s === 4) {
      r(ex - 2, ey, 5, 2, ink);
      for (let k of [-2, 2])
        r(ex + k, ey + (s === 4 ? 1 : -1), 1, 2, ink);
    }
    else {
      oval(ex, ey, 2.38, alert ? 2.9 : 2.46, ink);
      r(ex - 1, ey - 1, 1, 1, white);
      if (s === 1)
        r(ex - 2, ey - 2, 5, 1, head[2]);
    }
  }
  if (!away) beak(hx + round(look * 1.5));
  if (open) {
    r(hx - 2, eyeY + 3, 5, open, 0x782521);
    r(hx - 1, eyeY + 3 + open, 3, 1, 0xffae38);
  }
  if (chick === 'explore' || chick === 'coder') {
    let hat = HATS[chick];
    oval(hx, hy - 7, 9, 6, hat);
    oval(hx, hy - 5, 12, 2, hat);
    if (chick === 'explore') {
      r(hx - 8, hy - 8, 17, 2, 0x564028);
      r(hx - 2, hy - 9, 5, 4, 0xffd065);
      r(hx - 1, hy - 8, 3, 2, ink);
    }
    else {
      r(hx - 1, hy - 13, 3, 7, 0xffed81);
      r(hx, hy - 13, 2, 7, 0xf5ae13);
    }
  }
  if (chick === 'planner') {
    oval(hx, hy - 8, 10, 4.6, HATS.planner, .17);
    r(hx + 3, hy - 14, 3, 3, 0xb678da);
    for (let j = 0; j < 10; j++)
      r(x + 7 + j, y + 6 - j, 3, 2, j < 2 ? white : j > 7 ? 0xf27f86 : 0xffbb41);
  }
  // Foreground props and status marks.
  if (s === 1) {
    let l = Math.min(10, round(age * 42));
    r(x - 9, 32 - l, 18, l, 0x263244);
    r(x - 8, 32 - l, 16, l, 0x485876);
    r(x - 8, 32 - l, 16, 1, 0x9aa8bc);
    r(x - 10, 32, 20, 1, 0x9baecf);
    if (l >= 8) {
      r(x - 2, 26, 5, 2, 0xc0e2ff);
      r(x - 1, 28, 3, 1, 0xc0e2ff);
      r(x + 5, 30, 2, 1, tap > 0 ? 0x80ffbd : 0x344354);
    }
  }
  // A slip of paper held in the beak: a message that waits for the end of the turn.
  if (note) {
    let u = hx + 1, v = eyeY + 4 + open;
    r(u - 1, v - 1, 12, 9, ink);
    r(u, v, 10, 7, white);
    r(u + 7, v, 3, 2, 0xb9c4d6);
    r(u + 2, v + 2, 4, 1, 0x586783);
    r(u + 2, v + 4, 6, 1, 0x586783);
  }
  let bob = round(breathe);
  if (alert) {
    let c = colors[s], u = 33, v = 2 + bob;
    if (s === 3) {
      r(u - 3, v, 6, 2, c);
      r(u + 1, v + 2, 3, 3, c);
      r(u - 1, v + 4, 4, 2, c);
      r(u - 1, v + 5, 2, 2, c);
    }
    else
      r(u - 1, v, 3, 7, c);
    r(u - 1, v + 8, 3, 2, c);
  }
  if (lap) { // an arrow that bites its tail: says it without motion and without colour
    const mark = ['..###...#', '.#...#.##', '#.....###', '#....####', '#........', '#.......#', '.#.....#.', '..#####..'];
    r(31, 2, 6, 6, ink); // no ear showing through
    for (const [c, d] of [[ink, 1], [0xf1eddd, 0]])
      mark.forEach((row, j) => [...row].forEach((m, i) => {
        if (m === '#') r(30 + i - d, 1 + j - d, 1 + 2 * d, 1 + 2 * d, c);
      }));
  }
  if (sleep)
    for (let j = 0; j < 2; j++) {
      let u = 29 + j * 5, v = 6 - 4 * j + bob, c = j ? 0x9abbee : 0xc2dcff;
      r(u, v, 4, 1, c);
      r(u + 1, v + 1, 2, 2, c);
      r(u, v + 3, 4, 1, c);
    }
  if (s === 4)
    for (let j of [-1, 1]) {
      let u = 20 + j * 15, v = 9 - j * bob;
      r(u - 2, v, 5, 1, 0xffcc56);
      r(u, v - 2, 1, 5, 0xffed99);
    }
  if (chat)
    for (let j = 0; j < 3; j++)
      r(2 + j * 2, hy + 2 - (j === 1 ? open : 1), 1, j === 1 ? open * 2 + 2 : 3, 0x72d7ff);
  return buf;
}
