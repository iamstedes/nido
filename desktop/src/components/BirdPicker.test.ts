import { beforeEach, describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import { node, session } from '$lib/desk/fixtures';
import { dress, flock } from '$lib/pixel/flock.svelte';
import BirdPicker from './BirdPicker.svelte';

const s = session('claude:1', [node('claude:1')]);
const body = () => render(BirdPicker, { props: { session: s, ondone: () => {} } }).body;

describe('changing the bird', () => {
  beforeEach(() => { flock.looks = {}; flock.perProject = true; });

  it('names every bird and plumage, with the present ones chosen', () => {
    dress(s, { kind: 'toucan', tone: 'frost' });
    const out = body();
    expect(out.match(/type="radio"/g)).toHaveLength(8 + 7);
    for (const name of ['Tucano', 'Pettirosso', 'Brina', 'Glicine', "L'uccello di example"]) expect(out).toContain(name);
    const checked = [...out.matchAll(/<input[^>]*>/g)].map((m) => m[0]).filter((x) => / checked/.test(x)).map((x) => x.match(/value="(\w+)"/)![1]);
    expect(checked).toEqual(['toucan', 'frost']);
  });
  it('offers nothing for a project without a bird', () => {
    expect(body()).not.toContain('radio');
  });
});
