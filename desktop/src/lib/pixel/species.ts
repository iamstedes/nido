// Who a bird is: its species, its plumage and, for a subagent, its role. birds.ts draws it.
// The first two species are the usual ones, Claude's owl and Codex's blue bird.

export type Ramp = readonly number[];
const ramp = (s: string): Ramp => s.split(' ').map((h) => parseInt(h, 16));
const WHITE = ramp('a9a3b4 cfc9d6 ebe6ee faf7fb ffffff');
export const CREAM = ramp('94705c c2997c e3c4a4 f8e1c4 fff0db');

export const SPECIES = ['owl', 'bluebird', 'barnowl', 'penguin', 'toucan', 'robin', 'parakeet', 'mallard'] as const;
export type Species = (typeof SPECIES)[number];
export const TONES = ['natural', 'forest', 'lagoon', 'wisteria', 'cherry', 'lemon', 'frost'] as const;
export type Tone = (typeof TONES)[number];
/** What a project's bird looks like. */
export interface Look {
  kind: Species;
  tone: Tone;
}

/** From dark to light. `head`: only where it differs from the body. */
const NATURAL: Record<Species, { body: Ramp; belly: Ramp; head?: Ramp }> = {
  owl: { body: ramp('a54322 d56024 f5812e ffa447 ffc06a'), belly: CREAM },
  bluebird: { body: ramp('24498f 3269bb 4b94e2 76bdff abe1ff'), belly: ramp('4d798b 70a6c7 92c9ec b5e2ff d5efff') },
  barnowl: { body: ramp('8f6230 b98545 dcae68 f0cf96 fce7c0'), belly: WHITE },
  penguin: { body: ramp('39415a 4a5472 5f6b90 7e8bb0 aab6d4'), belly: WHITE },
  toucan: { body: ramp('43395c 594d78 766996 988bb8 bfb4da'), belly: ramp('c98a12 eab025 ffd84a ffe985 fff6c4') },
  robin: { body: ramp('5f4632 7f6045 a07e5c c2a17c e0c8a8'), belly: WHITE },
  parakeet: { body: ramp('2c7436 429c43 66c052 96dc6e c8f29c'), belly: ramp('4f9c3a 7cc24e a6de68 c9f08c e6fbb8'), head: ramp('c0900f e2b71f f7d944 ffec80 fffabd') },
  mallard: { body: ramp('6b584a 8f7864 b39c84 d1bfa8 eaddca'), belly: ramp('6e3520 924c2c b4673f d08a60 e6b08c'), head: ramp('0f5f43 187f58 27a372 50ca96 92edc6') },
};

const PLUMAGE: Record<Exclude<Tone, 'natural'>, Ramp> = {
  forest: ramp('24573a 33784d 4b9c65 78c48c aee6b8'),
  lagoon: ramp('10606b 1a838d 2ba9b0 62d0d1 a6efea'),
  wisteria: ramp('5a3a8c 7852b4 9a74d6 bd9df0 dfcbff'),
  cherry: ramp('9c3560 c4517f e4769f f7a3c0 ffd0de'),
  lemon: ramp('a07a08 c9a114 ecc52c fce063 fff3a8'),
  frost: ramp('7788a2 9fb0c8 c5d3e4 e2ebf5 ffffff'),
};

const mix = (a: Ramp, b: Ramp, k: number): Ramp =>
  a.map((v, i) => [16, 8, 0].reduce((o, s) => o | (Math.round(((v >> s) & 255) * (1 - k) + ((b[i] >> s) & 255) * k) << s), 0));

/** The colour a bird is known by: the mallard's is its head's, the others' their body's. */
export function colour({ kind, tone }: Look): Ramp {
  if (tone !== 'natural') return PLUMAGE[tone];
  return kind === 'mallard' ? NATURAL.mallard.head! : NATURAL[kind].body;
}

/** The accessories of the subagents' chicks. */
export type Chick = 'explore' | 'coder' | 'reviewer' | 'planner' | 'generic';

export interface Bird {
  readonly key: string;
  readonly kind: Species | 'chick';
  readonly chick?: Chick;
  readonly body: Ramp;
  readonly belly: Ramp;
  readonly head: Ramp;
  /** Small like a chick. */
  readonly small: boolean;
  /** Keeps two birds from blinking and breathing together. */
  readonly beat: number;
}

const CHICK_BEAT: Record<Chick, number> = { explore: 1, coder: 2, reviewer: 3, planner: 5, generic: 6 };

// The same bird is always the same object, so whoever draws it can tell that nothing changed.
const birds = new Map<string, Bird>();
function known(key: string, make: () => Omit<Bird, 'key'>): Bird {
  let b = birds.get(key);
  if (!b) birds.set(key, (b = { key, ...make() }));
  return b;
}

export function parent(look: Look): Bird {
  const { kind, tone } = look;
  return known(`${kind}/${tone}`, () => {
    const own = NATURAL[kind];
    const plain = tone === 'natural';
    const paint = colour(look);
    const body = plain || kind === 'mallard' ? own.body : paint;
    return {
      kind,
      body,
      head: kind === 'mallard' ? paint : own.head ?? body,
      // A belly of the body's own colour follows it.
      belly: !plain && (kind === 'bluebird' || kind === 'parakeet') ? mix(paint, WHITE, 0.5) : own.belly,
      small: kind === 'robin' || kind === 'parakeet',
      beat: kind === 'owl' ? 0 : kind === 'bluebird' ? 4 : 5 + SPECIES.indexOf(kind),
    };
  });
}

/** A subagent: cream, or with a touch of its family's colour. */
export function chick(role: Chick, family?: Look): Bird {
  return known(`chick/${role}/${family ? `${family.kind}/${family.tone}` : ''}`, () => {
    const body = family ? mix(CREAM, colour(family), 0.62) : CREAM;
    return { kind: 'chick', chick: role, body, head: body, belly: CREAM, small: true, beat: CHICK_BEAT[role] };
  });
}
