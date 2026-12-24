import type { Node } from '$contract/desk-api';
import { birdFrame } from './birds';
import type { Bird } from './species';
/** What the bird shows. Several tools share a pose: there is one drawing for «at work». */
export type Pose = 'work' | 'think' | 'loop' | 'wait' | 'err' | 'cheer' | 'done' | 'idle';

// Steps that arrange the work instead of doing it: plans, to-do lists, jobs
// given to other agents. The bird thinks; with any other tool it works.
const ARRANGING = new Set([
  'EnterPlanMode', 'ExitPlanMode', 'update_plan',
  'TodoWrite', 'TaskCreate', 'TaskUpdate', 'TaskGet', 'TaskList',
  'Task', 'Agent',
]);
/** "mcp__server__update_plan" → "update_plan". */
const ownName = (tool: string) => tool.slice(tool.startsWith('mcp__') ? tool.lastIndexOf('__') + 2 : 0);

/** The pose for a node, from its state and, while it works, from its tool. */
export function poseFor(node: Pick<Node, 'state' | 'activity' | 'attention' | 'stateSince' | 'repeat'>, now: number): Pose {
  if (node.state === 'needs_attention') return node.attention?.kind === 'error' ? 'err' : 'wait';
  if (node.state === 'completed') return now - Date.parse(node.stateSince) < CHEER_MS ? 'cheer' : 'done';
  if (node.state !== 'working') return 'idle';
  if (node.repeat) return 'loop'; // the same call keeps failing (a hint)
  const tool = node.activity?.tool;
  return !tool || ARRANGING.has(ownName(tool)) ? 'think' : 'work';
}
// Keep permission and error marks visible even while the answer is being read.
export function motionFor(pose: Pose, speaking: boolean) {
  if (pose === 'wait')
    return 3;
  if (pose === 'err')
    return 6;
  if (speaking)
    return 7;
  switch (pose) {
    case 'done': return 0;
    case 'work': return 1;
    case 'think': return 2;
    case 'cheer': return 4;
    case 'idle': return 5;
    case 'loop': return 8;
  }
}
// A frame always occupies the entire canvas. No sliding strip or fractional
// offsets when the webview scales a bird on hover.
const cache = new Map<string, ImageData[]>();
/** Strips kept: 30 frames each, about 20 MB in all. The one used longest ago goes first. */
export const STRIPS = 128;
export const frameMs = 80;
const frameCount = 30;
// The jump of a bird that has just finished plays once; it stays in that pose
// for as long again, so a look up a moment later still catches it.
const CHEER_MS = 2 * frameCount * frameMs;

/** One frame, ready for a canvas. */
export function birdImage(bird: Bird, motion: number, t = 0, note = false): ImageData {
  const pixels = birdFrame(bird, motion, t, motion === 4 || motion === 6 ? t : 1, note);
  const image = new ImageData(40, 34);
  pixels.forEach((v, i) => {
    const offset = 4 * i;
    image.data[offset] = v >>> 16;
    image.data[offset + 1] = (v >>> 8) & 255;
    image.data[offset + 2] = v & 255;
    image.data[offset + 3] = v ? 255 : 0;
  });
  return image;
}

export function birdFrames(bird: Bird, motion: number, note = false) {
  const key = `${bird.key} ${motion} ${note}`;
  const frames = cache.get(key) ?? Array.from({ length: frameCount }, (_, f) => birdImage(bird, motion, f * frameMs / 1000, note));
  cache.delete(key);
  cache.set(key, frames); // now the last one used
  if (cache.size > STRIPS) cache.delete(cache.keys().next().value!);
  return frames;
}
