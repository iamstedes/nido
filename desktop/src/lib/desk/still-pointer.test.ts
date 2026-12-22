import { beforeEach, describe, expect, it } from 'vitest';
import { StillPointer } from './still-pointer';

let now = 0;
let still: StillPointer<string>;
beforeEach(() => {
  now = 1000;
  still = new StillPointer(() => now);
});

describe('a click on what the person pointed at', () => {
  it('goes through, however fast', () => {
    still.point(10, 10, null);
    still.point(60, 10, 'approva');
    expect(still.allows(60, 10, 'approva')).toBe(true);
  });
  it('goes through with no move before it (a finger, a pen)', () => {
    expect(still.allows(60, 10, 'approva')).toBe(true);
    now += 50;
    expect(still.allows(60, 200, 'altro')).toBe(true);
  });
});

describe('a click on what came under a still pointer', () => {
  it('the second half of a double click does nothing, even if no event announced the change', () => {
    still.point(60, 10, 'primo');
    expect(still.allows(60, 10, 'primo')).toBe(true);
    now += 150;
    expect(still.allows(61, 11, 'secondo')).toBe(false);
  });
  it('nor does one meant for what was there before', () => {
    still.point(60, 10, null);
    now += 5000;
    still.point(60, 10, 'approva');
    now += 80;
    expect(still.allows(60, 10, 'approva')).toBe(false);
  });
  it('counts after a while, or once the pointer has moved, slowly too', () => {
    still.point(60, 10, 'primo');
    still.point(60, 10, 'secondo');
    now += 400;
    expect(still.allows(60, 10, 'secondo')).toBe(true);
    still.point(60, 10, 'terzo');
    for (const x of [61, 62, 63, 64]) still.point(x, 10, 'terzo');
    expect(still.allows(64, 10, 'terzo')).toBe(true);
  });
});

it('a control that acts once ignores the second half of a double click on itself', () => {
  still.point(60, 10, 'invia');
  expect(still.allows(60, 10, 'invia', true)).toBe(true);
  now += 200;
  expect(still.allows(60, 10, 'invia', true)).toBe(false);
  now += 500;
  expect(still.allows(60, 10, 'invia', true)).toBe(true);
  now += 100;
  expect(still.allows(60, 10, 'invia')).toBe(true);
});
