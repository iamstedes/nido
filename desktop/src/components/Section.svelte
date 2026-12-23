<script lang="ts">
  import type { Snippet } from 'svelte';

  // A closed line of the settings: what it is and how it is now. What is wrong stays in sight while it is closed.
  // The inside stays mounted: closing the line does not lose a half written field.
  let { title, now = '', needs = '', note = '', warn = [], name = '', onopen, children }: { title: string; now?: string; needs?: string; note?: string; warn?: string[]; name?: string; onopen?: () => void; children: Snippet } = $props();
</script>

<details class="section" data-section={name} ontoggle={(e) => { if (e.currentTarget.open) onopen?.(); }}>
  <summary>
    <span class="text"><span class="title">{title}</span>{#if now}<span class="now">{now}</span>{/if}</span>
    <svg viewBox="0 0 10 10" width="10" height="10" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 1.5L7 5L3 8.5" /></svg>
  </summary>
  <div class="inside">{@render children()}</div>
</details>
{#if needs}<p class="warn needs" role="status">{needs}</p>{/if}
{#if note}<p class="warn quiet">{note}</p>{/if}
{#each warn as w (w)}<p class="warn" role="status">{w}</p>{/each}

<style>
  .section { border-top: 1px solid var(--line); }
  summary { display: flex; align-items: center; gap: 10px; padding: 11px 0; list-style: none; cursor: pointer; color: var(--soft); }
  summary::-webkit-details-marker { display: none; }
  summary:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  summary:hover .title { text-decoration: underline; text-underline-offset: 3px; text-decoration-color: var(--edge); }
  .text { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 3px; }
  .title { font: 600 13px/1.3 var(--f-ui); color: var(--ink); }
  .now { font: 12px/1.35 var(--f-ui); color: var(--soft); overflow-wrap: anywhere; }
  .now::first-letter, .warn::first-letter { text-transform: uppercase; }
  svg { flex: none; transition: transform 150ms ease-out; }
  .section[open] > summary svg { transform: rotate(90deg); }
  .inside { display: flex; flex-direction: column; gap: 10px; padding: 2px 0 14px; }
  .warn { margin: 0 0 11px; font: 12px/1.4 var(--f-ui); color: var(--err); overflow-wrap: anywhere; }
  .needs { color: var(--orange); }
  .quiet { color: var(--soft); }
  @media (prefers-reduced-motion: reduce) { svg { transition: none; } }
</style>
