<script lang="ts">
  import type { Handoffs } from '$lib/desk/handoffs.svelte';
  import { keepTargets } from '$lib/desk/handoff';
  import { t } from '$lib/i18n';

  // The sessions a handoff can go to: every open one but its own.
  let { handoffs, fromSession, label, pick, autofocus = false }: {
    handoffs: Handoffs; fromSession: string; label: string; pick: (nodeId: string) => void; autofocus?: boolean;
  } = $props();
  // The order holds still while the person chooses.
  let shown: string[] = [];
  const targets = $derived.by(() => {
    const now = keepTargets(shown, handoffs.targets(fromSession));
    shown = now.map((h) => h.nodeId);
    return now;
  });
  function first(el: HTMLElement) {
    if (autofocus) (el.querySelector('button') ?? el).focus();
  }
</script>

<div class="picker" role="group" aria-label={label} tabindex="-1" use:first>
  <p>{label}</p>
  {#each targets as target (target.nodeId)}
    <button type="button" onclick={() => pick(target.nodeId)}>
      <span>{target.label}</span>
      {#if target.session.capabilities?.send === false}<em>{t('handoff.copyOnly')}</em>{/if}
    </button>
  {:else}
    <p>{t('handoff.noTargets')}</p>
  {/each}
</div>

<style>
  .picker { flex-basis: 100%; display: flex; flex-direction: column; gap: 4px; }
  .picker:focus { outline: none; }
  p { margin: 0; font: 11px/1.3 var(--f-mono); color: var(--soft); }
  button { display: flex; align-items: baseline; gap: 8px; text-align: left; font: 500 12px/1.3 var(--f-ui); padding: 6px 10px; border: 1px solid var(--rule); border-radius: 6px; background: transparent; color: var(--ink); cursor: pointer; }
  button:hover { background: var(--raised); }
  button:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  span { flex: 1; min-width: 0; overflow-wrap: anywhere; }
  em { flex: none; font: 11px/1.3 var(--f-mono); color: var(--soft); }
</style>
