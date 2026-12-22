<script lang="ts">
  // The last answer of a node: the whole one when the daemon has it, the
  // bounded preview otherwise, labelled. Markdown is drawn by Markdown.svelte.
  import type { Answer, Node, SessionTree } from '$contract/desk-api';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { answerKey, answerShown, loadAnswer } from '$lib/desk/answer';
  import { parseMarkdown } from '$lib/markdown';
  import { t } from '$lib/i18n';
  import Markdown from './Markdown.svelte';

  // `plain`: the answer is what the panel is about, so no title over it. The preview label always stays.
  let { store, node, session, plain = false }: { store: DeskStore; node: Node; session: SessionTree; plain?: boolean } = $props();

  // Without the answer endpoint (a 1.0 daemon, a tool the daemon cannot read) there is only the bounded preview.
  const canFetch = $derived(session.capabilities?.answer === true);
  const key = $derived(answerKey(node));

  let answer = $state<Answer | null>(null);
  let answerFor = $state('');
  let seq = 0;

  // Fetch again when the node, its state or its last message changes. A reply
  // that comes back after the selection moved on is dropped.
  $effect(() => {
    void key;
    const id = node.id;
    const fetchIt = canFetch;
    const mine = ++seq;
    if (answerFor !== id) {
      answer = null;
      answerFor = id;
    }
    if (!fetchIt) {
      answer = null;
      return;
    }
    loadAnswer(store.transport, id).then((a) => {
      if (mine !== seq) return;
      answer = a && a.nodeId === id ? a : null;
    });
  });

  const shown = $derived(answerShown(answerFor === node.id ? answer : null, node.lastMessage));
  const parsed = $derived(shown?.markdown ? parseMarkdown(shown.text) : null);
</script>

{#if shown}
  <section class="last">
    <h3 class:bare={plain && !shown.preview}>
      <span class:sr={plain}>{t('inspector.lastMessage')}</span>
      {#if shown.preview}<span class="tag" title={t('inspector.answerPreviewHint')}>{t('inspector.previewTag')}</span>{/if}
    </h3>
    <!-- A scrolling region: the keyboard has to reach it. -->
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div class="body" class:plain={!parsed} tabindex="0" role="region" aria-label={t('inspector.lastMessage')}>
      {#if parsed}<Markdown blocks={parsed.blocks} />{:else}{shown.text}{/if}
    </div>
  </section>
{/if}

<style>
  h3 { display: flex; align-items: center; gap: 8px; margin: 0 0 4px; font: 700 11px/1 var(--f-mono); letter-spacing: .06em; text-transform: uppercase; color: var(--soft); }
  .bare { margin: 0; }
  .sr { position: absolute; width: 1px; height: 1px; margin: -1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  .tag { padding: 2px 5px; border: 1px solid var(--soft); font: 700 10px/1 var(--f-mono); letter-spacing: .06em; text-transform: uppercase; color: var(--soft); }
  .body { max-height: 16em; overflow: auto; font: 12px/1.45 var(--f-ui); color: var(--text); overflow-wrap: anywhere; user-select: text; -webkit-user-select: text; cursor: text; }
  .body.plain { white-space: pre-wrap; max-height: 6em; }
</style>
