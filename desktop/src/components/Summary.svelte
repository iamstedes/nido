<script lang="ts">
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { historyNote, summarize, summarySpeech, SPEECH_MAX, timeOfDay } from '$lib/desk/derive';
  import { mainRows } from '$lib/desk/today';
  import { t } from '$lib/i18n';
  import { features } from '$lib/voice/features';

  // One period for everything below it: what still needs the person, what ended, the main events.
  let { store, onall }: { store: DeskStore; onall: () => void } = $props();

  type Period = 'away' | 'hour' | 'all';
  let chosen = $state<Period | null>(null);
  const period = $derived<Period>(chosen === 'away' && store.awaySince === null ? 'all' : (chosen ?? (store.awaySince !== null ? 'away' : 'all')));
  const sinceMs = $derived.by(() => {
    if (period === 'away' && store.awaySince !== null) return store.serverMs(store.awaySince);
    if (period === 'hour') return store.serverMs() - 3_600_000;
    return null;
  });
  const lastSeq = $derived(store.journal.length ? store.journal[store.journal.length - 1].seq : 0);
  $effect(() => {
    void lastSeq;
    void store.loadSummary(sinceMs);
  });

  const data = $derived(store.summaryData);
  const summary = $derived(data ? summarize(data.events, store.tree) : null);
  const pick = (names: string[]) => names.flatMap((n) => summary?.lines.filter((l) => l.key === `today.summary.${n}`) ?? []);
  // Who waits comes from the tree: it shows also while the events load, or when they can't be read.
  const waiting = $derived(summarize([], store.tree).lines);
  const first = $derived(pick(['errors', 'done']));
  const others = $derived(summary?.lines.filter((l) => l.key !== 'today.summary.waiting' && !first.includes(l)) ?? []);
  const MAX = 8;
  const main = $derived(mainRows(data?.events ?? []));
  const rows = $derived(main.slice(0, MAX));
  const partial = $derived((data?.events.length ?? 0) < (data?.total ?? 0));
  const note = $derived(historyNote(data));
  const sinceLabel = $derived(sinceMs === null ? '' : timeOfDay(new Date(sinceMs).toISOString()));
  const ttsOff = $derived(!!store.voiceStatus && store.voiceStatus.tts !== 'ready');
  const nothing = $derived(sinceLabel ? t('today.summary.nothingSince', { since: sinceLabel }) : t('today.summary.none'));
  const spoken = $derived(summary ? summarySpeech(summary, (l) => t(l.key, l.params), nothing, note?.kind === 'dropped' && period === 'all' ? t('today.summary.dropped') : undefined) : '');
  const tooLong = $derived(spoken.length > SPEECH_MAX);
</script>

<select aria-label={t('today.summary.period')} value={period} onchange={(e) => (chosen = e.currentTarget.value as Period)}>
  {#if store.awaySince !== null}<option value="away">{t('today.summary.periodAway', { since: timeOfDay(new Date(store.serverMs(store.awaySince)).toISOString()) })}</option>{/if}
  <option value="hour">{t('today.summary.periodHour')}</option>
  <option value="all">{t('today.summary.periodAll')}</option>
</select>
{#each waiting as l (l.key)}<p class="wait"><span class="dot" aria-hidden="true"></span>{t(l.key, l.params)}</p>{/each}
{#if store.summaryError}
  <p class="err" role="alert">{store.summaryError}</p>
{:else if !summary}
  <p class="soft">{t('today.loading')}</p>
{:else}
  <div class="sum" role="group" aria-label={t('today.summary.title')}>
    {#each first as l (l.key)}<p>{t(l.key, l.params)}</p>{/each}
    {#if summary.events === 0}<p>{nothing}</p>{/if}
    {#if others.length}
      <details>
        <summary><svg viewBox="0 0 10 10" width="10" height="10" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 1.5L7 5L3 8.5" /></svg>{t('today.summary.more')}</summary>
        {#each others as l (l.key)}<p>{t(l.key, l.params)}</p>{/each}
      </details>
    {/if}
    {#if features.reading}
      <div class="foot">
        {#if store.speakingProject}
          <button type="button" onclick={() => store.stopSpeaking()}>{t('voice.stop')}</button>
        {:else}
          <button type="button" onclick={() => store.readText(spoken)} disabled={ttsOff || !spoken || tooLong} title={ttsOff ? t('voice.ttsUnavailable') : tooLong ? t('today.summary.tooLong') : t('today.summary.readTitle')}>{t('today.summary.read')}</button>
        {/if}
      </div>
    {/if}
  </div>
  {#if rows.length}
    <ol class="rows">
      {#each rows as r (r.seq)}
        <li>
          <span class="time">{r.time}</span>
          <span class="what">
            <span class="label"><b>{t(r.label)}</b> <span class="project">{r.project}</span></span>
            {#if r.text}<span class="text" title={r.text}>{r.text}</span>{/if}
          </span>
        </li>
      {/each}
    </ol>
  {/if}
{/if}
<!-- The only way into the whole list: always here, whatever the summary has to say. -->
<div class="foot">
  <span>{#if summary?.events && !store.summaryError}{rows.length ? t(main.length > rows.length || partial ? 'today.mainLast' : 'today.main', { shown: rows.length, total: data?.total ?? 0 }) : partial ? t('today.noMainLast', { shown: data?.events.length ?? 0, total: data?.total ?? 0 }) : t('today.noMain', { total: data?.total ?? 0 })}{/if}</span>
  <button type="button" onclick={onall}>{t('today.all')}</button>
</div>
{#if note}<p class="soft" role="status">{t(`today.${note.kind}`, { since: note.since })}</p>{/if}

<style>
  select { align-self: flex-start; max-width: 100%; font: 600 13px/1.2 var(--f-ui); padding: 6px 8px; background: transparent; border: 1px solid var(--rule); color: var(--ink); border-radius: 6px; }
  option { background: var(--term); }
  .sum { display: flex; flex-direction: column; gap: 6px; }
  p { margin: 0; font: 13px/1.4 var(--f-ui); color: var(--ink); overflow-wrap: anywhere; }
  .wait { display: flex; align-items: baseline; gap: 8px; font-weight: 600; }
  .dot { flex: none; width: 7px; height: 7px; background: var(--orange); }
  details p { margin-top: 5px; font-size: 12px; color: var(--text); }
  summary { display: flex; align-items: center; gap: 6px; width: fit-content; list-style: none; cursor: pointer; font: 500 12px/1.4 var(--f-ui); color: var(--soft); }
  summary::-webkit-details-marker { display: none; }
  details[open] summary svg { transform: rotate(90deg); }
  .rows { list-style: none; margin: 0; padding: 0; }
  .rows > li { display: flex; gap: 10px; padding: 8px 0; border-top: 1px solid var(--line); font: 12px/1.4 var(--f-ui); color: var(--soft); }
  .time { flex: none; font: 12px/1.4 var(--f-mono); color: var(--soft); }
  .what { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .label { overflow-wrap: anywhere; }
  b { font-weight: 600; color: var(--ink); }
  .text { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; color: var(--text); }
  .foot { display: flex; align-items: center; gap: 10px; font: 12px/1.4 var(--f-ui); color: var(--soft); }
  .foot span { flex: 1; }
  .foot button { font: 600 12px/1 var(--f-ui); padding: 7px 10px; border: 1px solid var(--rule); border-radius: 6px; background: transparent; color: var(--ink); cursor: pointer; }
  .foot button:disabled { opacity: .5; cursor: default; }
  .foot button:hover { background: var(--raised); }
  select:focus-visible, button:focus-visible, summary:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .soft { font: 12px/1.4 var(--f-ui); color: var(--soft); }
  .err { color: var(--err); }
</style>
