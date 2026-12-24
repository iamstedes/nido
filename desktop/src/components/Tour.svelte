<script lang="ts">
  import { onMount, tick, untrack } from 'svelte';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { t } from '$lib/i18n';
  import { showAccelerator } from '$lib/voice/shortcut';

  // `bare`: the offer in the pill's quick panel, like the card of the first start (Welcome.svelte).
  let { store, bare = false }: { store: DeskStore; bare?: boolean } = $props();
  const tour = $derived(store.tour);
  const showing = $derived(tour.showing);
  const step = $derived(tour.step);
  const at = $derived(step ? tour.steps.indexOf(step) : 0);
  const last = $derived(at === tour.steps.length - 1);
  const ready = $derived(store.voiceStatus?.stt === 'ready');

  let section = $state<HTMLElement>();

  // The offer takes the place of the card just answered: the focus was on its button.
  onMount(() => {
    if (untrack(() => showing) === 'offer' && document.activeElement === document.body) section?.focus();
  });

  // A button may go away with its step (the main one and «skip» stay): the focus stays in the tour (as in Trial.svelte).
  $effect.pre(() => {
    void step;
    void showing;
    const on = document.activeElement;
    if (section && on !== section && section.contains(on) && !(showing === 'step' && on?.matches('.keep'))) section.focus();
  });

  // The ring on the real thing: one attribute on the page, so it holds when the list is drawn again.
  $effect(() => {
    if (showing !== 'step' || !step) return;
    const root = document.documentElement;
    root.dataset.tour = step;
    if (step === 'permission') document.querySelector('.list .perm')?.scrollIntoView({ block: 'nearest' });
    return () => delete root.dataset.tour;
  });

  async function start() {
    // The quick panel gives way to the whole one: without a focus meanwhile, the pill would close on who uses the keyboard.
    if (bare) document.querySelector<HTMLElement>('.strip .all')?.focus();
    tour.start();
    await tick();
    document.querySelector<HTMLElement>('section[data-tour-guide]')?.focus();
  }

  /** The focus goes back before the tour goes away: to the pill, or to where the tour can be found again. */
  function end() {
    document.querySelector<HTMLElement>(bare ? '.strip .all' : '[data-tour-at="settings"]')?.focus();
    tour.end();
  }

  /** The dictation line of the settings, open. Nothing starts from here: no microphone, no download. */
  async function setUp() {
    store.show(null);
    store.settingsOpen = true;
    await tick();
    const line = document.querySelector<HTMLDetailsElement>('details[data-section="voice"]');
    if (line) line.open = true;
    line?.querySelector('summary')?.focus();
    tour.end();
  }

  function next() {
    if (step === 'dictation') void setUp();
    else if (last) end();
    else tour.go(1);
  }

  function onkeydown(e: KeyboardEvent) {
    if (e.key !== 'Escape') return;
    e.stopPropagation(); // the pill stays open
    end();
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions: Esc leaves the tour, like its button -->
<section class="tour" class:bare class:line={showing === 'paused'} bind:this={section} data-tour-guide={showing === 'offer' ? undefined : ''} tabindex="-1" aria-label={t('tour.title')} {onkeydown}>
  {#if showing === 'offer'}
    <h2>{t('tour.offerTitle')}</h2>
    <p>{t('tour.offerBody')}</p>
    <div class="foot">
      <button type="button" class="primary" onclick={start}>{t('tour.start')}</button>
      <button type="button" onclick={end}>{t('tour.refuse')}</button>
    </div>
  {:else if showing === 'paused'}
    <p role="status">{t('tour.paused')}</p>
    <button type="button" onclick={end}>{t('tour.exit')}</button>
  {:else if step}
    <header>
      <span class="pos">{t('tour.title')} · {t('tour.position', { i: at + 1, n: tour.steps.length })}</span>
      <button type="button" class="ghost keep" onclick={end}>{t('tour.exit')}</button>
    </header>
    <div class="text" aria-live="polite">
      <h2>{t(`tour.step.${step}.title`)}</h2>
      <p>{t(`tour.step.${step}.body`)}</p>
      {#if step === 'dictation'}
        <p class="soft">{ready ? t('tour.dictationReady', { ptt: showAccelerator(store.voiceStatus?.ptt || store.ptt) }) : t('tour.dictationMissing')}</p>
      {:else if tour.demo}
        <p class="soft">{t('tour.demo')}</p>
      {/if}
    </div>
    <div class="foot">
      <button type="button" class="primary keep" onclick={next}>{step === 'dictation' ? t(ready ? 'tour.voiceSettings' : 'tour.setUp') : last ? t('tour.finish') : t('tour.next')}</button>
      {#if step === 'dictation'}<button type="button" onclick={end}>{t(ready ? 'tour.finish' : 'tour.notNow')}</button>{/if}
      {#if at > 0}<button type="button" class="ghost" onclick={() => tour.go(-1)}>{t('tour.back')}</button>{/if}
    </div>
  {/if}
</section>

<style>
  .tour { flex: none; display: flex; flex-direction: column; gap: 8px; padding: 10px 12px 12px; border-bottom: 1px solid var(--rule); background: var(--ground); }
  .tour:focus { outline: none; }
  .tour:focus-visible { outline: 2px solid var(--focus); outline-offset: -3px; }
  .line { flex-direction: row; align-items: center; }
  .line p { flex: 1; min-width: 0; }
  header { display: flex; align-items: center; justify-content: space-between; }
  .pos { font: 700 11px/1 var(--f-mono); color: var(--soft); font-variant-numeric: tabular-nums; }
  h2 { margin: 0; font: 600 15px/1.35 var(--f-ui); color: var(--ink); }
  p { margin: 0; font: 12px/1.45 var(--f-ui); color: var(--text); }
  .soft { color: var(--soft); }
  /* Always as tall: the buttons stay where they are from one step to the next. */
  .text { display: flex; flex-direction: column; gap: 6px; min-height: 120px; }
  .foot { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
  button { flex: none; font: 600 12px/1 var(--f-ui); padding: 7px 10px; border: 1px solid var(--rule); border-radius: 6px; background: transparent; color: var(--ink); cursor: pointer; }
  button:hover { background: var(--raised); }
  button:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .ghost { border-color: transparent; color: var(--soft); }
  .primary { background: var(--main); border-color: var(--main); color: var(--on-main); }
  .primary:hover { background: var(--main-hover); }
  /* In the pill: the same card as the step before it (Welcome.svelte). */
  .bare { padding: 0; background: none; border: 0; }
  section.bare:focus-visible { outline-offset: 6px; border-radius: 6px; }
  .bare h2 { font: 600 13px/1.2 var(--f-ui); }
  .bare p { font-size: 13px; line-height: 1.4; }
  .bare .foot { gap: 8px; margin-top: 4px; }
  .bare button { min-height: 36px; padding: 0 15px; border-color: var(--edge); border-radius: 999px; font-size: 13px; }
  .bare button.primary { border-color: var(--main); }

  :global(:root[data-tour='waiting'] :is(.strip, [data-tour-at='waiting']):not(:focus-visible)),
  :global(:root[data-tour='permission'] .perm .buttons),
  :global(:root[data-tour='send'] form.send textarea:not(:focus-visible)),
  :global(:root[data-tour='places'] :is([data-tour-at='today'], [data-tour-at='settings']):not(:focus-visible)),
  :global(:root[data-tour='dictation'] [data-ptt]:not(:focus-visible)) {
    outline: 2px dashed var(--ink); outline-offset: 2px; border-radius: 6px;
  }
</style>
