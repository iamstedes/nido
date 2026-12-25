<script lang="ts">
  import { folderLabel, whoAsks } from '$lib/desk/pill';
  import { tick, untrack, type Snippet } from 'svelte';
  import { cubicOut } from 'svelte/easing';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { t } from '$lib/i18n';
  import { findNode, pendingQuestion, secondsLeft } from '$lib/desk/derive';
  import { expiryFraction } from '$lib/desk/expiry';
  import { centerPref } from '$lib/desk/center.svelte';
  import { permissionTitle } from '$lib/desk/titles';
  import PermissionActions from './PermissionActions.svelte';
  import Question from './Question.svelte';
  import RequestDetail from './RequestDetail.svelte';
  import Welcome from './Welcome.svelte';
  import Tour from './Tour.svelte';
  import { OpenGuard } from '$lib/desk/open-guard';
  import PillStrip from './PillStrip.svelte';
  import Round from './Round.svelte';
  import { roundItems } from '$lib/desk/round';

  let { store, dictationError, children }: { store: DeskStore; dictationError: string; children: Snippet } = $props();
  // Set in the settings; read here, so a change applies at once.
  const centered = $derived(centerPref.on);
  let dismissed = $state(false);
  let ignoreHover = $state(false);
  let inside = $state(false);
  let keyboard = $state(false);
  let opened = $state(false);
  let wide = $state(false);
  const FINISH_MS = 2000;
  const restHeight = 52;
  let frameHeight = $state(restHeight);
  let strip = $state<HTMLSpanElement>();
  // Two 14px drag margins, border and native padding.
  const stripInset = 38;
  let natural = $state(120);
  let reduce = $state(false);
  let progress = $state(0);
  let hint = $state<{ session: string; own: string } | null>(null);

  // The bidirectional transition reverses in place, even on a quick re-entry.
  // Reveal one surface from the top center without stretching the avatars.
  function reveal(_node: HTMLElement) {
    return {
      duration: reduce ? 0 : 310,
      easing: cubicOut,
      // With reduced motion it runs while the page updates, where state can't change (and the
      // island follows `visible` instead).
      tick: (t: number) => { if (!reduce) progress = t; },
      css: (t: number) => `opacity: ${Math.max(0, Math.min(1, t))}; transform: translateY(${(t - 1) * 10}px)`,
    };
  }
  // «Giro di risposte»: the waiting requests one after the other, in place of the quick panel.
  let rounding = $state(false);
  const askers = $derived(rounding ? 0 : roundItems(store.tree, store.replies).length);
  function leaveRound(showFull: boolean) {
    if (!showFull) return close();
    rounding = false;
    dismissed = false;
    opened = true;
  }
  // The bird that opened the panel (null: the arrow, or it opened by itself): the focus goes back there.
  let opener: string | null = null;
  function open(id: string | null, byKeyboard: boolean) {
    opener = id;
    rounding = false;
    store.show(id);
    dismissed = false;
    opened = true;
    keyboard = byKeyboard;
  }
  // The tree is oldest first. A preview never selects a voice recipient.
  const request = $derived(store.tree?.permissions.find((p) => p.state === 'open'));
  const target = $derived(findNode(store.tree, request?.nodeId ?? null));
  // The first start opens the pill on its card. In the demo it comes before the invented requests;
  // a real request comes before it, and the card is there again after the answer.
  const demoCard = $derived(store.greeting?.step.kind === 'demo' || (store.tour.demo && store.tour.showing === 'offer'));
  const pending = $derived(!demoCard && request && target && store.permissionOf(target.node)?.id === request.id
    ? { request, ...target } : null);
  // An agent's question opens the quick panel like a permission does, once nothing is
  // waiting for a decision. Words typed for a question that went away keep the panel too.
  const asking = $derived(pending || demoCard ? null : pendingQuestion(store.tree) ?? findNode(store.tree, store.strandedReply));
  const greeting = $derived(pending || asking ? null : store.greeting);
  // The first start is over: the offer of the tour takes the place of its card.
  const offer = $derived(!pending && !asking && !greeting && store.tour.showing === 'offer');
  // The countdown of the request in front of the user, drawn on the island's edge.
  const expiry = $derived(!rounding && pending && secondsLeft(pending.request, store.serverNow) > 0
    ? expiryFraction(pending.request, store.serverNow) : null);
  const pinned = $derived(!!store.draft || store.settingsOpen || store.choosingFolder || store.choose.length > 0);
  const notice = $derived(store.pillNoticeUntil > store.localNow);
  const full = $derived(!dismissed && !rounding && (opened || pinned || (notice && !greeting && !offer) || (!!request && !pending && !demoCard)));
  const visible = $derived(!dismissed && (rounding || full || !!pending || !!asking || !!greeting || offer || !!dictationError));
  const showHint = $derived(!!hint && !wide && !visible);
  // Once a name has shown, keep its room until the pointer leaves, so the
  // window does not change height on every gap between two birds.
  let roomy = $state(false);
  $effect(() => {
    if (showHint) roomy = true;
    else if (wide || !inside) roomy = false;
  });
  // Acknowledge only what was visible. A new request or draft may open again.
  const requestId = $derived(request?.id);
  $effect(() => {
    if (requestId) dismissed = false;
  });
  // A new question (another node, or another text) may open the pill again.
  const askingKey = $derived(asking ? `${asking.node.id}\n${asking.node.attention?.title ?? ''}` : '');
  $effect(() => {
    if (askingKey) dismissed = false;
  });
  // So may the next step of the first start.
  const greetingKind = $derived(greeting?.step.kind);
  $effect(() => {
    if (greetingKind || offer) dismissed = false;
  });
  // While the pill opened by itself, an early click on an answer is ignored: it was meant for
  // something else. A new request or question starts the wait again; a panel the person opened
  // (the full view) has no guard. The options count too: a question that keeps its title but
  // changes its options is a new question for the store, so it must wait again.
  const guardKey = $derived(`${pending?.request.id ?? ''}\n${askingKey}\n${asking?.node.attention?.detail ?? ''}`);
  // Booleans and strings only: the tree is a new object on every tick and must not re-arm it.
  const autoOpen = $derived(visible && !full && !rounding && !!(pending || asking));
  const guard = $derived.by(() => {
    guardKey;
    return autoOpen ? new OpenGuard() : null;
  });
  // A derived value is made when it is first read, and only the handlers read this one: without this its
  // clock would start at the first click, which would always be ignored.
  $effect.pre(() => { void guard; });
  type Asker = NonNullable<ReturnType<typeof findNode>>;
  const heading = (a: Asker & { request?: { tool: string } }) =>
    `${folderLabel(a.session)} · ${a.request ? permissionTitle(a.request.tool) : t('attention.question')}`;
  // What just opened by itself, for a screen reader: who asks and what for. A string, so a new tree
  // doesn't say it again.
  const asks = $derived.by(() => {
    const a = autoOpen ? pending ?? asking : null;
    if (!a) return '';
    const ask = a.node.attention;
    return [heading(a), whoAsks(a.session, a.node), !pending && ask?.kind === 'question' ? ask.title : ''].filter(Boolean).join('. ');
  });
  // An answered request goes away with the button that had the focus. The focus then goes to the title of
  // the next one, never to a button (a held key finds nothing to press), or back to the pill.
  let title = $state<HTMLElement>();
  let focusInside = false;
  const stage = $derived(`${visible} ${full} ${rounding} ${guardKey}`);
  $effect(() => {
    void stage;
    untrack(() => {
      if (!focusInside || rounding || (visible && full)) return;
      const shown = visible;
      void tick().then(() => {
        const now = document.activeElement;
        if (!document.hasFocus() || (now && now !== document.body && (shown || !details?.contains(now)))) return;
        focusInside = false;
        (shown ? title : strip?.querySelector<HTMLElement>('.all'))?.focus();
      });
    });
  });
  $effect(() => { if (store.draft) dismissed = false; });
  $effect(() => { if (store.settingsOpen) dismissed = false; });
  $effect(() => { if (store.choose.length) dismissed = false; });
  $effect(() => { if (notice) dismissed = false; });
  $effect(() => { if (dictationError) dismissed = false; });
  $effect(() => {
    // Only a new «collapse» counts: what close() reads must not close the panel when it opens again.
    if (store.collapsePill) untrack(close);
  });
  // A click on the tray's icon opens the panel, or closes it. That click may first take the
  // focus from the window, which closes the panel by itself: it must not open it again.
  let blurClosedAt = 0;
  $effect(() => {
    const click = store.panelClick;
    if (!click) return;
    untrack(() => {
      if (!click.openOnly && full) close();
      else if (click.openOnly || Date.now() - blurClosedAt > 400) {
        ignoreHover = false;
        open(null, true);
      }
    });
  });
  // A final answer lights the whole edge for a moment. A timer, not the end of the animation:
  // with reduced motion there is none, and the edge is lit all the same.
  let finishing = $state(false);
  $effect(() => {
    if (!store.finishes) return;
    finishing = true;
    const timer = setTimeout(() => { finishing = false; }, FINISH_MS);
    return () => clearTimeout(timer);
  });
  // Opened: its details are in front, also when it finishes while the person is there.
  const inFront = $derived(full ? store.selected : null);
  $effect(() => {
    if (inFront && store.unopened.length) store.opened(inFront);
  });
  let details = $state<HTMLElement>();
  let preview = $state<HTMLElement>();
  let previewHeight = $state(240);

  $effect(() => {
    if (!preview) return;
    const el = preview;
    const measure = () => { previewHeight = Math.min(600, el.offsetHeight + 53); };
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    return () => observer.disconnect();
  });

  $effect(() => {
    const media = matchMedia('(prefers-reduced-motion: reduce)');
    const update = () => { reduce = media.matches; };
    update();
    media.addEventListener('change', update);
    return () => media.removeEventListener('change', update);
  });

  $effect(() => {
    if (!strip) return;
    const el = strip;
    const measure = () => { natural = el.offsetWidth + stripInset; };
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    return () => observer.disconnect();
  });

  $effect(() => {
    if (visible) {
      wide = true;
      frameHeight = full ? 540 : previewHeight;
    }
    if (full && (request || pinned || notice)) opened = true;
  });

  $effect(() => {
    if (inside || keyboard || notice || pinned || request || !opened) return;
    const timer = setTimeout(() => { opened = false; }, 360);
    return () => clearTimeout(timer);
  });

  // The folder window took the keyboard and gives it back to its button: the panel stays, as if opened with it.
  $effect(() => {
    if (store.choosingFolder) return () => { keyboard = true; };
  });

  const width = $derived(Math.min(720, Math.max(108, natural)));
  const frameWidth = $derived(wide ? Math.max(420, width) : width);
  $effect(() => {
    // Coalesce measurements before paint. Retain the large frame until outroend.
    const height = wide ? frameHeight : roomy ? 82 : restHeight;
    const targetWidth = frameWidth;
    const lock = centered;
    const frame = requestAnimationFrame(() => {
      void store.transport.fit(height, targetWidth, lock).catch(console.warn);
    });
    return () => cancelAnimationFrame(frame);
  });

  // Release the native hit area even if an interrupted outro skips its end event.
  $effect(() => {
    if (!wide || visible) return;
    const fallback = setTimeout(() => { wide = false; }, reduce ? 0 : 370);
    return () => clearTimeout(fallback);
  });

  function close() {
    if (store.choosingFolder) return;
    dismissed = true;
    // The panel's controls go away: the focus goes back to the pill, not to nowhere.
    if (details?.contains(document.activeElement)) {
      const birds = [...strip?.querySelectorAll<HTMLElement>('[data-handoff]') ?? []];
      const back = !rounding && birds.find((b) => b.dataset.handoff === opener);
      (back || strip?.querySelector<HTMLElement>('.all'))?.focus();
    }
    opener = null;
    rounding = false;
    ignoreHover = true;
    if (reduce) wide = false;
    store.settingsOpen = false;
    store.pillNoticeUntil = 0;
    opened = false;
    keyboard = false;
    store.holdOrder = false;
  }
</script>

<svelte:window onblur={() => {
  inside = false;
  keyboard = false;
  store.holdOrder = false;
  // The card of the first start stays while the person looks at another window.
  if (visible && !rounding && !pinned && !request && !notice && (full || (!greeting && !offer))) {
    if (full) blurClosedAt = Date.now();
    close();
  }
}} onkeydown={(e) => {
  if (e.key === 'Escape') {
    if (offer && !full) store.tour.end();
    close();
  }
  else if (e.key === 'Tab' && visible) keyboard = true;
}} />
<div class="shell" class:wide class:near={inside && !ignoreHover} class:waiting={store.waiting.length > 0}
  style:--width={width + 'px'} style:--frame={frameWidth + 'px'} style:--height={frameHeight + 'px'}
  role="region" aria-label={t('app.pill')} inert={store.choosingFolder}
  onpointerleave={() => { inside = false; ignoreHover = false; store.pillNoticeUntil = 0; }}
  onpointerenter={() => { inside = true; }}
  onfocusin={(e) => { focusInside = !!details?.contains(e.target as Node); }}
  onfocusout={(e) => {
    if (!e.currentTarget.contains(e.relatedTarget as Node | null)) keyboard = false;
  }}
>
  <p class="sr" role="status" aria-live="polite">{asks}</p>
  <div class="island" style:--progress={wide && !reduce ? progress : Number(visible)}>
    <div class="rail" class:fixed={centered} data-tauri-drag-region={centered ? undefined : true}>
      <span bind:this={strip}><PillStrip bind:hint {ignoreHover} {store} {open} {close} expanded={full || (rounding && visible)} /></span>
    </div>
    {#if visible}
      <div class="details" bind:this={details} transition:reveal
        onoutroend={() => { if (!visible) wide = false; }}>
        <div class="panel" class:quick={!full}>
          {#if !full}
            <!-- svelte-ignore a11y_no_static_element_interactions: the handlers only watch the pointer, they act on nothing -->
            <section bind:this={preview} onpointerenter={(e) => guard?.pointer(e)} onpointermove={(e) => guard?.pointer(e)} onpointerdown={(e) => guard?.pointer(e)}>
              {#if rounding}
                <Round {store} onexit={leaveRound} />
              {:else if pending}
                {#key pending.request.id}
                  <h2 bind:this={title} tabindex="-1">{heading(pending)}</h2>
                  {#if whoAsks(pending.session, pending.node)}<p class="who">{whoAsks(pending.session, pending.node)}</p>{/if}
                  <RequestDetail text={pending.request.detail || pending.node.attention?.detail || pending.request.title} />
                  <PermissionActions {store} node={pending.node} hideBar {guard} />
                {/key}
              {/if}
              {#if asking && !rounding}
                {#key askingKey}
                  <h2 bind:this={title} tabindex="-1">{heading(asking)}</h2>
                  {#if whoAsks(asking.session, asking.node)}<p class="who">{whoAsks(asking.session, asking.node)}</p>{/if}
                  {#if asking.node.attention?.kind === 'question'}<p class="ask">{asking.node.attention.title}</p>{/if}
                  <Question {store} node={asking.node} session={asking.session} {guard} />
                {/key}
              {/if}
              {#if greeting && !rounding}
                <Welcome {store} step={greeting.step} starting={greeting.starting} bare />
              {/if}
              {#if offer && !rounding}<Tour {store} bare />{/if}
              {#if dictationError}
                <p class="error" role="status">{dictationError}</p>
              {/if}
              {@render starter()}
            </section>
          {:else}
            {@render children()}
            {@render starter()}
          {/if}
        </div>
      </div>
    {/if}
    {#if finishing}
      {#key store.finishes}<div class="finish" style:--finish-ms="{FINISH_MS}ms" aria-hidden="true"></div>{/key}
    {/if}
    {#if !full && expiry !== null}
      <div class="expiry" aria-hidden="true"><i style:width="{expiry * 100}%"></i></div>
    {/if}
  </div>
  {#snippet starter()}
    <!-- Below the answers: when a second request arrives, nothing above moves. -->
    {#if askers >= 2 && !store.choose.length && (full || (!greeting && !offer))}
      <button type="button" class="start" onclick={() => { rounding = true; store.settingsOpen = false; }}>{t('round.start', { n: askers })}</button>
    {/if}
  {/snippet}
  {#if showHint && hint}
    <span class="hint" aria-hidden="true"><span>{hint.session}</span>{#if hint.own}<span class="own">{` · ${hint.own}`}</span>{/if}</span>
  {/if}
</div>

<style>
  .island {
    /* Animate the border itself. Keep the rail at its final pixel size. */
    --compact: calc(var(--width) - 24px);
    width: calc(var(--compact) + (var(--frame) - 10px - var(--compact)) * var(--progress));
    height: calc(44px + (var(--height) - 50px) * var(--progress));
    flex: none;
    display: flex;
    flex-direction: column;
    align-items: center;
    border-radius: 24px;
    overflow: hidden;
    position: relative;
    box-sizing: content-box;
    background: var(--island);
    border: 1px solid var(--island-edge);
    -webkit-backdrop-filter: blur(20px) saturate(145%);
    backdrop-filter: blur(20px) saturate(145%);
    box-shadow: inset 0 1px 0 #ffffff17, 0 5px 18px var(--shadow);
    transition: padding 180ms ease-out, border-color 200ms;
  }
  .near .island { border-color: var(--island-near); }
  .near:not(.wide) .island { padding-inline: 6px; }
  .details {
    display:flex; flex-direction:column; align-items:center; flex:none;
    width:calc(var(--frame) - 10px); height:calc(var(--height) - 50px);
  }
  .hint {
    display:flex; position:absolute; top:54px; max-width:calc(100% - 12px);
    box-sizing:border-box; padding:4px 10px; border-radius:12px;
    background:var(--island-solid); color:var(--ink); border:1px solid var(--hair);
    font:500 12px/16px var(--f-ui); white-space:pre; pointer-events:none; animation:appear 110ms ease-out;
  }
  /* No room for both: the session's name gives way first, or its subagents all read the same. */
  .hint span { flex:0 1 auto; min-width:0; overflow:hidden; text-overflow:ellipsis; }
  .hint .own { flex-shrink:0; max-width:calc(100% - 3em); }
  @keyframes appear { from { opacity:0; transform:translateY(-3px); } }
  .waiting .island { border-color: var(--orange); }
  .waiting .island::after {
    content: ''; position: absolute; inset: 0; pointer-events: none; border-radius: inherit;
    box-shadow: inset 0 0 0 2px var(--orange), inset 0 0 14px color-mix(in srgb, var(--orange) 25%, transparent);
    animation: breathe 1.8s ease-in-out infinite alternate;
  }
  /* A session has just given its final answer: the edge lights up once, over the breathing one. */
  .finish {
    position: absolute; inset: 0; pointer-events: none; border-radius: inherit;
    box-shadow: inset 0 0 0 2px var(--finish), inset 0 0 14px color-mix(in srgb, var(--finish) 45%, transparent);
    animation: finish var(--finish-ms) ease-in-out both;
  }
  @keyframes finish { 0%, 100% { opacity: 0; } 15%, 60% { opacity: 1; } }
  /* The countdown lies on the bottom edge and follows the island's curve (overflow: hidden).
     It sits over the breathing ring and replaces its bottom 3px, so the two never fight. */
  .expiry { position: absolute; left: 0; right: 0; bottom: 0; height: 3px; z-index: 1; pointer-events: none; background: var(--hair); }
  .expiry i { display: block; height: 100%; background: var(--orange); transition: width .5s linear; }
  @keyframes breathe { from { opacity: .25; } to { opacity: .95; } }
  .shell :global(:focus-visible) { outline: 2px solid var(--focus); outline-offset: -3px; }
  .shell :global(.node), .shell :global(.dot), .shell :global(.line) {
    transition: color 260ms ease-out, background-color 260ms ease-out;
  }
  @media (prefers-reduced-motion: reduce) {
    .shell :global(*), .waiting .island::after { animation: none !important; transition: none !important; }
  }
  @media (prefers-reduced-transparency: reduce), (prefers-contrast: more) {
    .shell .island { background: var(--island-solid); -webkit-backdrop-filter: none; backdrop-filter: none; }
  }
  .panel.quick { overflow-y: auto; flex: 0 1 auto; }
  section { flex: none; padding: 10px 18px 14px; font: 13px/1.4 var(--f-ui); overflow-wrap: anywhere; }
  .error { margin: 0; color: var(--err); }
  .start {
    flex: none; align-self: stretch; box-sizing: border-box; width: 100%; margin-top: 12px; padding: 9px 10px; border: 1px solid var(--rule); border-radius: 6px;
    background: transparent; color: var(--ink); font: 600 12px/1.2 var(--f-ui); cursor: pointer; transition: background-color 150ms ease-out;
  }
  .start:hover { background: var(--raised); }
  .ask { margin: 6px 0 4px; color: var(--ink); }
  .error:not(:first-child) { margin-top: 10px; }
  /* Room for the focus ring, which is drawn inside: the text stays aligned with the rest. */
  h2 { margin: 0 -7px; padding: 4px 7px; font: 600 13px/1.4 var(--f-ui); color: var(--ink); }
  .who { margin: 2px 0 0; font: 12px/1.35 var(--f-ui); color: var(--soft); }
  .sr { position: absolute; width: 1px; height: 1px; margin: -1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  .shell { position:relative; width:min(100%, var(--frame)); margin: auto; padding: 2px 0; box-sizing: border-box; display: flex; flex-direction: column; align-items: center; }

  .rail {
    box-sizing: border-box;
    width: 100%;
    padding-inline: 6px;
    height: 44px;
    display: flex;
    justify-content: center;
    align-items: center;
    flex: none;
    cursor: grab;
  }
  .rail.fixed { cursor: default; }
  .rail:active { cursor: grabbing; }
  .rail > span { display: flex; flex: none; }
  .panel { display: flex; flex-direction: column; width: calc(100% - 20px); flex: 1; min-height: 0; margin-top: 0; border-top: 1px solid var(--hair); border-radius: 0 0 24px 24px; overflow: hidden; transform-origin: top center; }
</style>
