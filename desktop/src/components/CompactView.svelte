<script lang="ts">
  import { folderLabel } from '$lib/desk/pill';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { handoffDrag } from '$lib/desk/handoff-drag';
  import { t } from '$lib/i18n';
  import Avatar from './Avatar.svelte';

  let { store }: { store: DeskStore } = $props();
</script>

<div
  class="compact"
  data-tauri-drag-region
  role="presentation"
  onpointerenter={() => (store.holdOrder = true)}
  onpointerleave={() => (store.holdOrder = false)}
>
  {#each store.sessions as session (session.key)}
    <div class="group" title={folderLabel(session)}>
      {#each session.nodes as node (node.id)}
        <button
          class="pet {node.state}"
          class:child={node.depth > 0}
          data-node={node.id}
          data-handoff={node.id}
          class:lifted={store.handoffs.drag?.from === node.id}
          class:receives={store.handoffs.drag?.target?.nodeId === node.id}
          use:handoffDrag={{ handoffs: store.handoffs, nodeId: node.id }}
          title="{node.title} · {t(`state.${node.state}`)}{store.carries(node.id) ? ` · ${t('queued.mark')}` : ''}"
          onclick={() => store.select(node.id)}
        >
          <Avatar {node} harness={session.harness} now={store.serverNow} size={40} speaking={!!store.speaking[node.id]} bubble={false} note={store.carries(node.id)} />
          <span class="dot {node.state}" aria-hidden="true"></span>
        </button>
      {/each}
    </div>
  {:else}
    <p class="empty">{t('app.empty')}</p>
  {/each}
</div>

<style>
  .compact { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 6px 12px; padding: 10px 12px 8px; }
  .group { display: flex; align-items: flex-end; gap: 2px; padding-right: 12px; border-right: 1px solid var(--rule); }
  .group:last-child { border-right: none; padding-right: 0; }
  .pet { position: relative; display: flex; flex-direction: column; align-items: center; gap: 5px; padding: 8px 3px 3px; background: none; border: none; cursor: pointer; }
  .pet:hover { background: var(--hover); }
  .pet.needs_attention { background: color-mix(in srgb, var(--orange) 18%, transparent); box-shadow: inset 0 -2px 0 var(--orange); }
  .pet.lifted :global(.avatar) { opacity: .35; }
  .pet.receives { outline: 2px dashed var(--ink); outline-offset: -2px; }
  .pet.child :global(.avatar) { transform: none; }
  .dot { width: 6px; height: 6px; background: var(--rule); }
  .dot.working { background: var(--ok); }
  .dot.needs_attention { background: var(--orange); animation: pulse 1s steps(2) infinite; }
  .dot.completed { background: var(--done); }
  @media (prefers-reduced-motion: reduce) {
    .dot.needs_attention { animation: none; }
  }
  @keyframes pulse { 50% { opacity: .2; } }
  .empty { margin: 0; font: 12px/1.3 var(--f-ui); color: var(--soft); }
</style>
