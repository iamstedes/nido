<script lang="ts">
  import type { Harness } from '$contract/desk-api';
  import type { HooksChange } from '$lib/desk/transport';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { maskHookToken, type FirstRunStep } from '$lib/desk/derive';
  import { t } from '$lib/i18n';

  // `bare`: inside the pill, which is already the card's frame.
  let { store, step, bare = false, starting = false }: { store: DeskStore; step: FirstRunStep; bare?: boolean; starting?: boolean } = $props();

  // Once the hooks are in, the card closes by itself: long enough to read what was written.
  const DONE_MS = 10_000;
  const finished = $derived(store.firstRunFinished);
  $effect(() => {
    if (!finished) return;
    const id = setTimeout(() => store.dismissFirstRun(), DONE_MS);
    return () => clearTimeout(id);
  });

  // Per tool: what a dry run said, what the install did, what failed. The daemon decides
  // what changes; this only shows it and asks. Nothing is written before «Installa».
  type Row = { busy: boolean; preview?: HooksChange; error?: string };
  let rows = $state<Partial<Record<Harness, Row>>>({});
  let note = $state('');
  let asked = $state(false);
  const busy = $derived(asked || starting);

  const name = (h: Harness) => t(`agents.${h}`);
  const errText = (e: unknown) => String((e as Error)?.message ?? e);

  async function preview(h: Harness) {
    rows[h] = { busy: true };
    try {
      rows[h] = { busy: false, preview: await store.transport.installHooks(h, true) };
    } catch (e) {
      rows[h] = { busy: false, error: errText(e) };
    }
  }

  async function install(h: Harness) {
    const keep = rows[h]?.preview;
    rows[h] = { busy: true, preview: keep };
    try {
      await store.installHooks(h); // the result is the store's: it outlives this step
      rows[h] = { busy: false };
    } catch (e) {
      rows[h] = { busy: false, preview: keep, error: errText(e) };
    }
  }

  async function switchTo(mode: 'serve' | 'mock') {
    asked = true;
    note = '';
    try {
      if (mode === 'serve') await store.useRealAgents();
      else await store.useDemo();
    } catch (e) {
      note = t('welcome.error', { error: errText(e) });
    } finally {
      asked = false;
    }
  }

  const allDone = $derived(step.kind === 'hooks' && step.tools.every((h) => store.hooksResults[h]));
  // In the pill, with one tool, everything to press is on one row.
  const oneRow = $derived(bare && step.kind === 'hooks' && step.tools.length === 1);
</script>

<section class="welcome" class:bare aria-label={t('welcome.label')} data-step={step.kind}>
  {#if step.kind === 'demo'}
    <h3>{t('welcome.demoTitle')}</h3>
    <p>{t('welcome.demoBody')}</p>
    <div class="actions">
      {#if store.settings}
        <button class="primary" disabled={busy} onclick={() => switchTo('serve')}>{busy ? t('welcome.switching') : t('welcome.useReal')}</button>
      {/if}
      <button disabled={busy} onclick={() => store.dismissFirstRun()}>{t('welcome.stayDemo')}</button>
    </div>
  {:else if step.kind === 'noAgents'}
    <h3>{t('welcome.noAgentsTitle')}</h3>
    <p>{t('welcome.noAgentsBody')}</p>
    <div class="actions">
      {#if store.settings}
        <button class="primary" disabled={busy} onclick={() => switchTo('mock')}>{t('welcome.seeDemo')}</button>
      {/if}
      <button disabled={busy} onclick={() => store.dismissFirstRun()}>{t('welcome.later')}</button>
    </div>
  {:else}
    <h3>{t('welcome.hooksTitle')}</h3>
    {#if !allDone}<p>{t('welcome.hooksBody')}</p>{/if}
    {#if store.hooksToUpdate.includes('claude')}<p>{t('welcome.hooksUpdate')}</p>{/if}
    {#each step.tools as h (h)}
      {@const row = rows[h]}
      {@const done = store.hooksResults[h]}
      <div class="tool" data-tool={h}>
        <strong>{name(h)}</strong>
        {#if done}
          <p class="ok" role="status">
            {done.changed ? t('welcome.installed', { file: done.file }) : t('welcome.nothingToDo')}
            {#if done.backup}{t('welcome.backup', { backup: done.backup })}{/if}
          </p>
          {#if done.note}<p class="soft">{done.note}</p>{/if}
          {#if done.changed}<p class="soft">{t('welcome.restartSessions')}</p>{/if}
        {:else}
          {#if row?.preview}
            {#if row.preview.changed}
              <p class="soft">{t('welcome.willChange', { file: row.preview.file })}</p>
              {#if row.preview.diff}
                <details>
                  <summary>{t('welcome.showLines')}</summary>
                  <pre>{maskHookToken(row.preview.diff)}</pre>
                </details>
              {/if}
              {#if row.preview.note}<p class="soft">{row.preview.note}</p>{/if}
            {:else}
              <p class="soft">{t('welcome.nothingToDo')}</p>
            {/if}
          {/if}
          {#if row?.error}<p class="err" role="alert">{t('welcome.error', { error: row.error })}</p>{/if}
          <div class="actions">
            {#if !bare || !row?.preview?.changed}
              <button class:primary={bare} disabled={row?.busy} onclick={() => preview(h)}>{t('welcome.preview')}</button>
            {/if}
            <!-- The consent is two steps: the change is shown first, then confirmed. -->
            {#if row?.preview?.changed}
              <button class="primary" disabled={row.busy} onclick={() => install(h)}>{t('welcome.install', { tool: name(h) })}</button>
            {/if}
            {#if oneRow}{@render leave()}{/if}
          </div>
        {/if}
      </div>
    {/each}
    {#if !bare && store.tour.dictation}<p class="soft">{t('welcome.micOptional')}</p>{/if}
    {#if !oneRow || allDone}<div class="actions">{@render leave()}</div>{/if}
  {/if}
  {#if note}<p class="err" role="alert">{note}</p>{/if}
</section>

{#snippet leave()}
  <button onclick={() => store.dismissFirstRun()}>{allDone ? t('welcome.close') : t('welcome.later')}</button>
{/snippet}

<style>
  .welcome { padding: 10px 12px; background: color-mix(in srgb, var(--orange) 10%, transparent); border: 1px solid var(--orange); border-radius: 6px; display: flex; flex-direction: column; gap: 8px; }
  h3 { margin: 0; font: 600 13px/1.2 var(--f-ui); color: var(--ink); }
  p { margin: 0; font: 12px/1.4 var(--f-ui); color: var(--text); }
  .soft { color: var(--soft); }
  .ok { color: var(--ok); }
  .err { color: var(--err); overflow-wrap: anywhere; }
  .tool { display: flex; flex-direction: column; gap: 6px; padding: 6px 0; border-top: 1px solid var(--rule); }
  .tool strong { font: 600 12px/1 var(--f-ui); color: var(--ink); }
  details { font: 12px/1.4 var(--f-ui); color: var(--soft); }
  summary { cursor: pointer; }
  pre { margin: 0; padding: 6px 8px; max-height: 140px; overflow: auto; background: var(--term); border: 1px solid var(--rule); font: 11px/1.4 var(--f-mono); color: var(--ink); white-space: pre-wrap; overflow-wrap: anywhere; }
  .actions { display: flex; gap: 8px; flex-wrap: wrap; }
  button { font: 600 12px/1 var(--f-ui); padding: 7px 12px; border: 1px solid var(--edge); border-radius: 4px; background: var(--raised); color: var(--ink); cursor: pointer; }
  button.primary { border-color: var(--orange); }
  button:disabled { opacity: .5; cursor: default; }
  /* In the pill: no box of its own, and the same buttons as Approve and Deny (PermissionActions). */
  .bare { padding: 0; background: none; border: 0; }
  .bare p, .bare details { font-size: 13px; }
  .bare .actions { margin-top: 4px; }
  .bare button { min-height: 36px; padding: 0 15px; border-radius: 999px; background: transparent; font-size: 13px; transition: background-color 150ms ease-out, transform 150ms ease-out; }
  .bare button:hover:not(:disabled) { background: var(--raised); }
  .bare button.primary { background: var(--main); border-color: var(--main); color: var(--on-main); }
  .bare button.primary:hover:not(:disabled) { background: var(--main-hover); }
  .bare button:active:not(:disabled) { transform: scale(.96); }
  .bare :is(button, summary):focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  @media (prefers-reduced-motion: reduce) {
    .bare button { transition: none; }
    .bare button:active:not(:disabled) { transform: none; }
  }
</style>
