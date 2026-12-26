<script lang="ts">
  import type { Node, SessionTree } from '$contract/desk-api';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { DeskError } from '$lib/desk/transport';
  import { elapsedMs, formatDuration, recipientNode, sendHelp } from '$lib/desk/derive';
  import { recipientLabel } from '$lib/voice/recipient';
  import { closedLine } from '$lib/desk/closed';
  import { hasOwnAnswers, shortName, stateLine } from '$lib/desk/panel';
  import { folderLabel, nodeName, whereLabel } from '$lib/desk/pill';
  import { canQueue } from '$lib/desk/queued';
  import { features } from '$lib/voice/features';
  import { repeatLine } from '$lib/desk/repeat';
  import { attentionTitle } from '$lib/desk/titles';
  import { t } from '$lib/i18n';
  import { flock, projectId } from '$lib/pixel/flock.svelte';
  import AnswerView from './AnswerView.svelte';
  import Avatar from './Avatar.svelte';
  import BirdPicker from './BirdPicker.svelte';
  import HandoffMenu from './HandoffMenu.svelte';
  import HandoffOrigins from './HandoffOrigins.svelte';
  import PermissionActions from './PermissionActions.svelte';
  import Question from './Question.svelte';
  import QueuedNote from './QueuedNote.svelte';
  import SendHelp from './SendHelp.svelte';
  import TokenTable from './TokenTable.svelte';
  import VersionNote from './VersionNote.svelte';

  let { store, node, session }: { store: DeskStore; node: Node; session: SessionTree } = $props();

  let focusNote = $state('');
  let textNote = $state('');
  let statusLine = $state('');
  let menuOpen = $state(false);
  let detailsOpen = $state(false);
  let whyOpen = $state(false);
  let writing = $state(false);
  let dressing = $state(false);
  let more = $state<HTMLElement>();
  let moreButton = $state<HTMLButtonElement>();

  // A new node: forget the notes of the old one. Only the id counts: every
  // tree brings a new node object for the same agent.
  const nodeId = $derived(node.id);
  $effect(() => {
    void nodeId;
    focusNote = '';
    textNote = '';
    statusLine = '';
    menuOpen = detailsOpen = whyOpen = writing = dressing = false;
  });

  // The recipient, always visible next to the draft (docs/VOICE-PILOT.md).
  // Text for a subagent goes to the session's main agent (its root): the
  // prompt is the main agent's. The draft and the send use `recipient`.
  const recipient = $derived(recipientNode(session, node));
  const toMain = $derived(recipient.id !== node.id);
  const target = $derived(recipientLabel(session, recipient));

  // The draft lives in the store (it outlives this panel and its node) and is
  // the same one the voice dictates into.
  const text = $derived(store.draftFor(recipient.id));
  const d = $derived(store.draft);
  // A draft written for someone else, or one waiting for its recipient to be chosen again.
  const otherDraft = $derived(d && d.text.trim() && (d.nodeId !== recipient.id || d.needsTarget) ? d : null);
  const reported = $derived(d?.handoffs?.length && d.nodeId === recipient.id && !d.needsTarget ? d : null);
  // A draft that reports this session's own answer is not for it.
  const own = $derived(!!otherDraft && store.handoffs.comesFrom(session.key));
  const dictated = $derived(!!d?.dictated && d.nodeId === recipient.id && !d.needsTarget);

  // Reading the answer aloud: separate from the state, with its own stop.
  const reading = $derived(store.readback?.nodeId === node.id && store.readback.state === 'start' ? store.readback : null);
  const previewOnly = $derived(store.answerIsPreview(node.id));
  const canRead = $derived(!previewOnly || !!node.lastMessage);
  const ttsOff = $derived(!!store.voiceStatus && store.voiceStatus.tts !== 'ready');

  // A closed session (session_ended): dimmed, no focus, not a recipient.
  const ended = $derived(!!session.ended);
  // The error it closed with. Reading it takes it out of the tree, not from under the person's eyes.
  const failure = $derived(!ended ? null : node.attention?.kind === 'error' ? node.attention : store.readErrors[node.id]?.attention ?? null);
  // Opening these details reads the error (store.select). One that comes while they are open is
  // read when the person is here: the window may have been left open on it.
  const here = () => store.readError(node);
  // What the send button does, from the daemon's capabilities: send for
  // real, or only copy (the draft stays). Unknown (a 1.0 daemon): "Invia".
  const sendMode = $derived(session.capabilities?.send === true ? 'send' : session.capabilities?.send === false ? 'copy' : 'unknown');

  // “Send when it finishes”: only while the session works and really takes text.
  const queued = $derived(store.queuedFor(session.key));
  const later = $derived(!queued && canQueue(session));

  // One thing to do at a time: while a question or a permission has its own answers, the text field
  // is put away. Never one the person is writing in, and never a draft just dictated.
  const answering = $derived(hasOwnAnswers(node));
  const composing = $derived(!answering || writing || dictated);
  const draftHere = $derived(!!text.trim() || !!otherDraft);
  const short = $derived(shortName(store.sessions, session));
  const help = $derived(sendHelp(store.tree, session));
  // The short ones say what to do now; the long ones explain why, on request.
  const helpNow = $derived(!!help && ['connecting', 'restarted', 'two_runs', 'waiting'].includes(help.key));

  function closeMenu(refocus = false) {
    menuOpen = false;
    if (refocus) moreButton?.focus();
  }
  // The bird is the project's: it is changed from the session, not from a subagent.
  const canDress = $derived(flock.perProject && !node.parentId && !!projectId(session));
  function dressed() {
    dressing = false;
    moreButton?.focus();
  }
  async function askStatus() {
    closeMenu(true);
    statusLine = await store.sayStatus(node.id);
  }
  // A handoff lands on this line and not on a button: the Enter that chose the recipient does nothing here.
  const land = (el: HTMLElement) => { if (reported) el.focus({ preventScroll: true }); };

  const errText = (e: unknown) => (e instanceof DeskError ? e.message : String(e));

  async function focus() {
    closeMenu(true);
    focusNote = '';
    try {
      const r = await store.transport.focus(node.id);
      focusNote =
        r.outcome === 'focused' ? t('inspector.focusDone', { target: r.name || t(`focusKind.${r.target.kind}`) })
        : r.outcome === 'deepLink' ? t('inspector.focusDeepLink')
        : r.outcome === 'ambiguous' ? t('inspector.focusAmbiguous', { target: r.name || t(`focusKind.${r.target.kind}`) })
        : r.outcome === 'noWindow' ? t('inspector.focusNoWindow', { target: t(`focusKind.${r.target.kind}`) })
        : t('inspector.focusNotNative');
    } catch (e) {
      focusNote = t('inspector.focusFailed', { error: errText(e) });
    }
  }

  async function send(e: SubmitEvent) {
    e.preventDefault();
    if (!text.trim() || store.sending) return;
    textNote = '';
    const r = await store.sendDraft();
    switch (r.kind) {
      case 'sent': textNote = t('inspector.sent', { target: r.target }); break;
      // Not sent: copied, said so, the draft stays. Never pasted into the
      // window in front (AGENTS.md: no foreground fallback).
      case 'copied': textNote = sendMode === 'copy' ? t('inspector.copiedOnly') : t('inspector.sentFallback'); break;
      case 'unconfirmed': textNote = t('inspector.sentCheck'); break;
      case 'copyFailed': textNote = t('inspector.copyFailed'); break;
      case 'needsTarget': textNote = t('inspector.draftGone'); break;
      case 'failed': textNote = t('inspector.sendFailed', { error: r.error }); break;
    }
  }

  async function sendLater() {
    textNote = '';
    const r = await store.queueDraft();
    if (r !== 'queued') textNote = r === 'needsTarget' ? t('inspector.draftGone') : t(`queued.not.${r}`);
  }

  function discard() {
    store.clearDraft();
    textNote = '';
    writing = false;
  }
</script>

<svelte:window onkeydown={here} onpointerdown={(e) => { if (menuOpen && !more?.contains(e.target as HTMLElement)) closeMenu(); }} />

<aside class="inspector" onpointerenter={here} aria-label={t('inspector.panel', { name: nodeName(session, node) })}>
  <header>
    <Avatar {node} {session} now={store.serverNow} size={60} note={!!queued && node.id === recipient.id} speaking={!!store.speaking[node.id]} />
    <div class="head">
      <h2 title={node.title}>{nodeName(session, node)}</h2>
      <p><span class="dot {ended ? 'idle' : node.state}"></span><span>{whereLabel(session)} · {ended ? closedLine(node, !!failure, store.serverNow) : stateLine(node, store.serverNow)}</span></p>
    </div>
    <!-- svelte-ignore a11y_no_static_element_interactions: Esc closes the menu, not the pill -->
    <div class="more" bind:this={more}
      onkeydown={(e) => { if (e.key === 'Escape' && menuOpen) { e.stopPropagation(); closeMenu(true); } }}
      onfocusout={(e) => { if (menuOpen && e.relatedTarget && !more?.contains(e.relatedTarget as HTMLElement)) closeMenu(); }}>
      <button type="button" class="icon" bind:this={moreButton} aria-label={t('inspector.more')} title={t('inspector.more')} aria-expanded={menuOpen} onclick={() => (menuOpen = !menuOpen)}>
        <svg viewBox="0 0 16 16" width="16" height="16" fill="currentColor" aria-hidden="true"><circle cx="3" cy="8" r="1.4" /><circle cx="8" cy="8" r="1.4" /><circle cx="13" cy="8" r="1.4" /></svg>
      </button>
      <button type="button" class="icon" aria-label={t('app.close')} title={t('app.close')} onclick={() => store.select(null)}>
        <svg viewBox="0 0 16 16" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" aria-hidden="true"><path d="M4 4l8 8M12 4l-8 8" /></svg>
      </button>
      {#if menuOpen}
        <div class="pop" role="group" aria-label={t('inspector.more')}>
          {#if !ended}<button type="button" onclick={focus}>{t('inspector.focus')}</button>{/if}
          <HandoffMenu {store} {node} {session} ondone={() => closeMenu(true)} />
          {#if features.reading && !reading}
            <button type="button" onclick={() => { closeMenu(true); void store.readAnswer(node.id); }} disabled={!canRead || ttsOff} title={ttsOff ? t('voice.ttsUnavailable') : t('inspector.readTitle')}>
              {previewOnly ? t('inspector.readPreview') : t('inspector.read')}
            </button>
          {/if}
          <button type="button" onclick={askStatus} title={features.reading && ttsOff ? t('voice.statusWritten') : undefined}>{t('inspector.statusAsk')}</button>
          {#if canDress}<button type="button" onclick={() => { closeMenu(); dressing = true; }}>{t('birds.change')}</button>{/if}
        </div>
      {/if}
    </div>
  </header>
  {#if dressing && canDress}<BirdPicker {session} ondone={dressed} />{/if}

  {#if node.state === 'needs_attention' && node.attention}
    <section class="attention" aria-label="{t('inspector.attention')} · {t(`attention.${node.attention.kind}`)}">
      <h3>{attentionTitle(store.tree, node)}</h3>
      {#if node.attention.kind === 'question' || node.attention.kind === 'input'}
        <Question {store} {node} {session} />
      {:else}
        {#if node.attention.detail}<code class:words={node.attention.kind === 'error'}>{node.attention.detail}</code>{/if}
        {#if store.replies[node.id]}<Question {store} {node} {session} />{/if}
      {/if}
      {#if node.attention.context && node.attention.kind !== 'question'}<p class="ctx">{node.attention.context}</p>{/if}
      <PermissionActions {store} {node} />
    </section>
  {:else}
    {#if failure}
      <section class="attention" aria-label={t('attention.error')}>
        <h3>{attentionTitle(store.tree, { ...node, attention: failure })}</h3>
        {#if failure.detail}<code class="words">{failure.detail}</code>{/if}
        {#if failure.context}<p class="ctx">{failure.context}</p>{/if}
      </section>
    {/if}
    <!-- Words written for a question that is gone stay here until the person drops them. -->
    {#if store.replies[node.id]}<div><Question {store} {node} {session} /></div>{/if}
    <PermissionActions {store} {node} />
    {#if node.state === 'working' && node.activity}
      <p class="doing">{node.activity.tool}{node.activity.detail ? ` · ${node.activity.detail}` : ''}</p>
    {:else if node.state !== 'working' && (!failure || node.lastMessage)}
      <AnswerView {store} {node} {session} plain />
    {/if}
  {/if}
  {#if node.repeat}<p class="say">{repeatLine(node.repeat)}</p>{/if}

  {#if features.reading && reading}
    <div class="line">
      <p class="say" role="status">{reading.preview ? t('inspector.readingPreview') : t('inspector.reading')}</p>
      <button type="button" class="stop" onclick={() => store.stopSpeaking()}>{t('inspector.stop')}</button>
    </div>
  {:else if store.readback?.nodeId === node.id && store.readback.state === 'stopped'}<p class="say">{t('inspector.readStopped')}</p>{/if}
  {#if statusLine}<p class="say" role="status">{statusLine}</p>{/if}
  {#if focusNote}<p class="say" role="status">{focusNote}</p>{/if}

  {#if ended}
    <p class="say" role="status">{t('session.endedNoSend')}</p>
  {:else}
    {#if queued}<QueuedNote {store} msg={queued} here />{/if}
    {#if !composing && draftHere}
      <div class="line draft">
        <p tabindex="-1" use:land>
          {#if otherDraft?.target && otherDraft.nodeId !== recipient.id}{t('inspector.draftWaitingFor', { target: otherDraft.target })}
          {:else if reported}<HandoffOrigins {store} draft={reported} title />
          {:else}{t('inspector.draftWaiting')}{/if}
        </p>
        <button type="button" onclick={() => (writing = true)}>{t('inspector.draftOpen')}</button>
      </div>
    {:else if composing}
      <div class="compose">
        {#if otherDraft}
          <div class="other" role="status">
            <p>
              {#if otherDraft.nodeId === recipient.id}{t('inspector.draftNeedsTargetFor', { target })}
              {:else if !otherDraft.nodeId || !otherDraft.target}{t('inspector.draftNeedsTarget')}
              {:else}{t('inspector.draftOther', { target: otherDraft.target })}{/if}
            </p>
            <q>{otherDraft.text}</q>
            {#if own}<p>{t('handoff.sameSession')}</p>{/if}
            <button type="button" onclick={() => store.retarget(recipient.id, target)} disabled={store.sending || own}>
              {otherDraft.nodeId === recipient.id ? t('inspector.draftConfirmTarget') : t('inspector.draftUseHere')}
            </button>
            <button type="button" onclick={discard} disabled={store.sending}>{t('inspector.draftDiscard')}</button>
          </div>
        {:else}
          <!-- The whole name when the short one is not enough to be sure who receives it. -->
          {#if toMain}<p class="say">{t('inspector.sendToMain', { target: short ?? target })}</p>
          {:else if !short || dictated}<p class="say">{t('inspector.sendTo', { target })}</p>{/if}
          {#if dictated}<p class="say dictated">{t('voice.draftFrom')}</p>{/if}
          {#if reported}<HandoffOrigins {store} draft={reported} />{/if}
          <form class="send" class:reported={!!reported} onsubmit={send}>
            <textarea value={text} disabled={store.sending} aria-busy={store.sending} maxlength="4000" rows={reported ? 9 : text.length > 60 ? 3 : 1}
              placeholder={t('inspector.sendPlaceholder', { target: short ?? folderLabel(session) })} aria-label={t('inspector.sendText', { target })}
              onfocus={() => (writing = true)}
              onblur={() => { if (!text.trim()) writing = false; }}
              oninput={(e) => store.setDraft(recipient.id, target, e.currentTarget.value)}
              onkeydown={(e) => {
                // Enter sends (an explicit action), Shift+Enter is a new line.
                if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
                  e.preventDefault();
                  e.currentTarget.form?.requestSubmit();
                }
              }}></textarea>
            <button type="submit" class="primary" data-once disabled={store.sending || !text.trim()} data-mode={sendMode}>
              {store.sending ? t('inspector.sending') : sendMode === 'copy' ? t('inspector.copy') : t('inspector.send')}
            </button>
            {#if text.trim()}
              <div class="btns">
                <!-- First, so it stays put: the other one goes away when the turn ends, and a click on its way there must not discard. -->
                <button type="button" class="ghost" onclick={discard} disabled={store.sending}>{t('inspector.discard')}</button>
                {#if later}<button type="button" onclick={sendLater} disabled={store.sending} title={t('queued.buttonTitle', { target })}>{t('queued.button')}</button>{/if}
              </div>
            {/if}
          </form>
          {#if helpNow || whyOpen}<SendHelp {store} {session} />
          {:else if help && help.key !== 'inbox'}
            <p class="say">{t('inspector.copyWhy')} <button type="button" class="link" onclick={() => (whyOpen = true)}>{t('inspector.why')}</button></p>
          {/if}
        {/if}
      </div>
    {/if}
    {#if textNote}<p class="say" role="status">{textNote}</p>{/if}
  {/if}

  <details class="info" bind:open={detailsOpen}>
    <summary>
      <svg viewBox="0 0 10 10" width="10" height="10" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 1.5L7 5L3 8.5" /></svg>
      {t('inspector.title')}
    </summary>
    {#if detailsOpen}
      <div class="infobody">
        <dl>
          <dt>{t('inspector.agentType')}</dt>
          <dd>{t(`role.${node.role}`)} · {node.agentType}</dd>
          <dt>{node.endedAt ? t('inspector.duration') : t('inspector.running')}</dt>
          <dd>{formatDuration(elapsedMs(node, store.serverNow))}</dd>
          {#if node.model}
            <dt>{t('inspector.model')}</dt>
            <dd>{node.model}</dd>
          {/if}
          {#if !ended}
            <dt>{t('inspector.recipient')}</dt>
            <dd>{target}</dd>
          {/if}
        </dl>
        {#if node.state === 'working' || node.state === 'needs_attention'}<AnswerView {store} {node} {session} />{/if}
        <TokenTable tokens={node.tokens} />
        <VersionNote tested={session.versionTested} list={store.tree?.server.claudeTested} />
        {#if help?.key === 'inbox'}<SendHelp {store} {session} />{/if}
      </div>
    {/if}
  </details>
</aside>

<style>
  .inspector { display: flex; flex-direction: column; gap: 14px; padding: 12px; background: var(--ground); border: 1px solid var(--sheet-edge); }
  header { display: flex; gap: 12px; align-items: center; }
  .head { flex: 1; min-width: 0; }
  h2 { margin: 0; font: 600 15px/1.3 var(--f-ui); color: var(--ink); overflow: hidden; text-overflow: ellipsis; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; }
  header p { display: flex; align-items: baseline; gap: 6px; margin: 4px 0 0; font: 12px/1.3 var(--f-ui); color: var(--soft); }
  .dot { flex: none; width: 7px; height: 7px; background: var(--muted); }
  .dot.working { background: var(--ok); }
  .dot.needs_attention { background: var(--orange); }
  .dot.completed { background: var(--done); }
  /* The panel's buttons are quiet, like the question's rows: a hairline, filled only under the pointer. */
  button { font: 600 12px/1 var(--f-ui); padding: 7px 10px; border: 1px solid var(--rule); border-radius: 6px; background: transparent; color: var(--ink); cursor: pointer; transition: background-color 150ms ease-out; }
  button:hover:not(:disabled) { background: var(--raised); }
  button:focus-visible, summary:focus-visible, textarea:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  button:disabled { opacity: .5; cursor: default; }
  .more { position: relative; align-self: flex-start; display: flex; }
  .icon { display: grid; place-items: center; width: 28px; height: 28px; padding: 0; border-color: transparent; color: var(--soft); }
  .pop {
    position: absolute; z-index: 2; top: 32px; right: 0; width: 240px; max-height: min(320px, 60vh); overflow-y: auto; box-sizing: border-box;
    display: flex; flex-direction: column; padding: 4px; background: var(--raised); border: 1px solid var(--edge); border-radius: 10px; box-shadow: 0 8px 24px #0008;
  }
  .pop > button, .pop > :global(.menu > button) { width: 100%; padding: 9px 10px; border: 0; border-radius: 6px; background: transparent; color: var(--ink); text-align: left; font: 500 13px/1.2 var(--f-ui); }
  .pop > button:hover:not(:disabled), .pop > :global(.menu > button:hover) { background: var(--rule); }
  .pop > button:focus-visible, .pop > :global(.menu > button:focus-visible) { outline-offset: -2px; }
  .pop > :global(.menu > p), .pop > :global(.menu > .picker) { padding: 6px 10px; }
  h3 { margin: 0 0 8px; font: 600 15px/1.35 var(--f-ui); color: var(--ink); overflow-wrap: anywhere; }
  code { display: block; padding: 10px; border-radius: 6px; background: var(--term); color: var(--text); font: 12px/1.35 var(--f-mono); white-space: pre-wrap; word-break: break-all; }
  code.words { word-break: normal; overflow-wrap: anywhere; } /* a sentence, not a command */
  .ctx { margin: 6px 0 10px; font: 11px/1.3 var(--f-mono); color: var(--soft); overflow-wrap: anywhere; }
  .doing { margin: 0; font: 12px/1.4 var(--f-mono); color: var(--soft); overflow-wrap: anywhere; }
  .say { margin: 0; font: 12px/1.4 var(--f-ui); color: var(--soft); overflow-wrap: anywhere; }
  .dictated { color: var(--orange); }
  .line { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
  .line p { flex: 1; min-width: 0; }
  .draft { padding-top: 12px; border-top: 1px solid var(--line); }
  .draft p { margin: 0; font: 12px/1.4 var(--f-ui); color: var(--text); overflow-wrap: anywhere; }
  .draft p:focus { outline: none; }
  .stop { border-color: var(--orange); color: var(--orange); }
  .compose { display: flex; flex-direction: column; gap: 8px; }
  .send { display: flex; flex-wrap: wrap; gap: 6px; align-items: flex-end; }
  textarea { flex: 1; min-width: 0; min-height: 36px; box-sizing: border-box; resize: none; font: 13px/1.4 var(--f-ui); padding: 8px 10px; background: var(--term); border: 1px solid var(--rule); color: var(--ink); border-radius: 6px; }
  textarea::placeholder { color: var(--muted); }
  textarea:focus-visible { outline-offset: -1px; }
  .primary { min-height: 36px; padding: 0 14px; background: var(--main); border-color: var(--main); color: var(--on-main); }
  .primary:hover:not(:disabled) { background: var(--main-hover); }
  .primary:disabled { opacity: 1; background: transparent; border-color: var(--rule); color: var(--soft); }
  .btns { flex-basis: 100%; display: flex; flex-wrap: wrap; gap: 6px; }
  .reported textarea { flex-basis: 100%; }
  .reported .primary { order: 1; margin-left: auto; }
  .reported .btns { flex: 1; }
  .ghost { border-color: transparent; color: var(--soft); }
  .link { padding: 0; border: 0; font: inherit; color: var(--ink); text-decoration: underline; text-underline-offset: 2px; }
  .link:hover:not(:disabled) { background: transparent; }
  .other { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; }
  .other p { margin: 0; flex-basis: 100%; font: 12px/1.4 var(--f-ui); color: var(--text); overflow-wrap: anywhere; }
  .other q { flex-basis: 100%; max-height: 8em; overflow-y: auto; white-space: pre-wrap; font: 12px/1.4 var(--f-ui); color: var(--ink); overflow-wrap: anywhere; }
  .info { padding-top: 10px; border-top: 1px solid var(--line); }
  summary { display: flex; align-items: center; gap: 6px; width: fit-content; list-style: none; cursor: pointer; font: 500 12px/1.4 var(--f-ui); color: var(--soft); }
  summary::-webkit-details-marker { display: none; }
  .info[open] summary svg { transform: rotate(90deg); }
  .infobody { display: flex; flex-direction: column; gap: 12px; margin-top: 10px; }
  dl { display: grid; grid-template-columns: auto 1fr; gap: 5px 12px; margin: 0; font: 12px/1.3 var(--f-ui); }
  dt { color: var(--soft); }
  dd { margin: 0; color: var(--ink); min-width: 0; overflow-wrap: anywhere; }
  @media (prefers-reduced-motion: reduce) { button { transition: none; } }
</style>
