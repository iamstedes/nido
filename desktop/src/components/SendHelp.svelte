<script lang="ts">
  import type { SessionTree } from '$contract/desk-api';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { sendHelp } from '$lib/desk/derive';
  import { t } from '$lib/i18n';

  // Why «Invia» can't reach this session, next to the button, and what to do about it.
  let { store, session }: { store: DeskStore; session: SessionTree } = $props();
  const help = $derived(sendHelp(store.tree, session));
  let note = $state('');
  $effect(() => {
    void session.key;
    note = '';
  });

  async function copy(command: string) {
    note = (await store.copyText(command)) ? t('sendHelp.copied') : t('sendHelp.copyFailed');
  }
</script>

{#if help}
  <div class="why">
    <p>{t(`sendHelp.${help.key}`)}</p>
    {#if help.resume}
      <code>{help.resume}</code>
      <button type="button" onclick={() => copy(help.resume!)}>{t('sendHelp.copyResume')}</button>
    {/if}
    {#if help.install}
      <p>{t('sendHelp.install')}</p>
      <code>{help.install}</code>
      <button type="button" onclick={() => copy(help.install!)}>{t('sendHelp.copyInstall')}</button>
    {/if}
    {#if note}<p role="status">{note}</p>{/if}
  </div>
{/if}

<style>
  .why { display: flex; flex-direction: column; align-items: flex-start; gap: 6px; }
  p { margin: 0; font: 11px/1.3 var(--f-mono); color: var(--soft); }
  code { align-self: stretch; padding: 6px; background: var(--term); color: var(--text); font: 11px/1.35 var(--f-mono); white-space: pre-wrap; word-break: break-all; }
  button { font: 600 12px/1 var(--f-ui); padding: 7px 10px; border: 1px solid var(--rule); border-radius: 6px; background: transparent; color: var(--ink); cursor: pointer; }
  button:hover { background: var(--raised); }
  button:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
</style>
