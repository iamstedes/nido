<script lang="ts">
  import type { SessionTree } from '$contract/desk-api';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { restLine, splitSubagents } from '$lib/desk/list';
  import AgentNode from './AgentNode.svelte';
  import QueuedNote from './QueuedNote.svelte';

  // One session: its row, the subagents that need the person, and one line for the others.
  let { store, session }: { store: DeskStore; session: SessionTree } = $props();

  let open = $state(false);
  const queued = $derived(store.queuedFor(session.key));
  const root = $derived(session.nodes.find((n) => !n.parentId) ?? session.nodes[0]);
  const subs = $derived(splitSubagents(session, (n) =>
    n.state === 'needs_attention' || !!store.closedFor(n) || !!store.replies[n.id] || store.choose.includes(n.id)));
</script>

<section class="card" data-session={session.key}>
  {#if root}<AgentNode {store} {session} node={root} />{/if}
  {#each subs.shown as node (node.id)}<AgentNode {store} {session} {node} />{/each}
  {#if subs.rest.length}
    <button type="button" data-once class="rest" aria-expanded={open} onclick={() => (open = !open)}>
      <svg class:open viewBox="0 0 10 10" width="10" height="10" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 1.5L7 5L3 8.5" /></svg>
      {restLine(subs.rest, subs.shown.length > 0)}
    </button>
    {#if open}{#each subs.rest as node (node.id)}<AgentNode {store} {session} {node} />{/each}{/if}
  {/if}
  {#if queued}<div class="later"><QueuedNote {store} msg={queued} here /></div>{/if}
</section>

<style>
  /* A line between sessions, or a card each: the theme decides (themes.css). */
  .card { flex: none; margin: var(--card-gap); background: var(--card); border: var(--card-border); border-bottom: var(--card-bottom); border-radius: var(--card-round); overflow: clip; }
  .card:last-child { border-bottom: var(--card-border); }
  .later { padding: 0 10px 10px 62px; }
  .rest { display: flex; align-items: center; gap: 6px; margin: 0 0 8px 56px; padding: 4px 6px; border: 0; border-radius: 6px; background: transparent; color: var(--soft); font: 500 12px/1.3 var(--f-ui); cursor: pointer; }
  .rest:hover { background: var(--hover); color: var(--ink); }
  .rest:focus-visible { outline: 2px solid var(--focus); outline-offset: -2px; }
  svg { flex: none; transition: transform 150ms ease-out; }
  svg.open { transform: rotate(90deg); }
  @media (prefers-reduced-motion: reduce) { svg { transition: none; } }
</style>
