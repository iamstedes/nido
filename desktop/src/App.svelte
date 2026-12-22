<script lang="ts">
  import { untrack } from 'svelte';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { localePref, t } from '$lib/i18n';
  import Pill from './components/Pill.svelte';
  import CompactView from './components/CompactView.svelte';
  import SessionCard from './components/SessionCard.svelte';
  import SilentRun from './components/SilentRun.svelte';
  import Welcome from './components/Welcome.svelte';
  import Inspector from './components/Inspector.svelte';
  import SettingsPanel from './components/SettingsPanel.svelte';
  import NewSession from './components/NewSession.svelte';
  import QueuedNote from './components/QueuedNote.svelte';
  import Today from './components/Today.svelte';
  import PttButton from './components/PttButton.svelte';
  import HandoffTray from './components/HandoffTray.svelte';
  import { StillPointer } from '$lib/desk/still-pointer';
  import { IGNORED_SIGN_MS } from '$lib/desk/open-guard';
  import Trial from './components/Trial.svelte';

  let { store, select = '' }: { store: DeskStore; select?: string } = $props();

  // The page and the core follow the language of the interface.
  $effect(() => {
    const lang = localePref.current;
    if (typeof document !== 'undefined') document.documentElement.lang = lang;
    void store.transport.setLanguage?.(lang).catch((e) => console.warn('language', e));
  });

  // ?select=…: select a node once it shows up ("waiting": the first one that needs you).
  let pending = $state(untrack(() => select));
  $effect(() => {
    if (!pending || !store.tree) return;
    const id = pending === 'waiting' ? store.waiting[0]?.id : pending;
    if (id && store.selectedNode?.node.id !== id && store.tree.sessions.some((s) => s.nodes.some((n) => n.id === id))) {
      store.selected = id;
      pending = '';
    }
  });

  const pill = $derived(store.view === 'pill');
  function cycleView(e: KeyboardEvent) {
    if (!e.ctrlKey || !e.shiftKey || e.altKey || e.metaKey || e.code !== 'KeyL' || e.repeat) return;
    e.preventDefault();
    if (pill) store.collapsePill++;
    else store.setView('pill');
  }

  // In every view: a held Enter presses a button once, not again and again on whatever takes its place…
  function pressOnce(e: KeyboardEvent) {
    if (e.key === 'Enter' && e.repeat && e.target instanceof HTMLButtonElement) e.preventDefault();
  }
  // …and a click never lands on something that just came under a still pointer (still-pointer.ts).
  const still = new StillPointer<Element>();
  const controlAt = (e: Event) => (e.target instanceof Element ? e.target.closest('button, a, summary, [role="button"]') : null);
  const watch = (e: PointerEvent) => still.point(e.clientX, e.clientY, controlAt(e));
  function onlyPointed(e: MouseEvent) {
    const control = controlAt(e);
    if (!control || e.detail === 0) return;
    if (still.allows(e.clientX, e.clientY, control, control.hasAttribute('data-once'))) return;
    e.preventDefault();
    e.stopPropagation();
    // Not silent, like the other ignored clicks: a ring for a moment.
    const ring = { outline: '2px dashed currentColor', outlineOffset: '-2px' };
    control.animate([ring, ring], IGNORED_SIGN_MS);
  }

  const waiting = $derived(store.waiting.length);
  const conn = $derived(store.connection);
  const connText = $derived(
    conn.state === 'connected'
      ? t('connection.connected')
      : conn.state === 'connecting'
        ? t('connection.connecting')
        : t('connection.disconnected'),
  );
  // The bar has room for a few words only: the countdown and the error go in the tooltip.
  const connTitle = $derived(
    conn.state === 'disconnected'
      ? t('connection.disconnectedRetry', { s: Math.ceil((conn.retryInMs ?? 1000) / 1000) })
      : connText,
  );
  const sel = $derived(store.selectedNode);

  // One line under the bar for the voice: listening, a dictation error, or speaking about the project.
  const voiceLine = $derived.by(() => {
    const l = store.listening;
    if (l?.state === 'start') return { cls: 'on', text: t('voice.listening') };
    if (l?.state === 'error') return { cls: 'err', text: l.message ? t('voice.listeningError', { error: l.message }) : t('voice.sttUnavailable') };
    if (store.speakingProject) return { cls: 'on', text: t('voice.speakingProject') };
    if (store.voiceNote) return { cls: store.voiceNote.ok ? '' : 'err', text: store.voiceNote.text };
    return null;
  });
  // A dictation error goes away by itself after a while.
  $effect(() => {
    const l = store.listening;
    if (l?.state !== 'error') return;
    const id = setTimeout(() => { if (store.listening === l) store.listening = null; }, 6000);
    return () => clearTimeout(id);
  });
  // The outcome of a send said aloud stays for a while.
  $effect(() => {
    const n = store.voiceNote;
    if (!n) return;
    const id = setTimeout(() => { if (store.voiceNote === n) store.voiceNote = null; }, 8000);
    return () => clearTimeout(id);
  });
  const orphan = $derived(store.orphanDraft);

  // An open panel takes the whole space under the header: a short window has no
  // room for the session list too. Picking a recipient by voice needs the list.
  const panelOpen = $derived(store.settingsOpen || store.newSessionOpen || store.todayOpen || !!sel);
  const covered = $derived(panelOpen && !store.choose.length && store.view !== 'compact');
  // A hidden list gets no pointerleave: do not leave its order frozen.
  $effect(() => {
    if (covered) untrack(() => (store.holdOrder = false));
  });
  function showList() {
    store.settingsOpen = store.newSessionOpen = store.todayOpen = false;
    store.select(null);
  }

  // Compact view: the window follows the deck's height.
  let deckEl = $state<HTMLElement>();
  $effect(() => {
    if (store.view !== 'compact' || !deckEl) return;
    const el = deckEl;
    const ro = new ResizeObserver(() => void store.transport.fit(el.getBoundingClientRect().height).catch(() => {}));
    ro.observe(el);
    return () => ro.disconnect();
  });
</script>

<svelte:window onkeydown={(e) => { pressOnce(e); cycleView(e); }} onclickcapture={onlyPointed} onpointermovecapture={watch} onpointerovercapture={watch} />
{#if pill}
  <Pill {store} dictationError={store.listening?.state === 'error' ? voiceLine?.text ?? '' : ''}>{@render content()}</Pill>
{:else}
  <div class="deck {store.view}" class:waiting={waiting > 0} bind:this={deckEl}>
    {@render content()}
  </div>
{/if}

{#snippet content()}
  <header class="bar" data-tauri-drag-region={pill ? undefined : true}>
    <span class="brand" data-tauri-drag-region={pill ? undefined : true}>{t('app.title')}</span>
    {#if waiting > 0}
      {@const count = t(waiting === 1 ? 'app.waitingCount' : 'app.waitingCountPlural', { n: waiting })}
      {#if covered}
        <!-- The panel hides the list: this is the way back to who is waiting. -->
        <button class="badge back" title={t('app.showWaiting')} onclick={showList}>{count}</button>
      {:else}
        <span class="badge" data-tauri-drag-region={pill ? undefined : true}>{count}</span>
      {/if}
    {/if}
    <span class="conn {conn.state}" title="{connTitle}{conn.error ? ` · ${conn.error}` : ''}" data-tauri-drag-region={pill ? undefined : true}>
      <i></i>{#if conn.state !== 'connected' || store.view === 'expanded'}<span data-tauri-drag-region={pill ? undefined : true}>{connText}</span>{/if}
    </span>
    <span class="spacer" data-tauri-drag-region={pill ? undefined : true}></span>
    <PttButton {store} />
    {#if !pill}
    <button
      title={store.view === 'compact' ? t('app.expanded') : t('app.compact')}
      aria-label={store.view === 'compact' ? t('app.expanded') : t('app.compact')}
      onclick={() => store.setView(store.view === 'compact' ? 'expanded' : 'compact')}
    >{store.view === 'compact' ? '▾' : '▴'}</button>
    {/if}
    {#if store.view !== 'compact'}
      <button title={t('app.today')} aria-label={t('app.today')} aria-pressed={store.todayOpen} onclick={() => { store.todayOpen = !store.todayOpen; if (store.todayOpen) { store.settingsOpen = false; store.newSessionOpen = false; } }}>◷</button>
      <button title={t('app.newSession')} aria-label={t('app.newSession')} class="plus" onclick={() => { store.newSessionOpen = !store.newSessionOpen; if (store.newSessionOpen) { store.settingsOpen = false; store.todayOpen = false; } }}>+</button>
      <button title={t('app.settings')} aria-label={t('app.settings')} onclick={() => { store.settingsOpen = !store.settingsOpen; if (store.settingsOpen) { store.newSessionOpen = false; store.todayOpen = false; } }}>⚙</button>
    {/if}
    {#if store.transport.kind === 'tauri'}
      <button title={t('app.hide')} aria-label={t('app.hide')} onclick={() => store.transport.hide()}>×</button>
    {/if}
  </header>

  {#if voiceLine}
    <p class="voice {voiceLine.cls}" role="status">
      <span>{voiceLine.text}</span>
      {#if store.speakingProject}<button onclick={() => store.stopSpeaking()}>{t('voice.stop')}</button>{/if}
    </p>
  {/if}

  <HandoffTray {store} />

  {#if store.view === 'compact'}
    <CompactView {store} />
  {:else}
    {#if store.choose.length}
      <p class="orphan choose" role="status">
        <span>{t('voice.choose')}</span>
        <button onclick={() => (store.choose = [])}>{t('voice.chooseCancel')}</button>
      </p>
    {/if}
    {#if orphan}
      <p class="orphan" role="status">
        {#if !orphan.nodeId || !orphan.target}{t('inspector.draftNeedsTarget')}
        {:else if store.isEnded(orphan.nodeId)}{t('inspector.draftEnded', { target: orphan.target })}
        {:else if orphan.needsTarget && store.tree?.sessions.some((s) => s.nodes.some((n) => n.id === orphan.nodeId))}{t('inspector.draftNeedsTargetFor', { target: orphan.target })}
        {:else}{t('inspector.draftOrphan', { target: orphan.target })}{/if}
        <q>{orphan.text}</q>
      </p>
    {/if}
    {#each store.returnedQueued as msg (msg.id)}
      <div class="returned"><QueuedNote {store} {msg} /></div>
    {/each}
    {#if store.trial.open}<Trial {store} small={covered} onback={showList} />{/if}
    <div class="body" class:covered>
    <main
      class="list"
      onpointerenter={() => (store.holdOrder = true)}
      onpointerleave={() => (store.holdOrder = false)}
      onfocusin={() => (store.holdOrder = true)}
      onfocusout={(e) => { if (!e.currentTarget.contains(e.relatedTarget as globalThis.Node | null)) store.holdOrder = false; }}
    >
      {#if store.welcome}
        <Welcome {store} step={store.welcome} />
      {/if}
      {#each store.silentRuns as run (run.id)}
        <SilentRun {run} />
      {/each}
      {#each store.sessions as session (session.key)}
        <SessionCard {store} {session} />
      {:else}
        {#if !store.silentRuns.length && !store.welcome}
          <div class="empty">
            <h3>{t('app.emptyTitle')}</h3>
            <p>{t('app.emptyHint')}</p>
            <button type="button" onclick={() => (store.newSessionOpen = true)}>{t('app.newSession')}</button>
          </div>
        {/if}
      {/each}
    </main>
    {#if store.settingsOpen}
      <div class="sheet"><SettingsPanel {store} /></div>
    {:else if store.newSessionOpen}
      <div class="sheet"><NewSession {store} /></div>
    {:else if store.todayOpen}
      <div class="sheet"><Today {store} /></div>
    {:else if sel}
      {#key sel.node.id}
        <div class="sheet"><Inspector {store} node={sel.node} session={sel.session} /></div>
      {/key}
    {/if}
    </div>
  {/if}
{/snippet}

<style>
  .deck {
    height: 100%; box-sizing: border-box; display: flex; flex-direction: column;
    background: var(--panel); border: 1px solid var(--rule); border-radius: 10px; overflow: hidden;
  }
  .deck.waiting { border-color: var(--orange); }
  .deck.compact { height: auto; max-height: 100%; }
  .bar { display: flex; align-items: center; gap: 8px; padding: 6px 8px 6px 12px; border-bottom: 1px solid var(--line); cursor: grab; flex: none; }
  /* One line whatever fits (B4): the name and the badge never wrap; the
     connection text gives way first, down to its dot. */
  .brand { font: 600 14px/1 var(--f-ui); letter-spacing: -.02em; color: var(--ink); white-space: nowrap; flex: none; }
  .badge { padding: var(--tag-pad); border-radius: var(--tag-round); background: var(--tag); color: var(--on-tag); font: 700 11px/1 var(--f-mono); white-space: nowrap; flex: none; }
  .conn { display: flex; align-items: center; gap: 5px; font: 11px/1 var(--f-mono); color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; flex: 0 1 auto; }
  /* The ellipsis needs a box of its own: a flex container's bare text is just cut. */
  .conn span { overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .conn i { width: 6px; height: 6px; background: var(--rule); flex: none; }
  .conn.connected i { background: var(--ok); }
  .conn.connecting i { background: var(--soft); }
  .conn.disconnected { color: var(--err); }
  .conn.disconnected i { background: var(--err); }
  .spacer { flex: 1; align-self: stretch; }
  .bar button {
    width: 24px; height: 22px; padding: 0; background: none; border: 1px solid transparent; color: var(--soft);
    font-size: 13px; line-height: 1; cursor: pointer; border-radius: 4px;
  }
  :global(.panel) .bar { cursor: default; }
  .bar button.plus { font-size: 16px; }
  .bar button:hover { border-color: var(--rule); color: var(--ink); }
  .body { flex: 1; min-height: 0; display: flex; flex-direction: column; position: relative; }
  .list { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; padding: 4px 0; }
  .list > :global(.silent), .list > :global(.welcome) { flex: none; margin: 4px 8px 8px; }
  .orphan { margin: 0; padding: 8px 12px; background: color-mix(in srgb, var(--orange) 12%, transparent); border-bottom: 1px solid var(--orange); font: 12px/1.35 var(--f-ui); color: var(--ink); }
  .returned { flex: none; padding: 8px 8px 0; }
  .choose { display: flex; align-items: center; gap: 8px; }
  .choose span { flex: 1; }
  .choose button { font: 600 11px/1 var(--f-ui); padding: 4px 8px; border: 1px solid var(--edge); border-radius: 4px; background: var(--raised); color: var(--ink); cursor: pointer; }
  .orphan q { display: block; margin-top: 4px; max-height: 6em; overflow-y: auto; white-space: pre-wrap; color: var(--text); overflow-wrap: anywhere; }
  .voice { display: flex; align-items: center; gap: 8px; margin: 0; padding: 5px 12px; border-bottom: 1px solid var(--line); font: 11px/1.3 var(--f-mono); color: var(--soft); flex: none; }
  .voice span { flex: 1; min-width: 0; }
  .voice.on { color: var(--orange); }
  .voice.err { color: var(--err); }
  .voice button { font: 600 11px/1 var(--f-ui); padding: 4px 8px; border: 1px solid var(--edge); border-radius: 4px; background: var(--raised); color: var(--ink); cursor: pointer; }
  .empty { padding: 20px 16px; font: 13px/1.45 var(--f-ui); color: var(--soft); }
  .empty h3 { margin: 0 0 4px; font: 600 15px/1.35 var(--f-ui); color: var(--ink); }
  .empty p { margin: 0 0 12px; }
  .empty button { font: 600 12px/1 var(--f-ui); padding: 10px 14px; border: 1px solid var(--main); border-radius: 6px; background: var(--main); color: var(--on-main); cursor: pointer; }
  .empty button:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .sheet { flex: none; max-height: 62%; overflow-y: auto; border-top: 1px solid var(--rule); padding: 0 8px 8px; background: var(--panel); }
  /* The list stays mounted under the panel, so it keeps its scroll position. */
  .covered .list { visibility: hidden; }
  .covered .sheet { position: absolute; inset: 0; max-height: none; border-top: 0; }
  .sheet > :global(*) { margin-top: 8px; }
  /* A panel's title and its × stay in reach while the rest scrolls. */
  .sheet > :global(* > header) {
    position: sticky; top: 0; z-index: 1; background: var(--ground);
    margin: -12px -12px 0; padding: 12px 12px 8px; border-bottom: 1px solid var(--line);
  }
  .bar button.back { width: auto; height: auto; flex: none; border: 0; border-radius: var(--tag-round); padding: 3px 6px; background: var(--orange); color: var(--on-orange); font: 700 11px/1 var(--f-mono); white-space: nowrap; }
</style>
