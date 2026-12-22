<script lang="ts">
  // Draws the blocks of lib/markdown.ts with Svelte elements. There is no {@html}:
  // every string is a text node or an attribute, so the answer's own HTML shows
  // as text. Links are not links (the app must not navigate): the address, when
  // it is safe to show, is the title.
  import type { Block, Inline } from '$lib/markdown';

  let { blocks: list }: { blocks: Block[] } = $props();
</script>

{#snippet inl(nodes: Inline[])}
  {#each nodes as n, i (i)}
    {#if n.t === 'text'}{n.text}
    {:else if n.t === 'code'}<code class="ic">{n.text}</code>
    {:else if n.t === 'strong'}<strong>{@render inl(n.children)}</strong>
    {:else if n.t === 'em'}<em>{@render inl(n.children)}</em>
    {:else if n.t === 'del'}<del>{@render inl(n.children)}</del>
    {:else if n.t === 'link'}<span class="link" title={n.href || undefined}>{@render inl(n.children)}</span>
    {:else if n.t === 'br'}<br />
    {/if}
  {/each}
{/snippet}

{#snippet blocks(list: Block[])}
  {#each list as b, i (i)}
    {#if b.t === 'heading'}
      <p class="h h{b.level}" role="heading" aria-level={b.level + 2}>{@render inl(b.inline)}</p>
    {:else if b.t === 'p'}
      <p>{@render inl(b.inline)}</p>
    {:else if b.t === 'list'}
      {#if b.ordered}
        <ol start={b.start}>{#each b.items as item, k (k)}<li>{@render blocks(item)}</li>{/each}</ol>
      {:else}
        <ul>{#each b.items as item, k (k)}<li>{@render blocks(item)}</li>{/each}</ul>
      {/if}
    {:else if b.t === 'code'}
      <pre class="block" data-lang={b.lang || undefined}><code>{b.text}</code></pre>
    {:else if b.t === 'quote'}
      <blockquote>{@render blocks(b.blocks)}</blockquote>
    {:else if b.t === 'hr'}
      <hr />
    {:else if b.t === 'table'}
      <div class="tw">
        <table>
          <thead><tr>{#each b.head as cell, c (c)}<th style:text-align={b.align[c] ?? undefined}>{@render inl(cell)}</th>{/each}</tr></thead>
          <tbody>
            {#each b.rows as row, r (r)}<tr>{#each row as cell, c (c)}<td style:text-align={b.align[c] ?? undefined}>{@render inl(cell)}</td>{/each}</tr>{/each}
          </tbody>
        </table>
      </div>
    {/if}
  {/each}
{/snippet}

<div class="md">{@render blocks(list)}</div>

<style>
  p, ul, ol, blockquote, pre, .tw { margin: 0 0 6px; }
  .md > :last-child { margin-bottom: 0; }
  li > :last-child { margin-bottom: 0; }
  ul, ol { padding-left: 18px; }
  li { margin: 0 0 2px; }
  .h { font-weight: 700; color: var(--ink); }
  .h1 { font-size: 14px; }
  .h2 { font-size: 13px; }
  strong { color: var(--ink); font-weight: 700; }
  .ic, pre.block { background: var(--term); color: var(--text); font: 11.5px/1.4 var(--f-mono); }
  .ic { padding: 0 3px; overflow-wrap: anywhere; }
  pre.block { padding: 6px; overflow-x: auto; white-space: pre; }
  pre.block code { font: inherit; }
  blockquote { padding-left: 8px; border-left: 2px solid var(--rule); color: var(--soft); }
  hr { border: 0; border-top: 1px solid var(--rule); margin: 6px 0; }
  .link { text-decoration: underline; text-decoration-color: var(--soft); text-underline-offset: 2px; cursor: text; }
  .tw { overflow-x: auto; }
  table { border-collapse: collapse; font: 11.5px/1.35 var(--f-ui); }
  th, td { border: 1px solid var(--rule); padding: 3px 6px; text-align: left; vertical-align: top; }
  th { color: var(--ink); font-weight: 700; }
</style>
