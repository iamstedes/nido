// "I gave every coding agent an owl": words and times. Everything lands on a beat; 36 beats, 9 bars.
export const FPS = 60, FRAMES = 982, DUR = FRAMES / FPS;
export const BEAT = 60 / 132, b = (n: number) => n * BEAT;
export const CUES = {
  owl: b(4), chicks: [8, 8.75, 9.5, 10.25].map(b),
  work: b(12), think: b(14), wait: b(16), cheer: b(18), sleep: b(20),
  pill: b(22), ask: b(24), approve: b(26.25), end: b(28),
};
export const STR = {
  hook: 'I gave every\ncoding agent\n*an owl.*',
  owl: 'Orange owl =\n*Claude Code session*', chicks: 'Chicks =\n*its subagents*',
  names: ['Explorer', 'Builder', 'Reviewer', 'Planner'],
  work: '*Busy* coding.', think: 'Thinking *hard.*', wait: '*Needs you!*', cheer: 'Done. *Party!*', sleep: 'Idle. *Zzz.*',
  pill: 'They live in a pill\n*on your screen.*',
  title: 'New cart page', subs: ['Find the old cart', 'Build the cart', 'Check the diff', 'Plan the steps'],
  tag: 'Your coding agents, one glance away.', free: 'Free & open source', os: 'Windows · macOS · Linux', url: 'github.com/iamstedes/nido',
};
