<script lang="ts">
  import type { Node, SessionTree } from '$contract/desk-api';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { closedLine, unreadError } from '$lib/desk/closed';
  import { stateLine } from '$lib/desk/panel';
  import { folderLabel, nodeName } from '$lib/desk/pill';
  import { recipientLabel } from '$lib/voice/recipient';
  import { attentionTitle } from '$lib/desk/titles';
  import { handoffDrag } from '$lib/desk/handoff-drag';
  import { t } from '$lib/i18n';
  import Avatar from './Avatar.svelte';
  import PermissionActions from './PermissionActions.svelte';

  // One agent of the list: who it is, how it is doing, and what it asks if it waits for the person.
  let { store, node, session }: { store: DeskStore; node: Node; session: SessionTree } = $props();

  const root = $derived(!node.parentId);
  // The session's own name, the one the pill shows; the last prompt is the panel's title.
  const name = $derived((root && session.title.trim()) || nodeName(session, node));
  const ask = $derived(node.state === 'needs_attention' ? node.attention : null);
  const failure = $derived(unreadError(session, node, store.readErrors));
  let who = $state<HTMLButtonElement>();
  const drafted = $derived(!!store.draft?.text.trim() && store.draft.nodeId === node.id && !store.draft.needsTarget);
  const line = $derived([
    ...(root ? [folderLabel(session)] : []),
    session.ended ? closedLine(node, !!failure, store.serverNow) : stateLine(node, store.serverNow),
    ...(node.repeat ? [t('node.repeatMark')] : []),
    ...(drafted ? [t('node.draftMark')] : []),
  ].join(' · '));
</script>

<div
  class="node {node.state}"
  class:sub={!root}
  class:ended={session.ended}
  class:selected={store.selected === node.id}
  class:choose={store.choose.includes(node.id)}
  class:lifted={store.handoffs.drag?.from === node.id}
  class:receives={store.handoffs.drag?.target?.nodeId === node.id}
  data-node={node.id}
  data-handoff={node.id}
>
  <!-- The handle is this button; the whole row, with its request, receives (data-handoff). -->
  <button type="button" class="who" bind:this={who} title={recipientLabel(session, node)} use:handoffDrag={{ handoffs: store.handoffs, nodeId: node.id }} onclick={() => store.select(node.id)}>
    <Avatar {node} harness={session.harness} now={store.serverNow} size={root ? 40 : 32} speaking={!!store.speaking[node.id]} note={store.carries(node.id)} />
    <span class="body">
      <span class="name">{name}</span>
      <span class="state"><span class="dot {session.ended ? 'idle' : node.state}" aria-hidden="true"></span><span class="line">{line}</span></span>
    </span>
  </button>
  {#if ask}
    <div class="ask">
      <p class="what">{attentionTitle(store.tree, node)}</p>
      {#if ask.kind === 'question'}
        <button type="button" class="go" onclick={() => store.select(node.id)}>{t(session.capabilities?.choose ? 'node.answer' : 'node.seeQuestion')}</button>
      {:else}
        {#if ask.detail}<code class:words={ask.kind === 'error'}>{ask.detail}</code>{/if}
        {#if ask.context}<p class="ctx">{ask.context}</p>{/if}
      {/if}
      <PermissionActions {store} {node} compact />
    </div>
  {:else if failure}
    <div class="ask">
      <p class="what">{attentionTitle(store.tree, node)}</p>
      {#if failure.detail}<code class="words">{failure.detail}</code>{/if}
      <button type="button" class="go" data-once onclick={() => { who?.focus(); store.readError(node); }}>{t('session.markRead')}</button>
    </div>
  {:else if store.closedFor(node)}
    <div class="ask"><PermissionActions {store} {node} compact /></div>
  {/if}
</div>

<style>
  .node { border-left: 3px solid transparent; }
  .node.needs_attention { border-left-color: var(--orange); }
  .node.selected { background: var(--raised); }
  .node.choose { outline: 2px dashed var(--orange); outline-offset: -2px; }
  .node.lifted :global(.avatar) { opacity: .35; }
  .node.receives { outline: 2px dashed var(--ink); outline-offset: -2px; }
  .who { display: flex; align-items: center; gap: 10px; width: 100%; box-sizing: border-box; padding: 9px 10px 9px 9px; border: 0; background: transparent; text-align: left; cursor: pointer; }
  .sub .who { padding-left: 27px; }
  .who:hover { background: var(--hover); }
  .who:focus-visible { outline: 2px solid var(--focus); outline-offset: -2px; }
  .body { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 4px; }
  .name { font: 600 13px/1.3 var(--f-ui); color: var(--ink); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .sub .name { font-weight: 500; }
  .state { display: flex; align-items: center; gap: 6px; min-width: 0; font: 12px/1.3 var(--f-ui); color: var(--soft); }
  .line { min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .ended .name { color: var(--soft); }
  .dot { flex: none; width: 7px; height: 7px; background: var(--muted); }
  .dot.working { background: var(--ok); }
  .dot.needs_attention { background: var(--orange); }
  .dot.completed { background: var(--done); }
  .ask { padding: 0 12px 12px 59px; }
  .sub .ask { padding-left: 69px; }
  .what { margin: 0; font: 600 13px/1.35 var(--f-ui); color: var(--ink); overflow-wrap: anywhere; }
  code { display: block; margin-top: 6px; padding: 8px 10px; border-radius: 6px; background: var(--term); color: var(--text); font: 12px/1.35 var(--f-mono); white-space: pre-wrap; word-break: break-all; max-height: 180px; overflow-y: auto; user-select: text; }
  code.words { word-break: normal; overflow-wrap: anywhere; } /* a sentence, not a command */
  .ctx { margin: 6px 0 8px; font: 11px/1.3 var(--f-mono); color: var(--soft); overflow-wrap: anywhere; }
  .go { margin-top: 8px; font: 600 12px/1 var(--f-ui); padding: 7px 10px; border: 1px solid var(--rule); border-radius: 6px; background: transparent; color: var(--ink); cursor: pointer; }
  .go:hover { background: var(--raised); }
  .go:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
</style>
