// «Qualcosa non va?»: what is wrong with the service, Claude Code and the hooks, and the repair of
// the hooks. The daemon finds the facts (GET /desk/v1/diagnosis); here they become plain words with
// the next step. Nothing is written before repair(), and only a new check says that it worked.

import type { Diagnosis as Facts, Harness, HooksCheck } from '$contract/desk-api';
import { t } from '$lib/i18n';
import type { DeskStore } from './store.svelte';
import type { HooksChange, SidecarStatus } from './transport';

export type Level = 'ok' | 'problem' | 'unknown';

/** One line of the diagnosis: how it is, and what to do next. */
export interface Check {
  id: 'service' | 'sessions' | Harness | `${Harness}Hooks`;
  title: string;
  level: Level;
  text: string;
  step?: string;
  /** The hooks can be repaired from here. */
  repair?: Harness;
}

/** How the service answered: old, one that doesn't know the diagnosis. */
export type Service = { state: 'ok' | 'old' | 'unreachable' } | { state: 'error'; error: string };

export interface Findings {
  service: Service;
  /** null: nobody could read them. Read by the app's own agentctl when the service didn't answer. */
  facts: Facts | null;
}

export interface Around {
  sidecar: SidecarStatus | null;
  /** Open Claude sessions no hook has spoken for. */
  silent: number;
}

const message = (e: unknown) => String((e as Error)?.message ?? e);

export function checksOf({ service, facts }: Findings, { sidecar, silent }: Around): Check[] {
  const online = service.state === 'ok';
  const out = [serviceCheck(service, sidecar)];
  if (!facts) {
    const blind = { level: 'unknown' as const, text: t('diagnosis.noFacts'), step: t('diagnosis.afterService') };
    out.push({ id: 'claude', title: t('diagnosis.claude.title'), ...blind });
    out.push({ id: 'claudeHooks', title: t('diagnosis.hooks.title', { tool: t('agents.claude') }), ...blind });
    return out;
  }
  out.push(claudeCheck(facts), ...facts.hooks.map((h) => hooksCheck(h, online)));
  if (online && silent) {
    out.push({ id: 'sessions', title: t('diagnosis.sessions.title'), level: 'unknown', text: t('diagnosis.sessions.seen', { n: silent }), step: t('diagnosis.sessions.reopen') });
  }
  return out;
}

function serviceCheck(service: Service, sidecar: SidecarStatus | null): Check {
  const say = (level: Level, text: string, step?: string): Check => ({ id: 'service', title: t('diagnosis.service.title'), level, text, step });
  if (service.state === 'ok') return say('ok', t('diagnosis.service.ok'));
  if (service.state === 'old') return say('problem', t('diagnosis.service.old'), t('diagnosis.service.reopen'));
  const section = t('settings.daemonAndLink');
  const step = sidecar?.state === 'external' ? t('diagnosis.service.external', { section }) : t('diagnosis.service.restarts', { section, button: t('settings.save') });
  return say('problem', service.state === 'error' ? t('diagnosis.service.error', { error: service.error }) : t('diagnosis.service.unreachable'), step);
}

function claudeCheck({ claude: c, claudeTested }: Facts): Check {
  const say = (level: Level, text: string, step?: string): Check => ({ id: 'claude', title: t('diagnosis.claude.title'), level, text, step });
  if (!c.found) return say('unknown', t('diagnosis.claude.notFound'), t('diagnosis.claude.tryTerminal'));
  if (!c.version) return say('unknown', t('diagnosis.claude.noVersion', { path: c.path ?? '' }), t('diagnosis.claude.runVersion'));
  if (c.versionTested === 'yes') return say('ok', t('diagnosis.claude.ok', { v: c.version }));
  const note = claudeTested ? t('version.untested', { tested: claudeTested }) : t('version.untestedNoList');
  return say('unknown', t('diagnosis.claude.installed', { v: c.version, note }), t('diagnosis.claude.carryOn'));
}

function hooksCheck(h: HooksCheck, online: boolean): Check {
  const tool = t(`agents.${h.harness}`);
  const say = (level: Level, text: string, step?: string): Check => ({ id: `${h.harness}Hooks`, title: t('diagnosis.hooks.title', { tool }), level, text, step });
  if (h.status === 'unreadable') {
    return say('problem', t('diagnosis.hooks.unreadable', { file: h.file }), t('diagnosis.hooks.fixFile', { reason: h.reason ?? '' }));
  }
  if (!h.missingProgram) {
    if (h.status === 'installed') return say('ok', t('diagnosis.hooks.ok'));
    if (h.status === 'untrusted') return say('problem', t('diagnosis.hooks.untrusted'), t('diagnosis.hooks.approve'));
  }
  const text = h.missingProgram
    ? t('diagnosis.hooks.program', { program: h.missingProgram })
    : t(`diagnosis.hooks.${h.status}`, { file: h.file, tool, events: (h.missing ?? []).join(', ') });
  if (!h.repairable) return say('problem', text, t('diagnosis.hooks.cantRepair', { reason: h.reason ?? '' }));
  if (!online) return say('problem', text, t('diagnosis.hooks.needsService'));
  return { ...say('problem', text, t('diagnosis.hooks.canRepair')), repair: h.harness };
}

/** The whole, for the closed line: a problem weighs more than what can't be told. */
export function summaryOf(checks: Check[]): { level: Level; text: string } {
  const problems = checks.filter((c) => c.level === 'problem').length;
  const level = problems ? 'problem' : checks.some((c) => c.level === 'unknown') ? 'unknown' : 'ok';
  return { level, text: t(`diagnosis.summary.${level}`, { n: problems }) };
}

/** What the last repair, or the attempt to prepare it, came to. */
export type Outcome =
  | { kind: 'repaired' | 'unconfirmed'; change: HooksChange }
  | { kind: 'failed' | 'previewFailed'; error: string }
  | { kind: 'already' | 'changedMeanwhile' };

export class Diagnosis {
  findings = $state.raw<Findings | null>(null);
  busy = $state<'check' | 'preview' | 'repair' | null>(null);
  /** What a repair would change, shown and waiting for the person's yes. */
  proposal = $state.raw<HooksChange | null>(null);
  outcome = $state.raw<Outcome | null>(null);

  constructor(private store: DeskStore) {}

  get checks(): Check[] {
    if (!this.findings) return [];
    const silent = this.store.tree?.sessions.filter((s) => s.harness === 'claude' && s.tracking === 'seen' && !s.ended).length ?? 0;
    return checksOf(this.findings, { sidecar: this.store.sidecar, silent });
  }

  /** Looks at everything again. What an earlier repair said is over. */
  check(): Promise<void> {
    return this.#run('check', async () => {
      this.outcome = this.proposal = null;
      await this.#look();
    });
  }

  /** Asks what the repair would change: writes nothing. */
  preview(tool: Harness): Promise<void> {
    return this.#run('preview', async () => {
      this.outcome = this.proposal = null;
      try {
        this.#propose(await this.store.transport.installHooks(tool, true));
      } catch (e) {
        this.outcome = { kind: 'previewFailed', error: message(e) };
      }
      if (!this.proposal) await this.#look();
    });
  }

  cancel(): void {
    if (!this.busy) this.proposal = null;
  }

  /** The person said yes to the proposal on screen, and only to that: a file that changed since asks again. */
  repair(): Promise<void> {
    const seen = this.proposal;
    if (!seen) return Promise.resolve();
    return this.#run('repair', async () => {
      this.outcome = null;
      const { transport } = this.store;
      let change: HooksChange | null = null;
      try {
        const now = await transport.installHooks(seen.tool, true);
        if (now.file !== seen.file || now.diff !== seen.diff || !now.changed) {
          this.#propose(now);
          if (this.proposal) this.outcome = { kind: 'changedMeanwhile' };
        } else {
          change = await transport.installHooks(seen.tool, false);
          this.proposal = null;
        }
      } catch (e) {
        this.proposal = null;
        this.outcome = { kind: 'failed', error: message(e) };
      }
      if (this.proposal) return;
      await this.#look();
      if (change) {
        const fine = this.checks.find((c) => c.id === `${seen.tool}Hooks`)?.level === 'ok';
        this.outcome = { kind: fine ? 'repaired' : 'unconfirmed', change };
      }
    });
  }

  #propose(change: HooksChange): void {
    this.proposal = change.changed ? change : null;
    if (!change.changed) this.outcome = { kind: 'already' };
  }

  /** One thing at a time: a second click while one runs does nothing. */
  async #run(what: 'check' | 'preview' | 'repair', fn: () => Promise<void>): Promise<void> {
    if (this.busy) return;
    this.busy = what;
    try {
      await fn();
    } finally {
      this.busy = null;
    }
  }

  async #look(): Promise<void> {
    const { transport } = this.store;
    try {
      this.findings = { service: { state: 'ok' }, facts: await transport.diagnosis() };
      return;
    } catch (e) {
      const status = (e as { status?: number }).status ?? 0;
      const service: Service = !status ? { state: 'unreachable' } : status === 404 || status === 405 ? { state: 'old' } : { state: 'error', error: message(e) };
      // The service can't tell: the app's own agentctl reads the same files.
      const facts = (await transport.localDiagnosis?.().catch(() => null)) ?? null;
      this.findings = { service, facts };
    }
  }
}
