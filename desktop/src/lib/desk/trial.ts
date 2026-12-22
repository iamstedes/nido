// «Prova guidata»: what one step can end with, the copy-ready summary and what stays on disk.
// A result holds only codes from the lists below and version numbers. No text, command, title,
// folder, path or id has a field to go in, and what comes back from disk is checked against the
// same lists. The live part (what Nidō observes) is in trial.svelte.ts.

import type { SendBlock, Surface } from '$contract/desk-api';
import { t } from '$lib/i18n';

export const STEPS = ['see', 'permission', 'question', 'send', 'focus'] as const;
export type StepId = (typeof STEPS)[number];

/** limit: Nidō says it can't do it there; incomplete: something needed for the proof is missing. */
const OUTCOMES = ['ok', 'failed', 'limit', 'incomplete', 'skipped'] as const;
export type Outcome = (typeof OUTCOMES)[number];

const BLOCKS = ['not_run', 'two_runs', 'connecting', 'restarted', 'waiting', 'ended', 'bypass', 'cloud'] as const satisfies readonly SendBlock[];

/** What Nidō itself saw. None of these alone makes a step «riuscita». */
const FACTS = [
  'appeared', 'withHooks', 'withoutHooks',
  'allowedHere', 'deniedHere', 'expired', 'permissionElsewhere',
  'questionSeen', 'readOnly', 'answerSent', 'answerRefused', 'questionClosed', 'questionElsewhere',
  'twoOpen', 'oneOpen', 'switchedSeen', 'accepted', 'viaRun', 'viaInbox', 'unconfirmed', 'copied', 'notSent',
  ...BLOCKS.map((b) => `block_${b}` as const),
] as const;
export type Fact = (typeof FACTS)[number];

/** What the person answered. */
const SAID = [
  'yours', 'wrongKind',
  'didIt', 'didNot',
  'rightAnswer', 'wrongAnswer', 'noAnswer', 'sameOptions', 'otherOptions',
  'once', 'twice', 'never', 'otherNone', 'otherGot', 'switched', 'notSwitched',
  'windowRight', 'windowOther', 'windowNone', 'windowUnsure',
  'notShown', 'noEffect', 'something',
] as const;
export type Said = (typeof SAID)[number];

const SURFACES = ['desktop', 'cli', 'unknown', 'cloud', 'editor'] as const satisfies readonly Surface[];
const HOOKS = ['installed', 'missing', 'partial', 'outdated', 'untrusted'] as const;
const SYSTEMS = ['windows11', 'windows10', 'windows', 'macos', 'linux', 'unknown'] as const;
export type System = (typeof SYSTEMS)[number];

/** Where a step was tried: read again for each one, a trial can go on after an update. */
export interface Env {
  /** The daemon was the fake one: not a real trial. */
  demo: boolean;
  system: System;
  /** Versions; "" when not read. */
  app: string;
  daemon: string;
  claude: string;
  hooks: (typeof HOOKS)[number] | '';
}

export interface StepResult {
  outcome: Outcome;
  /** The reason, for whatever is not ok: one of `facts` or of `said`. */
  why?: Fact | Said;
  facts: Fact[];
  said: Said[];
  surface: Surface;
  env: Env;
}
export type Results = Partial<Record<StepId, StepResult>>;

/** A version number of two or three parts, or "": a build stamp could hold a branch or a user name, and four parts an address. */
export function cleanVersion(v: unknown): string {
  if (typeof v !== 'string') return '';
  if (v === 'dev' || v === 'mock') return v;
  return /^v?(\d{1,5}(?:\.\d{1,5}){1,2})(?![\w.])/.exec(v)?.[1] ?? '';
}

const among = <T extends string>(list: readonly T[], v: unknown): v is T => (list as readonly unknown[]).includes(v);

export function cleanEnv(e: Partial<Record<keyof Env, unknown>>): Env {
  return {
    demo: e.demo === true,
    system: among(SYSTEMS, e.system) ? e.system : 'unknown',
    app: cleanVersion(e.app),
    daemon: cleanVersion(e.daemon),
    claude: cleanVersion(e.claude),
    hooks: among(HOOKS, e.hooks) ? e.hooks : '',
  };
}

/** Keeps only known codes, whatever comes in. Null when there is no outcome. */
export function cleanResult(r: Partial<Record<keyof StepResult, unknown>> | null | undefined): StepResult | null {
  if (!r || !among(OUTCOMES, r.outcome)) return null;
  const only = <T extends string>(list: readonly T[], v: unknown) =>
    Array.isArray(v) ? [...new Set(v.filter((x): x is T => among(list, x)))] : [];
  const out: StepResult = {
    outcome: r.outcome,
    facts: only(FACTS, r.facts),
    said: only(SAID, r.said),
    surface: among(SURFACES, r.surface) ? r.surface : 'unknown',
    env: cleanEnv((r.env ?? {}) as Partial<Env>),
  };
  if (among([...FACTS, ...SAID], r.why)) out.why = r.why;
  return out;
}

export const blockFact = (b: SendBlock | undefined): Fact[] => (among(BLOCKS, b) ? [`block_${b}`] : []);

/** The first step without a result; null when the trial is over. */
export const nextStep = (r: Results): StepId | null => STEPS.find((s) => !r[s]) ?? null;

export function parseResults(json: string | null | undefined): Results {
  let raw: unknown;
  try {
    raw = JSON.parse(json ?? '');
  } catch {
    return {};
  }
  const out: Results = {};
  if (!raw || typeof raw !== 'object') return out;
  for (const s of STEPS) {
    const r = cleanResult((raw as Record<string, never>)[s]);
    if (r) out[s] = r;
  }
  return out;
}

type Nav = { userAgent?: string; userAgentData?: { getHighEntropyValues?(k: string[]): Promise<{ platformVersion?: string }> } };

/** The system, by name only. Windows 10 and 11 differ only in the platform version, where the webview gives it. */
export async function readSystem(nav: Nav | undefined = globalThis.navigator as Nav | undefined): Promise<System> {
  const ua = nav?.userAgent ?? '';
  if (/Windows/.test(ua)) {
    try {
      const v = (await nav?.userAgentData?.getHighEntropyValues?.(['platformVersion']))?.platformVersion;
      const major = Number.parseInt(v ?? '', 10);
      if (major >= 13) return 'windows11';
      if (major > 0) return 'windows10';
    } catch {
      /* not given */
    }
    return 'windows';
  }
  if (/Mac OS X|Macintosh/.test(ua)) return 'macos';
  return /Linux|X11/.test(ua) ? 'linux' : 'unknown';
}

const uniq = (list: string[]) => [...new Set(list)].join(', ');

/** The summary to copy: who says what is on separate lines. */
export function report(results: Results): string {
  const done = STEPS.flatMap((s) => (results[s] ? [results[s]] : []));
  const envs = done.map((r) => r.env);
  const version = (k: 'app' | 'daemon' | 'claude') => uniq(envs.map((e) => e[k] || t('trial.report.unread')));
  const demos = envs.filter((e) => e.demo).length;
  const lines = [
    t('trial.report.title'),
    t(demos === 0 ? 'trial.report.real' : demos === envs.length ? 'trial.report.demo' : 'trial.report.mixed'),
    t('trial.report.system', { v: uniq(envs.map((e) => t(`trial.system.${e.system}`))) }),
    t('trial.report.nido', { app: version('app'), daemon: version('daemon') }),
    t('trial.report.claude', { v: version('claude') }),
    t('trial.report.hooks', { v: uniq(envs.map((e) => t(e.hooks ? `trial.hooks.${e.hooks}` : 'trial.report.unread'))) }),
  ];
  STEPS.forEach((s, i) => {
    const r = results[s];
    lines.push('', `${i + 1}. ${t(`trial.step.${s}.title`)}: ${t(r ? `trial.outcome.${r.outcome}` : 'trial.outcome.none')}`);
    if (!r) return;
    const byNido = r.why && among(FACTS, r.why);
    if (r.why) lines.push(`   ${t(byNido ? 'trial.report.whySeen' : 'trial.report.whySaid', { v: t(`trial.${byNido ? 'fact' : 'said'}.${r.why}`) })}`);
    if (r.outcome !== 'skipped') lines.push(`   ${t('trial.report.session', { v: t(`trial.surface.${r.surface}`) })}`);
    const facts = r.facts.filter((f) => f !== r.why).map((f) => t(`trial.fact.${f}`));
    const said = r.said.filter((f) => f !== r.why).map((f) => t(`trial.said.${f}`));
    if (facts.length) lines.push(`   ${t('trial.report.seen', { v: facts.join('; ') })}`);
    if (said.length) lines.push(`   ${t('trial.report.said', { v: said.join('; ') })}`);
    if (demos && demos < envs.length && r.env.demo) lines.push(`   ${t('trial.report.demoStep')}`);
  });
  return lines.join('\n');
}
