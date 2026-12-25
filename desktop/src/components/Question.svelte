<script lang="ts">
  import { tick } from 'svelte';
  import type { Node, SessionTree } from '$contract/desk-api';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { questionView } from '$lib/desk/derive';
  import { t } from '$lib/i18n';
  import { guarded, sourceOf, IGNORED_SIGN_MS, type OpenGuard } from '$lib/desk/open-guard';

  /** `guard` is set while the pill opened by itself or in a round. Elsewhere only a question that just arrived is guarded. */
  let { store, node, session, guard, onanswer }: {
    store: DeskStore; node: Node; session: SessionTree; guard?: OpenGuard | null;
    /** The round follows its answer: on its way, sent, or not sent. */
    onanswer?: (state: 'sending' | 'sent' | 'failed') => void;
  } = $props();

  const view = $derived(questionView(node.attention));
  const detail = $derived(node.attention?.detail ?? '');
  // The daemon says what it can type into this session (an old one says nothing: nothing to click).
  const canChoose = $derived(session.capabilities?.choose === true);
  const canWrite = $derived(canChoose && session.capabilities?.chooseText === true);
  const reply = $derived(store.replies[node.id]);
  /** The person's answer to the question on screen. */
  const mine = $derived(view && reply?.question === view.question && reply.detail === detail ? reply : null);
  /** Words written for a question that is no longer the one on screen: shown, never sent by themselves. */
  const stranded = $derived(!mine && reply?.status === 'writing' && reply.text.trim() ? reply : null);
  // One answer per question: after a click the rows stay still.
  const locked = $derived(!!mine && mine.status !== 'writing');
  const text = $derived(mine?.text ?? '');
  const elsewhere = $derived(t(session.surface === 'desktop' ? 'question.answerInApp' : session.surface === 'editor' ? 'question.answerInEditor' : 'question.answerInTerminal'));

  /** The row whose click the guard ignored: it shows the sign for a moment. */
  let ignoredRow = $state<number | null>(null);
  let ignoredTimer: ReturnType<typeof setTimeout> | undefined;
  function ignored(n: number) {
    ignoredRow = n;
    clearTimeout(ignoredTimer);
    ignoredTimer = setTimeout(() => (ignoredRow = null), IGNORED_SIGN_MS);
  }
  $effect(() => () => clearTimeout(ignoredTimer));

  // Words typed by the person (no event) are deliberate: only the time rule applies to them.
  function answer(a: { option: number } | { text: string }, e?: { detail: number }) {
    const row = 'option' in a ? a.option : 0;
    guarded(guard ?? store.arrivalOf(node.id), e ? sourceOf(e) : 'keyboard', () => ignored(row), () => {
      if (!view || locked) return;
      const report = onanswer;
      const from = document.activeElement as HTMLElement | null;
      report?.('sending');
      void store.answerQuestion(node.id, view.question, detail, a).then(async (sent) => {
        report?.(sent ? 'sent' : 'failed');
        // Off while it was sending, the row let the focus go.
        await tick();
        if (!sent && document.activeElement === document.body) from?.focus();
      });
    });
  }

  function send(e?: Event) {
    e?.preventDefault();
    if (text.trim() && !locked) answer({ text: text.trim() });
  }
</script>

{#snippet line(n: number, label: string, description: string)}
  <span class="n">{n}</span>
  <span class="body"><b>{label}</b>{#if description}<span class="desc">{description}</span>{/if}</span>
{/snippet}

{#if view}
  <ol class="options" aria-label={t('question.optionsLabel')}>
    {#each view.options as o (o.n)}
      <li>
        {#if canChoose && o.n <= 9}
          <button type="button" class="row" class:ignored={ignoredRow === o.n} title={t('question.chooseTitle', { n: o.n })} disabled={locked} onclick={(e) => answer({ option: o.n }, e)}>
            {@render line(o.n, o.label, o.description)}
          </button>
        {:else}
          <div class="row">{@render line(o.n, o.label, o.description)}</div>
        {/if}
      </li>
    {/each}
    {#if canWrite}
      <li>
        <form class="row own" class:off={locked || !!stranded} onsubmit={send}>
          <span class="n">{view.options.length + 1}</span>
          <textarea value={text} rows={text.length > 40 || text.includes('\n') ? 3 : 1} maxlength="4000" disabled={locked || !!stranded}
            placeholder={t('question.ownPlaceholder')} aria-label={t('question.ownLabel')}
            oninput={(e) => view && store.writeReply(node.id, view.question, detail, e.currentTarget.value)}
            onkeydown={(e) => {
              // Enter sends, Shift+Enter is a new line.
              if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) send(e);
            }}></textarea>
          {#if text.trim()}<button type="submit" class="send" disabled={locked}>{t('question.send')}</button>{/if}
        </form>
      </li>
    {/if}
  </ol>
  <p class="sr" role="status" aria-live="polite">{ignoredRow !== null ? t('question.ignored') : ''}</p>
  {#if view.clipped}<p class="hint">{t('question.clipped')}</p>{/if}
  {#if mine?.status === 'sending'}
    <p class="hint" role="status">{t('question.sending')}</p>
  {:else if mine?.status === 'sent'}
    <p class="note" role="status">{t('question.sent')}</p>
  {:else}
    <!-- The daemon's reason is technical and in English: it stays in the tooltip. -->
    {#if mine?.error !== undefined}<p class="note err" role="status" title={mine.error}>{t('question.notSent')}</p>{/if}
    <p class="hint">{canChoose ? t('question.oneClick') : elsewhere}</p>
  {/if}
{:else if node.attention?.kind === 'question' || node.attention?.kind === 'input'}
  <p class="hint">{elsewhere}</p>
{/if}
{#if stranded}
  <div class="stranded" role="status">
    <p>{view ? t('question.strandedChanged') : t('question.stranded')}</p>
    <q>{stranded.text}</q>
    {#if view && canWrite}
      <button type="button" class="send" onclick={() => view && store.writeReply(node.id, view.question, detail, stranded.text)}>{t('question.reuse')}</button>
    {/if}
    <button type="button" class="send" onclick={() => store.dropReply(node.id)}>{t('question.drop')}</button>
  </div>
{/if}

<style>
  /* Plain rows with a hairline between them: the row is the button. */
  .options { list-style: none; margin: 4px 0; padding: 0; }
  li + li { border-top: 1px solid var(--rule); }
  .row {
    display: flex; gap: 10px; align-items: baseline; box-sizing: border-box; width: 100%; padding: 8px 6px;
    border: 0; border-radius: 6px; background: transparent; color: var(--ink); text-align: left; font: 12px/1.35 var(--f-ui);
  }
  button.row { cursor: pointer; transition: background-color 150ms ease-out; }
  button.row:hover:not(:disabled) { background: var(--raised); }
  button.row:disabled { opacity: .5; cursor: default; }
  button:focus-visible, .own:focus-within { outline: 2px solid var(--focus); outline-offset: -2px; }
  .n { flex: none; min-width: 1.2em; font: 700 12px/1.35 var(--f-mono); color: var(--soft); }
  .body { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; overflow-wrap: anywhere; }
  .desc { color: var(--text); }
  textarea { flex: 1; min-width: 0; margin: 0; padding: 0; border: 0; outline: none; resize: none; background: transparent; color: var(--ink); font: inherit; }
  /* The row carries the focus ring, not the field inside it (the pill rings every focused element). */
  .own textarea:focus-visible { outline: none; }
  textarea::placeholder { color: var(--muted); }
  .own.off { opacity: .5; }
  .send {
    flex: none; align-self: center; padding: 4px 8px; border: 1px solid var(--rule); border-radius: 6px;
    background: transparent; color: var(--ink); font: 600 12px/1.2 var(--f-ui); cursor: pointer;
  }
  .send:hover:not(:disabled) { background: var(--raised); }
  .send:disabled { opacity: .5; cursor: default; }
  .stranded { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; margin: 4px 0 0; }
  .stranded p { flex-basis: 100%; margin: 0; font: 11px/1.4 var(--f-mono); color: var(--soft); }
  .stranded q { flex-basis: 100%; font: 12px/1.4 var(--f-ui); color: var(--ink); overflow-wrap: anywhere; white-space: pre-wrap; user-select: text; -webkit-user-select: text; }
  .hint { margin: 4px 0 0; font: 11px/1.4 var(--f-mono); color: var(--muted); }
  .note { margin: 4px 0 0; font: 12px/1.4 var(--f-ui); color: var(--ok); }
  .note.err { color: var(--err); overflow-wrap: anywhere; }
  /* An ignored click: a short shake and a ring, so it reads without colour. Reduced motion: the ring only. */
  button.row.ignored { outline: 2px dashed var(--soft); outline-offset: -2px; animation: ignored 260ms ease-out; }
  @keyframes ignored { 20% { transform: translateX(-4px); } 50% { transform: translateX(4px); } 80% { transform: translateX(-2px); } }
  .sr { position: absolute; width: 1px; height: 1px; margin: -1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  @media (prefers-reduced-motion: reduce) { button.row { transition: none; } button.row.ignored { animation: none; } }
</style>
