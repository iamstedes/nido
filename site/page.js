// The birds are drawn by the app's own code: birds.js and species.js are desktop/src/lib/pixel without the types.
import { birdFrame } from './birds.js';
import { TONES, colour, parent } from './species.js';

const FRAME = 80, FRAMES = 30, WORK = 1, WAIT = 3, CHEER = 4, REST = 0;
const reduced = matchMedia('(prefers-reduced-motion: reduce)');
const css = (n) => `#${n.toString(16).padStart(6, '0')}`;

const strips = new Map();
function strip(bird, pose) {
  const key = `${bird.key} ${pose}`;
  if (!strips.has(key))
    strips.set(key, Array.from({ length: FRAMES }, (_, f) => {
      const t = f * FRAME / 1000, image = new ImageData(40, 34);
      birdFrame(bird, pose, t, pose === CHEER ? t : 1).forEach((v, i) =>
        image.data.set([v >>> 16, (v >>> 8) & 255, v & 255, v ? 255 : 0], 4 * i));
      return image;
    }));
  return strips.get(key);
}

const birds = [...document.querySelectorAll('canvas[data-bird]')].map((canvas) => {
  canvas.width = 40;
  canvas.height = 34;
  const pose = Number(canvas.dataset.pose ?? REST);
  return { canvas, pen: canvas.getContext('2d'), kind: canvas.dataset.bird, tone: 'natural', pose, usual: pose, since: 0, seen: true };
});
const draw = (b, frame) => b.pen.putImageData(strip(parent(b), b.pose)[frame % FRAMES], 0, 0);

// A bird you click celebrates. In the hero it was waiting for you: then another one needs you.
const perch = birds.filter((b) => b.canvas.closest('.perch'));
function click(b) {
  if (b.pose === CHEER) return;
  const waited = b.pose === WAIT;
  Object.assign(b, { pose: CHEER, since: performance.now() });
  if (still()) draw(b, 5);
  setTimeout(() => {
    b.pose = waited ? WORK : b.usual;
    if (waited) {
      const next = perch[(perch.indexOf(b) + 2) % perch.length];
      next.pose = WAIT;
      if (still()) draw(next, 0);
    }
    if (still()) draw(b, 0);
  }, FRAMES * FRAME);
}
for (const b of birds) b.canvas.addEventListener('click', () => click(b));

const pause = document.getElementById('pause'), film = document.getElementById('film');
let paused = false;
const still = () => paused || reduced.matches;
pause.addEventListener('click', () => {
  paused = !paused;
  pause.setAttribute('aria-pressed', String(paused));
  film.src = paused ? 'hero-still.webp' : 'hero.webp';
});

const seen = new IntersectionObserver((entries) => {
  for (const e of entries) birds.find((b) => b.canvas === e.target).seen = e.isIntersecting;
});
let last = 0;
function tick(now) {
  if (!still() && now - last >= FRAME) {
    last = now;
    for (const b of birds) if (b.seen) draw(b, Math.floor((now - b.since) / FRAME));
  }
  requestAnimationFrame(tick);
}
for (const b of birds) {
  draw(b, 0);
  seen.observe(b.canvas);
}
requestAnimationFrame(tick);

const flock = birds.filter((b) => b.canvas.closest('#flock'));
function wear(tone) {
  for (const b of flock) {
    b.tone = tone;
    draw(b, 0);
    b.canvas.parentElement.style.background = `color-mix(in srgb, ${css(colour(b)[0])} 76%, black)`;
  }
}
const tones = document.getElementById('tones');
for (const tone of TONES) {
  const label = document.createElement('label'), input = document.createElement('input'), dot = document.createElement('i');
  Object.assign(input, { type: 'radio', name: 'tone', id: `tone-${tone}`, value: tone, checked: tone === 'natural' });
  dot.style.background = tone === 'natural'
    ? 'conic-gradient(#f5812e 25%, #4b94e2 0 50%, #66c052 0 75%, #ffd84a 0)'
    : css(colour({ kind: 'owl', tone })[2]);
  input.addEventListener('change', () => wear(tone));
  label.append(input, dot, tone[0].toUpperCase() + tone.slice(1));
  tones.append(label);
}
wear('natural');

// Only Windows has a single file: a browser doesn't say which processor a Mac has.
const system = navigator.userAgentData?.platform ?? navigator.platform;
if (/^win/i.test(system) && !/arm/i.test(navigator.userAgent)) {
  const file = document.querySelector('.files a'), get = document.getElementById('get');
  get.href = file.href;
  get.textContent = 'Download for Windows 11';
}
