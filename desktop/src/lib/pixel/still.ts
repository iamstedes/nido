// The first frame of a bird as a PNG, for what is drawn outside the page: the Touch Bar.

import { birdImage } from './avatar';
import type { Bird } from './species';

/** Rows of a frame that fit the Touch Bar: 30 points at two pixels each. */
export const STILL_ROWS = 30;

/** The first row with something in it: a mark over the head stays whole, at most the feet are cut. */
export function firstRow(frame: { data: ArrayLike<number>; width: number; height: number }): number {
  for (let i = 3; i < frame.data.length; i += 4)
    if (frame.data[i]) return Math.min(Math.floor((i - 3) / 4 / frame.width), frame.height - STILL_ROWS);
  return 0;
}

const cache = new Map<string, string>();

export function birdStill(bird: Bird, motion: number, note = false): string {
  const key = `${bird.key} ${motion} ${note}`;
  const cached = cache.get(key);
  if (cached !== undefined) return cached;
  const frame = birdImage(bird, motion, 0, note);
  const small = document.createElement('canvas');
  small.width = frame.width;
  small.height = STILL_ROWS;
  small.getContext('2d')?.putImageData(frame, 0, -firstRow(frame));
  const big = document.createElement('canvas');
  big.width = small.width * 2;
  big.height = small.height * 2;
  const ctx = big.getContext('2d');
  if (ctx) {
    ctx.imageSmoothingEnabled = false;
    ctx.drawImage(small, 0, 0, big.width, big.height);
  }
  const png = big.toDataURL('image/png').split(',')[1] ?? '';
  cache.set(key, png);
  return png;
}
