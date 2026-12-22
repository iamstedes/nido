<script lang="ts">
  import type { DeskStore } from '$lib/desk/store.svelte';
  import type { ReadyHandoff } from '$lib/desk/handoffs.svelte';
  import { timeOfDay } from '$lib/desk/derive';
  import { t } from '$lib/i18n';
  import HandoffPicker from './HandoffPicker.svelte';

  // The handoffs that wait for the person, over whatever panel is open.
  let { store }: { store: DeskStore } = $props();
  const handoffs = $derived(store.handoffs);
  const kind = (h: ReadyHandoff) =>
    h.said.preview ? t('handoff.preview') : h.said.at ? t('handoff.answerAt', { time: timeOfDay(h.said.at) }) : t('handoff.answer');
</script>

{#if handoffs.count || handoffs.armed.length}
  <section class="tray" aria-label={t('handoff.title')}>
    <div role="status">
      {#each handoffs.notes as note (note.id)}
        <div class="row">
          <p>{note.text}</p>
          <div class="btns">
            <button type="button" onclick={() => handoffs.dropNote(note.id)}>{t('handoff.closeNote')}</button>
          </div>
        </div>
      {/each}
      {#each handoffs.ready as h (h.id)}
        {@const block = handoffs.blockOf(h)}
        <div class="row" data-handoff-ready={h.id}>
          <strong>{t('handoff.ready')}</strong>
          <p class="who">{t('handoff.from', { source: h.from.label })} · {kind(h)}</p>
          <p class="who">{t('handoff.to', { target: handoffs.nameOf(h) })}</p>
          {#if h.older}<p>{t('handoff.older')}</p>{/if}
          {#if block === 'gone'}
            <HandoffPicker {handoffs} fromSession={h.from.sessionKey} label={t('handoff.gone')} pick={(to) => handoffs.redirect(h.id, to)} />
          {:else if block === 'draftHere'}<p>{t('handoff.draftHere')}</p>
          {:else if block}<p>{store.draft?.target ? t('handoff.draftElsewhere', { target: store.draft.target }) : t('handoff.draftUnassigned')}</p>{/if}
          <div class="btns">
            {#if block === 'draftHere'}
              <button type="button" disabled={store.sending} onclick={() => handoffs.open(h.id, true)}>{t('handoff.append')}</button>
            {:else if !block}
              <button type="button" disabled={store.sending} onclick={() => handoffs.open(h.id)}>{t('handoff.open')}</button>
            {/if}
            <button type="button" onclick={() => handoffs.discard(h.id)}>{t('handoff.discard')}</button>
          </div>
        </div>
      {/each}
    </div>
    {#each handoffs.armed as a (a.id)}
      <div class="row armed">
        <p class="who">{t('handoff.armed', { source: a.from.label, target: handoffs.nameOf(a) })}</p>
        <button type="button" onclick={() => handoffs.disarm(a.id)}>{t('handoff.disarm')}</button>
      </div>
    {/each}
  </section>
{/if}

<style>
  .tray { flex: 0 1 auto; max-height: 45%; overflow-y: auto; border-bottom: 1px solid var(--rule); }
  .row { display: flex; flex-direction: column; gap: 4px; padding: 8px 12px; }
  .armed { flex-direction: row; align-items: center; }
  .armed p { flex: 1; min-width: 0; }
  .row + .row, div + .armed { border-top: 1px solid var(--line); }
  strong { font: 600 12px/1.3 var(--f-ui); color: var(--ink); }
  p { margin: 0; font: 12px/1.35 var(--f-ui); color: var(--text); overflow-wrap: anywhere; }
  .who { font: 11px/1.3 var(--f-mono); color: var(--soft); }
  .btns { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 2px; }
  button { font: 600 12px/1 var(--f-ui); padding: 7px 10px; border: 1px solid var(--rule); border-radius: 6px; background: transparent; color: var(--ink); cursor: pointer; }
  button:hover:not(:disabled) { background: var(--raised); }
  button:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  button:disabled { opacity: .5; cursor: default; }
</style>
