<script lang="ts">
  import { untrack } from 'svelte';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { maskHookToken } from '$lib/desk/derive';
  import { Diagnosis, summaryOf } from '$lib/desk/diagnosis.svelte';
  import { t } from '$lib/i18n';
  import Section from './Section.svelte';

  // Opening the line checks, and changes nothing. The repair is two steps, as in the first run: the
  // lines first, then the confirmation.
  let { store }: { store: DeskStore } = $props();
  const d = untrack(() => new Diagnosis(store));

  const checks = $derived(d.checks);
  const summary = $derived(d.findings ? summaryOf(checks) : null);

  /** What a click brought in takes the focus, since the button that was pressed goes away. */
  const focusIt = (el: HTMLElement) => el.focus();
</script>

<Section name="diagnosis" title={t('diagnosis.title')} now={summary?.text ?? ''} onopen={() => d.check()}>
  <div class="diagnosis" aria-busy={!!d.busy}>
    <!-- When the fake service is down, the app's own agentctl reads the real files. -->
    {#if store.trial.demo && d.findings?.service.state === 'ok'}<p class="soft">{t('diagnosis.demo')}</p>{/if}
    {#if d.outcome}
      {@const o = d.outcome}
      {#key o}
        <div class="outcome" class:bad={o.kind === 'failed' || o.kind === 'previewFailed'} data-outcome={o.kind} role="status" tabindex="-1" {@attach focusIt}>
          <p>{t(`diagnosis.${o.kind}`, 'error' in o ? { error: o.error } : {})}</p>
          {#if 'change' in o}
            {#if o.change.backup}<p class="soft">{t('welcome.backup', { backup: o.change.backup })}</p>{/if}
            <p class="soft">{t('welcome.restartSessions')}</p>
          {/if}
        </div>
      {/key}
    {/if}
    {#if checks.length}
      <ul>
        {#each checks as c (c.id)}
          <li data-check={c.id} data-level={c.level}>
            <h4>{c.title}<span class="level {c.level}">{t(`diagnosis.level.${c.level}`)}</span></h4>
            <p>{c.text}</p>
            {#if c.step}<p class="soft">{c.step}</p>{/if}
            {#if c.repair}
              {@const tool = c.repair}
              {#if d.proposal?.tool === tool}
                <div class="proposal" role="group" aria-label={t('diagnosis.repair')} tabindex="-1" {@attach focusIt}>
                  <p>{t('diagnosis.willChange', { file: d.proposal.file })}</p>
                  {#if d.proposal.diff}<pre>{maskHookToken(d.proposal.diff)}</pre>{/if}
                  <div class="actions">
                    <button class="primary" disabled={!!d.busy} onclick={() => d.repair()}>{d.busy === 'repair' ? t('diagnosis.repairing') : t('diagnosis.repair')}</button>
                    <button disabled={!!d.busy} onclick={() => d.cancel()}>{t('welcome.later')}</button>
                  </div>
                </div>
              {:else}
                <div class="actions"><button disabled={!!d.busy} onclick={() => d.preview(tool)}>{t('welcome.preview')}</button></div>
              {/if}
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
    <div class="actions"><button disabled={!!d.busy} onclick={() => d.check()}>{d.busy === 'check' ? t('diagnosis.checking') : t('diagnosis.again')}</button></div>
  </div>
</Section>

<style>
  .diagnosis { display: flex; flex-direction: column; gap: 10px; }
  ul { margin: 0; padding: 0; list-style: none; display: flex; flex-direction: column; }
  li { display: flex; flex-direction: column; gap: 5px; padding: 9px 0; border-top: 1px solid var(--rule); }
  h4 { margin: 0; display: flex; align-items: baseline; gap: 10px; font: 600 12px/1.3 var(--f-ui); color: var(--ink); }
  p { margin: 0; font: 12px/1.4 var(--f-ui); color: var(--text); overflow-wrap: anywhere; }
  .soft { color: var(--soft); }
  .level { margin-left: auto; flex: none; }
  .level.ok, .level.unknown { color: var(--soft); }
  .level.problem { color: var(--orange); }
  .outcome, .proposal { display: flex; flex-direction: column; gap: 6px; }
  .outcome { padding: 8px 10px; border: 1px solid var(--edge); border-radius: 6px; }
  .outcome.bad p { color: var(--err); }
  .outcome:focus-visible, .proposal:focus-visible, button:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  pre { margin: 0; padding: 6px 8px; max-height: 160px; overflow: auto; background: var(--term); border: 1px solid var(--rule); font: 11px/1.4 var(--f-mono); color: var(--ink); white-space: pre-wrap; overflow-wrap: anywhere; }
  .actions { display: flex; gap: 8px; flex-wrap: wrap; }
  button { font: 600 12px/1 var(--f-ui); padding: 7px 12px; border: 1px solid var(--edge); border-radius: 6px; background: transparent; color: var(--ink); cursor: pointer; }
  button:hover:not(:disabled) { background: var(--raised); }
  button.primary { background: var(--main); border-color: var(--main); color: var(--on-main); }
  button.primary:hover:not(:disabled) { background: var(--main-hover); }
  button:disabled { opacity: .5; cursor: default; }
</style>
