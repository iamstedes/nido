import { describe, expect, it, vi } from 'vitest';
import { birdFrames, frameMs, motionFor, poseFor, STRIPS } from './avatar';
import { birdFrame } from './birds';
import { chick, parent, SPECIES, TONES, type Look } from './species';
import { at, node } from '../desk/fixtures';

const natural = SPECIES.map((kind) => parent({ kind, tone: 'natural' }));
const chicks = (['explore', 'coder', 'reviewer', 'planner', 'generic'] as const).map((role) => chick(role));
const all = [...natural, ...chicks];

describe('avatar', () => {
  const now = Date.parse(at(100));

  it('works with a tool, thinks without one or while it arranges the work', () => {
    const pose = (tool: string) => poseFor(node('s', { activity: { tool, detail: '' } }), now);
    for (const tool of ['Read', 'Edit', 'Bash', 'WebSearch', 'SomethingNew', 'mcp__db__query']) expect(pose(tool), tool).toBe('work');
    for (const tool of ['Task', 'Agent', 'TodoWrite', 'TaskCreate', 'ExitPlanMode', 'mcp__turn__update_plan']) expect(pose(tool), tool).toBe('think');
    expect(poseFor(node('s'), now)).toBe('think');
  });

  it('walks in circles while the same call keeps failing, unless it needs you', () => {
    const repeat = { tool: 'Bash', failures: 3 };
    expect(poseFor(node('s', { activity: { tool: 'Bash', detail: '' }, repeat }), now)).toBe('loop');
    expect(poseFor(node('s', { repeat }), now)).toBe('loop');
    const attention = { kind: 'permission' as const, title: '', detail: '', context: '' };
    expect(poseFor(node('s', { state: 'needs_attention', attention, repeat }), now)).toBe('wait');
    expect(poseFor(node('s', { state: 'idle', repeat }), now)).toBe('idle');
    expect(motionFor('loop', false)).toBe(8);
  });

  it('tells the circling pose apart in its first frame, the only one with reduced motion', () => {
    for (const bird of all) {
      const first = birdFrame(bird, 8, 0).map(c => (c ? 1 : 0)); // shape only, no colour
      for (let motion = 0; motion < 8; motion++) {
        const other = birdFrame(bird, motion, 0);
        expect(first.filter((p, i) => p !== (other[i] ? 1 : 0)).length).toBeGreaterThan(40);
      }
    }
  });

  it('asks while it needs you, alarms on errors', () => {
    const a = { kind: 'permission' as const, title: '', detail: '', context: '' };
    expect(poseFor(node('s', { state: 'needs_attention', attention: a }), now)).toBe('wait');
    expect(poseFor(node('s', { state: 'needs_attention', attention: { ...a, kind: 'error' } }), now)).toBe('err');
  });

  it('celebrates when it finishes, then waits to be looked at', () => {
    expect(poseFor(node('s', { state: 'completed', stateSince: at(98) }), now)).toBe('cheer');
    expect(poseFor(node('s', { state: 'completed', stateSince: at(10) }), now)).toBe('done');
    expect(poseFor(node('s', { state: 'completed', stateSince: '' }), now)).toBe('done');
    expect(poseFor(node('s', { state: 'idle' }), now)).toBe('idle');
  });

  it('tells every species and every role apart without colour', () => {
    for (const motion of [0, 3, 5]) {
      const drawn = natural.map((b) => birdFrame(b, motion, 0));
      const shapes = drawn.map((f) => f.map((c) => (c ? 1 : 0)));
      // The outline, or the face where two outlines are close (barn owl and penguin).
      for (let i = 0; i < shapes.length; i++)
        for (let j = 0; j < i; j++) {
          const outline = shapes[i].filter((p, k) => p !== shapes[j][k]).length;
          const grey = (c: number) => 0.3 * (c >> 16) + 0.59 * ((c >> 8) & 255) + 0.11 * (c & 255);
          const light = drawn[i].filter((c, k) => Math.abs(grey(c) - grey(drawn[j][k])) > 40).length;
          expect(outline + light, `${SPECIES[i]} and ${SPECIES[j]}, motion ${motion}`).toBeGreaterThan(80);
        }
    }
    expect(new Set(chicks.map((b) => birdFrame(b, 0, 0).join())).size).toBe(5);
  });

  it('dresses a bird, and its chicks with it, without changing its shape', () => {
    for (const kind of SPECIES) {
      const looks: Look[] = TONES.map((tone) => ({ kind, tone }));
      for (const birds of [looks.map(parent), looks.map((l) => chick('coder', l))]) {
        const frames = birds.map((b) => birdFrame(b, 1, 0));
        expect(new Set(frames.map((f) => f.join())).size, kind).toBe(TONES.length);
        expect(new Set(frames.map((f) => f.map((c) => (c ? 1 : 0)).join())).size, kind).toBe(1);
      }
    }
  });

  it('is the same object each time, so nothing restarts when the tree changes', () => {
    expect(parent({ kind: 'toucan', tone: 'frost' })).toBe(parent({ kind: 'toucan', tone: 'frost' }));
    expect(chick('coder', { kind: 'toucan', tone: 'frost' })).toBe(chick('coder', { kind: 'toucan', tone: 'frost' }));
    expect(chick('coder')).not.toBe(chick('coder', { kind: 'owl', tone: 'natural' }));
  });

  it('keeps attention visible over speech', () => {
    expect(motionFor('wait', true)).toBe(3);
    expect(motionFor('err', true)).toBe(6);
    expect(motionFor('work', true)).toBe(7);
    expect(motionFor('work', false)).toBe(1);
  });

  it('draws each chick frame at its original coordinates with no adjacent pixels', () => {
    vi.stubGlobal('ImageData', class {
      data: Uint8ClampedArray;
      constructor(public width: number, public height: number) {
        this.data = new Uint8ClampedArray(width * height * 4);
      }
    });
    try {
      const bird = chick('coder');
      const frames = birdFrames(bird, 1);
      expect(frames).toHaveLength(30);
      frames.forEach((frame, i) => {
        expect([frame.width, frame.height]).toEqual([40, 34]);
        const original = birdFrame(bird, 1, i * frameMs / 1000, 1);
        expect(original.every((pixel, j) => frame.data[4 * j + 3] === (pixel ? 255 : 0))).toBe(true);
      });
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('keeps every bird, pose and slip apart in the frame cache', () => {
    vi.stubGlobal('ImageData', class {
      data: Uint8ClampedArray;
      constructor(public width: number, public height: number) {
        this.data = new Uint8ClampedArray(width * height * 4);
      }
    });
    try {
      const drawn = [];
      const seven = [natural[0], natural[1], ...chicks];
      for (const bird of seven)
        for (let motion = 0; motion < 9; motion++)
          for (const note of [false, true]) drawn.push({ bird, motion, note, frames: birdFrames(bird, motion, note) });
      expect(new Set(drawn.map((d) => d.frames)).size).toBe(7 * 9 * 2);
      // Asked again once all are cached, each one is still its own drawing.
      for (const { bird, motion, note, frames } of drawn) {
        expect(birdFrames(bird, motion, note)).toBe(frames);
        const own = birdFrame(bird, motion, 0, motion === 4 || motion === 6 ? 0 : 1, note);
        const got = frames[0].data;
        expect(own.every((c, i) => ((got[4 * i] << 16) | (got[4 * i + 1] << 8) | got[4 * i + 2]) === (c & 0xffffff))).toBe(true);
      }
      // The slip shows in every pose, the circling one included.
      for (const bird of all)
        for (let motion = 0; motion < 9; motion++)
          expect(birdFrame(bird, motion, 0, 1, true)).not.toEqual(birdFrame(bird, motion, 0, 1, false));
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('forgets the strip used longest ago, and only that', () => {
    vi.stubGlobal('ImageData', class {
      data = new Uint8ClampedArray(0);
    });
    try {
      const looks = SPECIES.flatMap((kind) => TONES.map((tone) => parent({ kind, tone })));
      const wanted = looks.flatMap((bird) => [0, 1, 2].map((motion) => ({ bird, motion }))).slice(0, STRIPS + 1);
      const first = wanted.slice(0, STRIPS).map(({ bird, motion }) => birdFrames(bird, motion));
      expect(birdFrames(wanted[0].bird, wanted[0].motion)).toBe(first[0]); // used again
      birdFrames(wanted[STRIPS].bird, wanted[STRIPS].motion);
      expect(birdFrames(wanted[0].bird, wanted[0].motion)).toBe(first[0]);
      expect(birdFrames(wanted[1].bird, wanted[1].motion)).not.toBe(first[1]);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('renders all bird and motion combinations on the same grid', () => {
    for (const bird of all) {
      for (let motion=0;motion<9;motion++) {
        const pixels=birdFrame(bird,motion,0);
        expect(pixels.length).toBe(40*34);
        expect(pixels.some(Boolean)).toBe(true);
        expect([0.24,0.4,0.96,1.44].some(t=>{
          const next=birdFrame(bird,motion,t,t);
          return next.some((c,i)=>c!==pixels[i]);
        })).toBe(true);
      }
    }
  });
});
