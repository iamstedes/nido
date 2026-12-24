<script lang="ts">
  import type { SessionTree } from '$contract/desk-api';
  import { dress, lookOf } from '$lib/pixel/flock.svelte';
  import { parent, SPECIES, TONES } from '$lib/pixel/species';
  import { t } from '$lib/i18n';
  import BirdStill from './BirdStill.svelte';

  // The bird and the plumage of a session's project. A choice shows at once, everywhere.
  let { session, ondone }: { session: SessionTree; ondone: () => void } = $props();
  const look = $derived(lookOf(session));

  // It was opened from the menu, which is gone: the focus goes on what is chosen now.
  const land = (el: HTMLElement) => el.querySelector<HTMLInputElement>('input:checked')?.focus();
</script>

{#if look}
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions: Esc closes the choice, not the pill -->
  <section class="picker" aria-label={t('birds.title', { project: session.folder })} use:land
    onkeydown={(e) => { if (e.key === 'Escape') { e.stopPropagation(); ondone(); } }}>
    <h3>{t('birds.title', { project: session.folder })}</h3>
    <fieldset>
      <legend>{t('birds.kinds')}</legend>
      {#each SPECIES as kind (kind)}
        <label>
          <input type="radio" name="bird-kind" value={kind} checked={look.kind === kind} onchange={() => dress(session, { kind, tone: look.tone })} />
          <BirdStill bird={parent({ kind, tone: look.tone })} />
          <span>{t(`birds.kind.${kind}`)}</span>
        </label>
      {/each}
    </fieldset>
    <fieldset>
      <legend>{t('birds.tones')}</legend>
      {#each TONES as tone (tone)}
        <label>
          <input type="radio" name="bird-tone" value={tone} checked={look.tone === tone} onchange={() => dress(session, { kind: look.kind, tone })} />
          <BirdStill bird={parent({ kind: look.kind, tone })} />
          <span>{t(`birds.tone.${tone}`)}</span>
        </label>
      {/each}
    </fieldset>
    <p>{t('birds.all')}</p>
    <button type="button" onclick={ondone}>{t('birds.done')}</button>
  </section>
{/if}

<style>
  .picker { display: flex; flex-direction: column; gap: 12px; padding: 12px 0; border-block: 1px solid var(--line); }
  h3 { margin: 0; font: 600 13px/1.3 var(--f-ui); color: var(--ink); overflow-wrap: anywhere; }
  fieldset { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 4px; margin: 0; padding: 0; border: 0; }
  legend { padding: 0 0 6px; font: 12px/1.3 var(--f-ui); color: var(--soft); }
  label { position: relative; display: flex; flex-direction: column; align-items: center; gap: 4px; padding: 6px 2px; border: 1px solid transparent; border-radius: 8px; font: 12px/1.3 var(--f-ui); color: var(--text); text-align: center; cursor: pointer; }
  label:hover { background: var(--hover); }
  label:has(:checked) { border-color: var(--ink); color: var(--ink); font-weight: 600; }
  label:has(:focus-visible) { outline: 2px solid var(--focus); outline-offset: 2px; }
  input { position: absolute; opacity: 0; pointer-events: none; }
  p { margin: 0; font: 12px/1.4 var(--f-ui); color: var(--soft); }
  button { align-self: flex-start; font: 600 12px/1 var(--f-ui); padding: 7px 12px; border: 1px solid var(--rule); border-radius: 6px; background: transparent; color: var(--ink); cursor: pointer; }
  button:hover { background: var(--raised); }
  button:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
</style>
