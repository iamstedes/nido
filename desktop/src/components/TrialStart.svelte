<script lang="ts">
  import { tick } from 'svelte';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { STEPS } from '$lib/desk/trial';
  import { t } from '$lib/i18n';

  // The only way into the trial: the person asks for it, here.
  let { store }: { store: DeskStore } = $props();
  const trial = $derived(store.trial);
  const at = $derived(trial.step ? STEPS.indexOf(trial.step) + 1 : 0);

  async function go(over = false) {
    store.selected = null;
    void trial.start(over);
    // The guide takes the focus before this button goes away with the settings (see Trial.svelte).
    await tick();
    document.querySelector<HTMLElement>('section[data-guide]')?.focus();
    store.settingsOpen = false;
  }
</script>

<section class="trial" aria-label={t('trial.title')}>
  <p>{t('trial.intro')}</p>
  <div>
    <button type="button" onclick={() => go()}>{!trial.started ? t('trial.start') : at ? t('trial.resume', { i: at, n: STEPS.length }) : t('trial.openReport')}</button>
    {#if trial.started}<button type="button" class="ghost" onclick={() => go(true)}>{t('trial.over')}</button>{/if}
  </div>
</section>

<style>
  .trial { display: flex; flex-direction: column; gap: 6px; }
  p { margin: 0; font: 12px/1.4 var(--f-ui); color: var(--soft); }
  div { display: flex; flex-wrap: wrap; gap: 6px; }
  button { font: 600 12px/1 var(--f-ui); padding: 7px 10px; border: 1px solid var(--rule); border-radius: 6px; background: transparent; color: var(--ink); cursor: pointer; }
  button:hover { background: var(--raised); }
  button:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .ghost { border-color: transparent; color: var(--soft); }
</style>
