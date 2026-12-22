<script lang="ts">
  import type { DeskStore } from '$lib/desk/store.svelte';
  import type { QueuedMessage } from '$lib/desk/queued';
  import { t } from '$lib/i18n';

  // A message that waits for the end of its session's turn, or one that came back with why.
  // `here`: inside its session's own panel, which already names it.
  let { store, msg, here = false }: { store: DeskStore; msg: QueuedMessage; here?: boolean } = $props();
  const back = $derived(msg.status === 'returned');
  const going = $derived(msg.status === 'sending');
</script>

<div class="queued" class:back data-queued={msg.status}>
  <p class="what" role="status">
    {#if back}{t('queued.returned', { target: msg.target })} {t(`queued.reason.${msg.reason}`, { error: msg.error ?? '' })}
    {:else if going}{t('queued.sending', { target: msg.target })}
    {:else}{here ? t('queued.waitingHere') : t('queued.waiting', { target: msg.target })}{/if}
  </p>
  <q>{msg.text}</q>
  {#if !going}
    <div class="row">
      <button type="button" disabled={!store.canEditQueued} title={store.canEditQueued ? undefined : t('queued.editBusy')} onclick={() => store.editQueued(msg.id)}>{t('queued.edit')}</button>
      <button type="button" onclick={() => store.dropQueued(msg.id)}>{t(back ? 'queued.discard' : 'queued.cancel')}</button>
      {#if !back}<span class="mem">{t('queued.memory')}</span>{/if}
    </div>
  {/if}
</div>

<style>
  .queued { display: flex; flex-direction: column; gap: 6px; padding: 8px 10px; border: 1px dashed var(--edge); }
  .back { border-style: solid; border-color: var(--err); }
  .what { margin: 0; font: 11px/1.35 var(--f-mono); color: var(--soft); overflow-wrap: anywhere; }
  .back .what { color: var(--err); }
  q { font: 12px/1.35 var(--f-ui); color: var(--ink); overflow-wrap: anywhere; max-height: 5.4em; overflow-y: auto; white-space: pre-wrap; }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
  .mem { font: 11px/1.3 var(--f-mono); color: var(--soft); }
  button { font: 600 12px/1 var(--f-ui); padding: 7px 10px; border: 1px solid var(--rule); border-radius: 6px; background: transparent; color: var(--ink); cursor: pointer; transition: background-color 150ms ease-out; }
  button:hover:not(:disabled) { background: var(--raised); }
  button:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  button:disabled { opacity: .5; cursor: default; }
  @media (prefers-reduced-motion: reduce) { button { transition: none; } }
</style>
