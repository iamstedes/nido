<script lang="ts">
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { HISTORY_KINDS, historyNote, historyRows, historySessionOptions } from '$lib/desk/derive';
  import Summary from './Summary.svelte';
  import { t } from '$lib/i18n';

  let { store }: { store: DeskStore } = $props();

  /** The whole list with its search; closed, the summary and the main events. */
  let all = $state(false);
  let q = $state('');
  let kind = $state('');
  let session = $state('');

  // The newest journal event: a new one means the list may have changed.
  const lastSeq = $derived(store.journal.length ? store.journal[store.journal.length - 1].seq : 0);

  // Asks the daemon when the filters change (the search box waits for a pause in typing) and
  // when something new happened. The daemon does the filtering, not this panel.
  $effect(() => {
    void lastSeq;
    if (!all) return;
    const filter = { q: q.trim(), kind, session };
    const timer = setTimeout(() => void store.loadHistory(filter), filter.q ? 250 : 0);
    return () => clearTimeout(timer);
  });

  const rows = $derived(historyRows(store.history));
  const note = $derived(historyNote(store.history));
  const sessions = $derived(historySessionOptions(store.tree, store.history, session));
  const filtered = $derived(q.trim() !== '' || kind !== '' || session !== '');
  const total = $derived(store.history?.total ?? 0);
</script>

<section class="today" aria-label={t('today.title')}>
  <header>
    <h2>{t('today.title')}</h2>
    <button class="close" aria-label={t('today.close')} onclick={() => (store.todayOpen = false)}>×</button>
  </header>
  {#if !all}
    <Summary {store} onall={() => (all = true)} />
  {:else}
  <button type="button" class="back" onclick={() => (all = false)}>{t('today.back')}</button>
  <div class="filters">
    <label>{t('today.search')}
      <input type="search" bind:value={q} placeholder={t('today.searchHint')} spellcheck="false" autocomplete="off" />
    </label>
    <label>{t('today.kind')}
      <select bind:value={kind}>
        <option value="">{t('today.allKinds')}</option>
        {#each HISTORY_KINDS as k (k)}<option value={k}>{t(`today.kinds.${k}`)}</option>{/each}
      </select>
    </label>
    <label>{t('today.session')}
      <select bind:value={session}>
        <option value="">{t('today.allSessions')}</option>
        {#each sessions as s (s.key)}<option value={s.key}>{s.label}</option>{/each}
      </select>
    </label>
  </div>
  {#if store.historyError}
    <p class="err" role="alert">{store.historyError}</p>
  {:else if !store.history}
    <p class="soft">{t('today.loading')}</p>
  {:else}
    <p class="soft count">
      {t('today.count', { shown: rows.length, total })}{#if rows.length < total} · {t('today.capped')}{/if}
    </p>
    {#if rows.length === 0}
      <p class="soft">{filtered ? t('today.emptyFiltered') : t('today.empty')}</p>
    {:else}
      <ol class="rows">
        {#each rows as r (r.seq)}
          <li>
            <span class="time">{r.time}</span>
            <span class="what"><b>{t(r.label)}</b> <span class="project">{r.project}</span>{#if r.text}<span class="text">{r.text}</span>{/if}
              {#if r.options.length}
                <ol class="options" aria-label={t('question.optionsLabel')}>
                  {#each r.options as o (o.n)}
                    <li><span class="n">{o.n}</span><span class="opt">{o.label}{o.description ? ` — ${o.description}` : ''}</span></li>
                  {/each}
                </ol>
              {/if}
            </span>
          </li>
        {/each}
      </ol>
    {/if}
  {/if}
  {#if note}
    <p class="note" role="status">{t(`today.${note.kind}`, { since: note.since })}</p>
  {/if}
  {/if}
</section>

<style>
  .today { padding: 12px; background: var(--ground); border: 1px solid var(--sheet-edge); display: flex; flex-direction: column; gap: 12px; }
  header { display: flex; align-items: center; }
  h2 { flex: 1; margin: 0; font: 600 14px/1 var(--f-ui); color: var(--ink); }
  .close { background: none; border: none; color: var(--soft); font-size: 20px; line-height: 1; cursor: pointer; }
  .back { align-self: flex-start; font: 600 12px/1 var(--f-ui); padding: 7px 10px; border: 1px solid var(--rule); border-radius: 6px; background: transparent; color: var(--ink); cursor: pointer; }
  .back:hover { background: var(--raised); }
  .back:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .note, .soft { margin: 0; font: 11px/1.4 var(--f-mono); color: var(--soft); }
  .filters { display: flex; flex-wrap: wrap; gap: 8px; }
  .filters label { display: flex; flex-direction: column; gap: 3px; font: 700 10px/1 var(--f-mono); letter-spacing: .06em; text-transform: uppercase; color: var(--soft); min-width: 0; flex: 1 1 120px; }
  input, select { font: 12px/1 var(--f-ui); padding: 6px 8px; background: var(--term); border: 1px solid var(--rule); color: var(--ink); border-radius: 4px; min-width: 0; }
  .rows { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 1px; }
  .rows > li { display: flex; gap: 8px; padding: 5px 0; border-top: 1px solid var(--line); font: 12px/1.35 var(--f-ui); color: var(--ink); }
  .time { flex: none; font: 11px/1.5 var(--f-mono); color: var(--soft); }
  .what { flex: 1; min-width: 0; overflow-wrap: anywhere; }
  .options { list-style: none; margin: 2px 0 0; padding: 0; color: var(--text); }
  .options li { display: flex; gap: 6px; }
  .n { flex: none; min-width: 1.2em; font: 700 11px/1.5 var(--f-mono); color: var(--orange); }
  .opt { min-width: 0; }
  .project { color: var(--soft); }
  .text { display: block; color: var(--text); }
  .err { margin: 0; font: 12px/1.4 var(--f-ui); color: var(--err); overflow-wrap: anywhere; }
</style>
