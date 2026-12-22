<script lang="ts">
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { STEPS } from '$lib/desk/trial';
  import { ASKS, PROBLEMS, WINDOWS } from '$lib/desk/trial.svelte';
  import { t } from '$lib/i18n';

  /** `small`: another panel is open. One line then, always as tall: nothing moves under the pointer. */
  let { store, small, onback }: { store: DeskStore; small: boolean; onback: () => void } = $props();
  const trial = $derived(store.trial);
  const step = $derived(trial.step);
  const at = $derived(step ? STEPS.indexOf(step) + 1 : 0);
  const ask = $derived(trial.ask);

  let problem = $state(false);
  let copied = $state<boolean | null>(null);
  // Another step, another question or another daemon: back to its first view.
  $effect(() => {
    void step;
    void ask;
    void trial.demo;
    problem = false;
    copied = null;
  });

  // The button just used often goes away with its step. Its focus stays in the guide: with the
  // focus nowhere the pill would close on who uses the keyboard. Before the page changes, so it is never lost.
  let section = $state<HTMLElement>();
  $effect.pre(() => {
    void step;
    void ask;
    void problem;
    void small;
    const at = document.activeElement;
    if (section && at !== section && section.contains(at) && !at?.closest('header')) section.focus();
  });

  const hooksOff = $derived(!!store.tree && store.tree.server.hooksClaude !== 'installed');
  const surface = $derived(trial.ask === 'yours' ? trial.foundSurface : 'unknown');
  async function copy() {
    copied = await store.copyText(trial.report);
  }
</script>

<section class="trial" class:small bind:this={section} data-guide tabindex="-1" aria-label={t('trial.title')} data-trial={small ? undefined : step ?? 'report'}>
{#if small}
    <p role="status">{step ? t('trial.position', { i: at, n: STEPS.length }) : t('trial.title')} · {ask ? t('trial.waitsYou') : step ? t(`trial.step.${step}.title`) : t('trial.report.ready')}</p>
    <button type="button" class:primary={!!ask} onclick={onback}>{ask ? t('trial.reply') : t('trial.back')}</button>
{:else}
    <header>
      <span class="pos">{t('trial.title')}{#if step}{' · '}{t('trial.position', { i: at, n: STEPS.length })}{/if}</span>
      <button type="button" class="ghost" title={t('trial.exitHint')} onclick={() => trial.exit()}>{t('trial.exit')}</button>
    </header>
    {#if step}
      {#if trial.demo}<p class="warn">{t('trial.demo')}</p>{/if}
      {#if ask}
        <h2 role="status">{t(`trial.ask.${ask}`, { name: trial.found, surface: t(`trial.surface.${surface}`) })}</h2>
        <div class="choices">
          {#each ASKS[ask] as c (c)}<button type="button" onclick={() => trial.answer(c)}>{t(`trial.choice.${c}`)}</button>{/each}
        </div>
      {:else if problem}
        <h2>{t('trial.problem.title')}</h2>
        <div class="choices">
          {#each PROBLEMS[step] as p (p)}<button type="button" onclick={() => trial.problem(p)}>{t(`trial.problem.${p}`)}</button>{/each}
          <button type="button" class="ghost" onclick={() => (problem = false)}>{t('trial.problem.cancel')}</button>
        </div>
      {:else}
        <h2>{t(`trial.step.${step}.title`)}</h2>
        <p>{t(`trial.step.${step}.how`)}</p>
        {#if hooksOff}<p class="warn">{t('trial.noHooks')}</p>{/if}
        {#if step === 'focus'}
          <div class="choices">
            {#each WINDOWS as w (w)}<button type="button" onclick={() => trial.window(w)}>{t(`trial.choice.${w}`)}</button>{/each}
          </div>
        {:else}
          <p class="live" role="status">{trial.note ? t(`trial.note.${trial.note}`) : t(`trial.step.${step}.wait`)}</p>
        {/if}
        <div class="foot">
          {#if step !== 'focus'}<button type="button" onclick={() => (problem = true)}>{t('trial.broken')}</button>{/if}
          <button type="button" class="ghost" data-once onclick={() => trial.skip()}>{t('trial.skip')}</button>
        </div>
      {/if}
    {:else}
      <h2>{t('trial.report.ready')}</h2>
      <p>{t('trial.report.privacy')}</p>
      <div class="foot">
        <button type="button" class="primary" onclick={copy}>{t('trial.report.copy')}</button>
        <label>{t('trial.redo')}
          <select value="" onchange={(e) => { const s = STEPS.find((x) => x === e.currentTarget.value); if (s) trial.redo(s); }}>
            <option value="" disabled>{t('trial.redoPick')}</option>
            {#each STEPS as s, i (s)}<option value={s}>{i + 1}. {t(`trial.step.${s}.title`)}</option>{/each}
          </select>
        </label>
      </div>
      {#if copied !== null}<p class="live" role="status">{copied ? t('trial.report.copied') : t('trial.report.copyFailed')}</p>{/if}
      <pre>{trial.report}</pre>
    {/if}
{/if}
</section>

<style>
  .trial { flex: 0 1 auto; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 8px; padding: 10px 12px 12px; border-bottom: 1px solid var(--rule); background: var(--ground); }
  .trial > * { flex: none; }
  .trial:focus { outline: none; }
  .trial:focus-visible { outline: 1px solid var(--rule); outline-offset: -3px; }
  .small { flex: none; flex-direction: row; align-items: center; height: 40px; box-sizing: border-box; padding: 0 12px; }
  .small p { flex: 1; min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  header { display: flex; align-items: center; justify-content: space-between; }
  .pos { font: 700 11px/1 var(--f-mono); color: var(--soft); font-variant-numeric: tabular-nums; }
  h2 { margin: 0; font: 600 15px/1.35 var(--f-ui); color: var(--ink); overflow-wrap: anywhere; }
  p { margin: 0; font: 12px/1.45 var(--f-ui); color: var(--text); }
  .live { color: var(--soft); }
  .warn { color: var(--orange); }
  .choices { display: flex; flex-direction: column; gap: 6px; }
  .choices button { text-align: left; padding: 9px 10px; line-height: 1.3; }
  .foot { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
  button { flex: none; font: 600 12px/1 var(--f-ui); padding: 7px 10px; border: 1px solid var(--rule); border-radius: 6px; background: transparent; color: var(--ink); cursor: pointer; }
  button:hover { background: var(--raised); }
  button:focus-visible, select:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .ghost { border-color: transparent; color: var(--soft); }
  .primary { background: var(--main); border-color: var(--main); color: var(--on-main); }
  .primary:hover { background: var(--main-hover); }
  pre { flex: 0 1 auto; margin: 0; padding: 10px; border-radius: 6px; background: var(--term); color: var(--text); font: 12px/1.45 var(--f-mono); white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; -webkit-user-select: text; }
  label { display: flex; align-items: center; gap: 6px; margin-left: auto; font: 12px/1 var(--f-ui); color: var(--soft); }
  select { max-width: 130px; font: 12px/1 var(--f-ui); padding: 6px; background: transparent; border: 1px solid var(--rule); border-radius: 6px; color: var(--ink); }
</style>
