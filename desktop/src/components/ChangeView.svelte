<script lang="ts">
  import type { Change } from '$contract/desk-api';
  import { t } from '$lib/i18n';

  /** What a file tool would write, read before approving (contract 1.14). */
  let { change, compact = false }: { change: Change; compact?: boolean } = $props();

  const SIGN = { same: ' ', add: '+', remove: '−', gap: '⋯' } as const;
  const about = $derived(change.kind === 'edit' ? '' : t(`change.${change.kind === 'edit_all' ? 'all' : change.kind}`));
  const nothing = $derived(change.added + change.removed === 0);
  const hidden = $derived(change.hidden ?? 0);
</script>

<div class="change" class:compact>
  <p class="head">
    <span class="n" aria-label={t('change.counts', { added: change.added, removed: change.removed })}>+{change.added} −{change.removed}</span>
    {#if about}<span>{about}</span>{/if}
  </p>
  {#if nothing}
    <p class="note">{t(change.kind === 'create' ? 'change.empty' : 'change.none')}</p>
  {:else}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex: it scrolls, so the keyboard must reach it -->
    <div class="lines" role="region" tabindex="0" aria-label={t('change.label')}>
      <div class="sheet">
        {#each change.lines as line, i (i)}
          <div class="line {line.op}"><span class="sign" aria-hidden="true">{SIGN[line.op]}</span>{#if line.op === 'add' || line.op === 'remove'}<span class="sr">{t(line.op === 'add' ? 'change.added' : 'change.removed')}: </span>{/if}<span class="text">{line.text}</span></div>
        {/each}
      </div>
    </div>
  {/if}
  {#if hidden}<p class="warn">{hidden === 1 ? t('change.hiddenOne') : t('change.hiddenMany', { n: hidden })}</p>{/if}
</div>

<style>
  .change { min-width: 0; }
  p { margin: 0; }
  .head { display: flex; flex-wrap: wrap; gap: 2px 10px; margin-bottom: 4px; font: 12px/1.35 var(--f-ui); color: var(--soft); }
  .n { font-family: var(--f-mono); font-variant-numeric: tabular-nums; }
  .note, .warn { font: 12px/1.4 var(--f-ui); color: var(--soft); }
  .warn { margin-top: 6px; padding: 6px 8px; border: 1px solid var(--orange); border-radius: 6px; color: var(--ink); }
  .lines { max-height: 220px; overflow: auto; border: 1px solid var(--line); border-radius: 6px; font: 12px/1.5 var(--f-mono); color: var(--soft); user-select: text; -webkit-user-select: text; }
  .compact .lines { max-height: 160px; }
  .lines:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
  .line { display: flex; padding: 0 8px 0 0; }
  .sign { flex: none; width: 20px; text-align: center; user-select: none; -webkit-user-select: none; }
  /* Long lines wrap: nothing to approve hides past the edge. */
  .text { flex: 1; min-width: 0; white-space: pre-wrap; overflow-wrap: anywhere; tab-size: 2; }
  .add, .remove { color: var(--ink); }
  .add { background: var(--raised); box-shadow: inset 2px 0 var(--ink); }
  .remove { box-shadow: inset 2px 0 var(--err); }
  .remove .sign { color: var(--err); }
  .remove .text { text-decoration: line-through; text-decoration-color: color-mix(in srgb, var(--err) 60%, transparent); }
  .sr { position: absolute; width: 1px; height: 1px; margin: -1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
</style>
