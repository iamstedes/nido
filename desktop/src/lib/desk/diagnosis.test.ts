import { describe, expect, it, vi } from 'vitest';
import type { Diagnosis as Facts, HooksCheck } from '$contract/desk-api';
import { setLanguage } from '$lib/i18n';
import { Diagnosis, checksOf, summaryOf, type Findings } from './diagnosis.svelte';
import { session, node, tree } from './fixtures';
import { DeskStore } from './store.svelte';
import { DeskError, type DeskTransport, type HooksChange } from './transport';

const file = '/home/user/.claude/settings.json';
const hooks = (over: Partial<HooksCheck> = {}): HooksCheck => ({ harness: 'claude', file, status: 'installed', repairable: false, ...over });
const facts = (h: HooksCheck = hooks(), claude: Facts['claude'] = { found: true, path: '/bin/claude', version: '2.1.353', versionTested: 'yes' }): Facts =>
  ({ agentctl: '/bin/agentctl', claude, claudeTested: '2.1.346, 2.1.353', hooks: [h] });
const missing = hooks({ status: 'missing', repairable: true });
const around = { sidecar: null, silent: 0 };
const look = (f: Partial<Findings>, a = around) => checksOf({ service: { state: 'ok' }, facts: facts(), ...f }, a);
const of = (h: HooksCheck, service: Findings['service'] = { state: 'ok' }) => look({ facts: facts(h), service }).find((c) => c.id === 'claudeHooks')!;

describe('what the checks say', () => {
  it('healthy: everything is fine, and there is nothing to do', () => {
    const all = look({});
    expect(all.map((c) => [c.id, c.level, c.step])).toEqual([['service', 'ok', undefined], ['claude', 'ok', undefined], ['claudeHooks', 'ok', undefined]]);
    expect(summaryOf(all)).toEqual({ level: 'ok', text: 'Tutto quello che ho controllato va bene' });
  });

  it('missing, partial, old hooks and an agentctl that is gone are problems to repair here', () => {
    expect(of(missing)).toMatchObject({ level: 'problem', repair: 'claude' });
    expect(of(hooks({ status: 'partial', missing: ['Stop', 'PreCompact'], repairable: true }))).toMatchObject({ repair: 'claude', text: expect.stringContaining('Stop, PreCompact') });
    expect(of(hooks({ status: 'outdated', repairable: true }))).toMatchObject({ repair: 'claude', text: expect.stringContaining('versione precedente') });
    expect(of(hooks({ status: 'outdated', missingProgram: '/old/agentctl', repairable: true }))).toMatchObject({ repair: 'claude', text: expect.stringContaining('/old/agentctl') });
  });

  it('offers no repair where there is none, and says why', () => {
    const unreadable = of(hooks({ status: 'unreadable', reason: 'riga 3' }));
    expect(unreadable).toMatchObject({ level: 'problem', step: expect.stringContaining('riga 3') });
    expect(unreadable.repair).toBeUndefined();
    expect(of(hooks({ status: 'missing', reason: 'Claude Code 2.1.100 è troppo vecchio' })).step).toContain('troppo vecchio');
    expect(of(hooks({ missingProgram: '/bin/agentctl', reason: 'chiudi Nidō' }))).toMatchObject({ level: 'problem', step: expect.stringContaining('chiudi Nidō') });
    expect(of(hooks({ status: 'untrusted' })).step).toContain('Apri Codex');
  });

  it('a Claude Code that is not found is never said to be not installed', () => {
    const claude = (c: Facts['claude']) => look({ facts: facts(hooks(), c) })[1];
    expect(claude({ found: false })).toMatchObject({ level: 'unknown', text: expect.stringContaining('Non vuol dire che non sia installato') });
    expect(claude({ found: true, path: '/bin/claude' })).toMatchObject({ level: 'unknown', step: expect.stringContaining('claude --version') });
    expect(claude({ found: true, version: '2.2.0', versionTested: 'no' })).toMatchObject({ level: 'unknown', text: expect.stringContaining('2.1.346, 2.1.353') });
  });

  it('service unreachable: says the next step, and what can be told without it', () => {
    const service = { state: 'unreachable' } as const;
    const mine = look({ service, facts: facts(missing) }, { ...around, sidecar: { state: 'restarting' } as never });
    expect(mine[0]).toMatchObject({ level: 'problem', step: expect.stringContaining('lo riavvia da solo') });
    expect(mine[1].level).toBe('ok');
    expect(mine[2]).toMatchObject({ level: 'problem', step: expect.stringContaining('serve il servizio') });
    expect(mine[2].repair).toBeUndefined();
    const blind = look({ service, facts: null }, { ...around, sidecar: { state: 'external' } as never });
    expect(blind[0].step).toContain('agentctl serve');
    expect(blind.slice(1).map((c) => c.level)).toEqual(['unknown', 'unknown']);
  });

  it('every line has its words in both languages', () => {
    const states = ['missing', 'partial', 'outdated', 'untrusted', 'installed', 'unreadable'] as const;
    for (const lang of ['en', 'it'] as const) {
      setLanguage(lang);
      for (const status of states) for (const repairable of [true, false]) for (const state of ['ok', 'old', 'unreachable'] as const) {
        for (const c of look({ service: { state }, facts: facts(hooks({ status, repairable })) }, { ...around, silent: 1 })) {
          expect(`${c.title} ${c.text} ${c.step ?? ''}`).not.toMatch(/diagnosis\.|\{\w+\}/);
          if (c.level !== 'ok') expect(c.step, c.id).toBeTruthy();
        }
      }
    }
    setLanguage('it');
  });
});

const change = (over: Partial<HooksChange> = {}): HooksChange => ({ tool: 'claude', file, changed: true, written: false, diff: '+ hooks', ...over });

/** A desk whose service says `answers`, one for each check (the last one stays). */
function desk(answers: (Facts | Error)[], installHooks = vi.fn(async (_: string, dry: boolean) => change(dry ? {} : { written: true, backup: `${file}.bak` })), localDiagnosis?: () => Promise<Facts>) {
  const diagnosis = vi.fn(async () => {
    const a = answers.length > 1 ? answers.shift()! : answers[0];
    if (a instanceof Error) throw a;
    return a;
  });
  const store = new DeskStore({ kind: 'browser', nativeFocus: false, diagnosis, installHooks, localDiagnosis } as unknown as DeskTransport);
  return { d: new Diagnosis(store), store, diagnosis, installHooks };
}

describe('the repair', () => {
  it('shows the change, writes after the yes, and says repaired only after a new check', async () => {
    const { d, diagnosis, installHooks } = desk([facts(missing), facts()]);
    await d.check();
    expect(installHooks).not.toHaveBeenCalled();
    await d.repair(); // nothing was shown yet
    expect(installHooks).not.toHaveBeenCalled();
    await d.preview('claude');
    expect(d.proposal?.diff).toBe('+ hooks');
    expect(installHooks.mock.calls).toEqual([['claude', true]]);
    await d.repair();
    expect(installHooks.mock.calls.at(-1)).toEqual(['claude', false]);
    expect(diagnosis).toHaveBeenCalledTimes(2);
    expect(d.outcome).toMatchObject({ kind: 'repaired', change: { backup: `${file}.bak` } });
    expect(d.proposal).toBeNull();
  });

  it('refused by the person: nothing is written', async () => {
    const { d, installHooks } = desk([facts(missing)]);
    await d.preview('claude');
    d.cancel();
    await d.repair();
    expect(installHooks.mock.calls).toEqual([['claude', true]]);
  });

  it('refused by the service: says why and changes nothing', async () => {
    const { d } = desk([facts(missing)], vi.fn(async () => { throw new DeskError(500, 'troppo vecchio'); }));
    await d.preview('claude');
    expect(d.outcome).toEqual({ kind: 'previewFailed', error: 'troppo vecchio' });
    expect(d.proposal).toBeNull();
  });

  it('failed: says so, with a new check of how things are', async () => {
    const { d, diagnosis } = desk([facts(missing)], vi.fn(async (_: string, dry: boolean) => {
      if (!dry) throw new DeskError(500, 'disco pieno');
      return change();
    }));
    await d.preview('claude');
    await d.repair();
    expect(d.outcome).toEqual({ kind: 'failed', error: 'disco pieno' });
    expect(diagnosis).toHaveBeenCalledTimes(1);
    expect(d.checks.at(-1)).toMatchObject({ level: 'problem', repair: 'claude' });
  });

  it('never claims success when the new check is not fine, or could not be made', async () => {
    for (const after of [facts(missing), new DeskError(0, 'giù')]) {
      const { d } = desk([after]);
      await d.preview('claude');
      await d.repair();
      expect(d.outcome?.kind).toBe('unconfirmed');
    }
  });

  it('asks again when the file changed after the preview', async () => {
    let diff = '+ one';
    const install = vi.fn(async (_: string, dry: boolean) => change({ diff, written: !dry }));
    const { d } = desk([facts()], install);
    await d.preview('claude');
    diff = '+ two';
    await d.repair();
    expect(install.mock.calls.every(([, dry]) => dry)).toBe(true);
    expect(d.outcome?.kind).toBe('changedMeanwhile');
    expect(d.proposal?.diff).toBe('+ two');
    await d.repair();
    expect(d.outcome?.kind).toBe('repaired');
  });

  it('a second click while it repairs writes once', async () => {
    const { d, installHooks } = desk([facts()]);
    await d.preview('claude');
    await Promise.all([d.repair(), d.repair()]);
    expect(installHooks.mock.calls.filter(([, dry]) => !dry)).toHaveLength(1);
  });
});

describe('the service', () => {
  it('when it does not answer, the app reads the files itself', async () => {
    const { d } = desk([new DeskError(0, 'refused')], undefined, async () => facts(missing));
    await d.check();
    expect(d.findings?.service).toEqual({ state: 'unreachable' });
    expect(d.checks.map((c) => c.level)).toEqual(['problem', 'ok', 'problem']);
  });

  it('tells an older service and an error from no answer', async () => {
    const old = desk([new DeskError(404, 'x')], undefined, async () => { throw new Error('no agentctl'); }).d;
    await old.check();
    expect(old.findings).toEqual({ service: { state: 'old' }, facts: null });
    const broken = desk([new DeskError(500, 'guasto')]).d;
    await broken.check();
    expect(broken.checks[0].text).toContain('guasto');
  });

  it('counts the open sessions no hook has spoken for', async () => {
    const { d, store } = desk([facts()]);
    store.tree = tree([session('claude:a', [node('claude:a')], { tracking: 'seen' }), session('claude:b', [node('claude:b')])]);
    await d.check();
    expect(d.checks.at(-1)).toMatchObject({ id: 'sessions', level: 'unknown', text: expect.stringContaining(': 1.') });
  });
});
