<script lang="ts">
  import { tick } from 'svelte';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { t } from '$lib/i18n';

  // After the first start, the only way into the tour.
  let { store }: { store: DeskStore } = $props();

  async function go() {
    store.selected = null;
    store.tour.start();
    // The tour takes the focus before this button goes away with the settings (as in TrialStart.svelte).
    await tick();
    document.querySelector<HTMLElement>('section[data-tour-guide]')?.focus();
    store.settingsOpen = false;
  }
</script>

<p>{t('tour.offerBody')}</p>
<button type="button" onclick={go}>{t('tour.start')}</button>

<style>
  p { margin: 0; font: 12px/1.4 var(--f-ui); color: var(--soft); }
  button { align-self: flex-start; font: 600 12px/1 var(--f-ui); padding: 7px 10px; border: 1px solid var(--rule); border-radius: 6px; background: transparent; color: var(--ink); cursor: pointer; }
  button:hover { background: var(--raised); }
  button:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
</style>
