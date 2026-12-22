<script lang="ts">
  import { tick, untrack } from 'svelte';
  import type { Node } from '$contract/desk-api';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { findNode } from '$lib/desk/derive';
  import { answered, blockedWhy, currentEntry, hasNext, hasPrev, next, openCount, overWhy, prev, resume, roundItems, startRound, syncRound, type Round } from '$lib/desk/round';
  import { RoundGuard } from '$lib/desk/round-guard';
  import { t } from '$lib/i18n';
  import PermissionActions from './PermissionActions.svelte';
  import Question from './Question.svelte';

  /** `onexit(true)`: the person asked for something the full view shows (a draft, a session). */
  let { store, onexit }: { store: DeskStore; onexit: (showFull: boolean) => void } = $props();

  const live = $derived(roundItems(store.tree, store.replies));
  let round = $state.raw<Round | null>(untrack(() => startRound(live)));
  /** The entry whose answer is on its way. */
  let busy = $state<number | null>(null);
  let said = $state('');
  let heading = $state<HTMLElement>();
  const guard = new RoundGuard();

  $effect.pre(() => {
    const items = live;
    const closed = store.closed;
    untrack(() => {
      if (!round) return;
      const before = round.entries.length;
      round = syncRound(round, items, closed);
      if (round.entries.length > before) said = t('round.added', { n: round.entries.length });
    });
  });

  const entry = $derived(round ? currentEntry(round) : null);
  const left = $derived(round ? openCount(round) : 0);
  // Only what is on screen in the tree right now can be answered: never what the node asks next.
  const item = $derived(entry?.status === 'open' ? live.find((i) => i.key === entry.item.key) : undefined);
  const at = $derived(findNode(store.tree, item?.nodeId ?? null));
  const timeUp = $derived(!!item?.requestId && item.expiresAt !== null && item.expiresAt <= store.serverNow);
  const over = $derived(!entry || busy === entry.id ? null : timeUp ? 'expired' : overWhy(entry));
  const why = $derived(item && at && !over
    ? blockedWhy(item, at.session, live.some((i) => i.key !== item.key && at.session.nodes.some((n) => n.id === i.nodeId))) : null);
  /** The node as this very request sees it: the buttons answer this request, whatever else the node asks. */
  const asker = $derived<Node | null>(item && at && item.requestId
    ? { ...at.node, state: 'needs_attention', attention: { kind: 'permission', title: item.title, detail: item.detail, context: '', requestId: item.requestId } }
    : (at?.node ?? null));
  /** Words written for a question that closed: they stay in the store, and stay readable here. */
  const kept = $derived.by(() => {
    const r = entry?.status === 'gone' ? store.replies[entry.item.nodeId] : undefined;
    return r?.status === 'writing' && r.question === entry?.item.title ? r.text.trim() : '';
  });

  // Every time something to answer comes on screen the wait starts again, before it is drawn.
  // A string: the tree is a new object on every tick and must not re-arm it.
  const stage = $derived(`${entry?.id ?? 'end'}\n${item?.key ?? ''}\n${over ?? ''}\n${why ?? ''}`);
  $effect.pre(() => {
    void stage;
    guard.arm();
  });

  async function focusHeading() {
    await tick();
    heading?.focus();
  }
  // At every passage the focus goes to the heading, never to a button: a held key finds nothing to press.
  const place = $derived(entry?.id ?? 'end');
  $effect(() => {
    void place;
    void focusHeading();
  });
  // The button in focus can go away with the request (expired, closed elsewhere): do not lose the focus.
  $effect(() => {
    void stage;
    void tick().then(() => {
      if (document.activeElement === document.body && document.hasFocus()) heading?.focus();
    });
  });
  $effect(() => {
    if (over) said = t(`round.over.${over}`);
  });

  function go(to: Round, first = '') {
    round = to;
    const e = currentEntry(to);
    const where = e ? t('round.positionLong', { i: to.at + 1, n: to.entries.length }) : `${t('round.end')} ${endLine(openCount(to))}`;
    said = [first, where].filter(Boolean).join(' ');
  }
  const endLine = (n: number) => (n === 0 ? t('round.endNone') : n === 1 ? t('round.endOne') : t('round.endMany', { n }));
  untrack(() => { if (round) go(round); });

  /** Bound to the entry the answer was given to, not to the one on screen when it comes back. */
  function report(id: number) {
    return (state: 'sending' | 'sent' | 'failed') => {
      busy = state === 'sending' ? id : null;
      if (state === 'sent' && round) go(answered(round, id), t('round.sent'));
    };
  }

  function forward() {
    if (round && busy === null) go(next(round));
  }
  function back() {
    if (round && busy === null && hasPrev(round)) go(prev(round));
  }

  // Leaves by itself only for something the person just asked for elsewhere: a dictated draft, a
  // session opened from a notification, the settings, a handoff that could not open. A draft that was already there stays put.
  const before = untrack(() => ({ draft: store.draft?.text ?? '', selected: store.selected, revealed: store.handoffs.revealed }));
  $effect(() => {
    const draft = store.draft?.text ?? '';
    const asked = store.settingsOpen || store.choose.length > 0 || (!!store.selected && store.selected !== before.selected)
      || (!!draft && draft !== before.draft) || store.handoffs.revealed !== before.revealed;
    if (asked) untrack(() => onexit(true));
  });
  $effect(() => {
    if (!round) untrack(() => onexit(false));
  });

  function keys(e: KeyboardEvent) {
    if (e.defaultPrevented || e.repeat || e.ctrlKey || e.altKey || e.metaKey || e.shiftKey || round?.done) return;
    if (e.target instanceof HTMLTextAreaElement || e.target instanceof HTMLInputElement) return;
    if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return;
    e.preventDefault();
    if (e.key === 'ArrowRight') forward();
    else back();
  }
</script>

<svelte:window onkeydowncapture={(e) => guard.keyDown(e)} onkeyupcapture={(e) => guard.keyUp(e)}
  onpointerdowncapture={() => guard.pointerDown()} onpointerupcapture={() => guard.pointerUp()} onpointercancelcapture={() => guard.pointerUp()}
  onkeydown={keys} onblur={() => { guard.release(); if (round?.done) onexit(false); }} />

{#if round}
  <!-- svelte-ignore a11y_no_static_element_interactions: the handlers only watch the pointer, they act on nothing -->
  <div class="round" role="group" aria-label={t('round.label')} data-round={round.done ? 'end' : round.at + 1}
    onpointerenter={(e) => guard.pointer(e)} onpointermove={(e) => guard.pointer(e)} onpointerdown={(e) => guard.pointer(e)}>
    <p class="sr" role="status" aria-live="polite">{said}</p>
    {#if entry}
      <!-- On top, so the controls stay where they are whatever the request below. -->
      <div class="nav">
        <span class="pos">{t('round.position', { i: round.at + 1, n: round.entries.length })}</span>
        <button type="button" disabled={busy !== null || !hasPrev(round)} aria-keyshortcuts="ArrowLeft" onclick={back}>{t('round.prev')}</button>
        <button type="button" disabled={busy !== null} aria-keyshortcuts="ArrowRight" onclick={forward}>{hasNext(round) ? t('round.next') : t('round.finish')}</button>
        <button type="button" title={t('round.exitHint')} onclick={() => onexit(false)}>{t('round.exit')}</button>
      </div>
      {#key entry.id}
        <h2 bind:this={heading} tabindex="-1">{entry.item.folder} · {entry.item.kind === 'question' ? t('attention.question') : entry.item.title}</h2>
        {#if entry.item.who !== entry.item.folder}<p class="who">{entry.item.who}</p>{/if}
        {#if entry.item.kind === 'question'}<p class="ask">{entry.item.title}</p>
        {:else if entry.item.detail}<code>{entry.item.detail}</code>{/if}
        {#if over}<p class="over">{t(`round.over.${over}`)}</p>{/if}
        {#if kept}<p class="why">{t('round.kept')}</p><q>{kept}</q>{/if}
        {#if why}<p class="why">{t(`round.why.${why}`)}</p>{/if}
        {#if item && at && asker && !timeUp}
          {#key item.key}
            {#if item.requestId}
              <PermissionActions {store} node={asker} {guard} onanswer={report(entry.id)} />
            {:else if item.kind === 'question'}
              <Question {store} node={at.node} session={at.session} {guard} onanswer={report(entry.id)} />
            {/if}
          {/key}
        {/if}
      {/key}
    {:else}
      <h2 bind:this={heading} tabindex="-1">{t('round.end')}</h2>
      <p class="why">{endLine(left)}</p>
      <div class="nav end">
        {#if left}<button type="button" onclick={() => round && go(resume(round))}>{t('round.resume')}</button>{/if}
        <button type="button" onclick={() => onexit(false)}>{t('round.close')}</button>
      </div>
    {/if}
  </div>
{/if}

<style>
  .nav { display: flex; align-items: center; gap: 6px; margin: 0 0 10px; }
  .nav.end { margin: 10px 0 0; }
  .pos { flex: 1; font: 700 12px/1 var(--f-mono); color: var(--orange); font-variant-numeric: tabular-nums; }
  button {
    font: 600 12px/1 var(--f-ui); padding: 7px 10px; border: 1px solid var(--rule); border-radius: 6px;
    background: transparent; color: var(--ink); cursor: pointer; transition: background-color 150ms ease-out;
  }
  button:hover:not(:disabled) { background: var(--raised); }
  button:disabled { opacity: .5; cursor: default; }
  /* Room for the focus ring, which is drawn inside: the text stays aligned with the rest. */
  h2 { margin: 0 -7px; padding: 4px 7px; font: 600 13px/1.4 var(--f-ui); color: var(--ink); }
  .who { margin: 2px 0 0; font: 12px/1.35 var(--f-ui); color: var(--soft); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .ask { margin: 6px 0 4px; color: var(--ink); }
  code { display: block; margin: 6px 0 10px; white-space: pre-wrap; user-select: text; max-height: 180px; overflow: auto; font: 13px/1.4 var(--f-mono); color: var(--text); }
  .over { margin: 6px 0; padding: 6px 8px; border: 1px solid var(--orange); border-radius: 6px; font: 12px/1.4 var(--f-ui); color: var(--ink); }
  .why { margin: 6px 0; font: 12px/1.4 var(--f-ui); color: var(--soft); }
  q { display: block; font: 12px/1.4 var(--f-ui); color: var(--ink); white-space: pre-wrap; user-select: text; -webkit-user-select: text; }
  .sr { position: absolute; width: 1px; height: 1px; margin: -1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  @media (prefers-reduced-motion: reduce) { button { transition: none; } }
</style>
