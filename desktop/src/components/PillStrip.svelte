<script lang="ts">
  import { untrack } from 'svelte';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { birdLabel, birdName, pillBirds } from '$lib/desk/pill';
  import { pulseChanges } from '$lib/desk/pulse';
  import type { State } from '$contract/desk-api';
  import { handoffDrag } from '$lib/desk/handoff-drag';
  import { t } from '$lib/i18n';
  import Avatar from './Avatar.svelte';

  let { store, open, close, expanded, ignoreHover = false, hint = $bindable(null) }: {
    store: DeskStore;
    open: (id: string | null, keyboard: boolean) => void;
    close: () => void;
    expanded: boolean;
    /** The pill has just closed under the pointer: no name for it, until the pointer leaves. */
    ignoreHover?: boolean;
    /** The name to show under the pill, in two parts: a long session name gives way to the subagent's. */
    hint?: { session: string; own: string } | null;
  } = $props();
  const drag = $derived(store.handoffs.drag);
  const dragging = $derived(!!drag);
  let shownIds: string[] = [];
  const birds = $derived.by(() => {
    const now = pillBirds(store.sessions, store.speaking, dragging ? shownIds : undefined);
    shownIds = now.shown.map(b => b.node.id);
    return now;
  });
  const silent = $derived(store.silentRuns);
  const listening = $derived(store.listening?.state === 'start');
  let hovered = $state('');
  let focused = $state('');
  const active = $derived(birds.shown.find(b => b.node.id === (drag ? drag.target?.nodeId ?? drag.from : (ignoreHover ? '' : hovered) || focused || hovered)));

  // A finished node pulses twice, then stops. It is an event: nothing opens, and
  // what a node looked like the first time we saw it never counts as a change.
  // `seen` is plain bookkeeping, not state: the effect must not re-run on it.
  let seen = new Map<string, State>();
  let pulse = $state<Record<string, number>>({});
  $effect(() => {
    const { next, pulsed } = pulseChanges(seen, birds.shown.map(b => b.node));
    seen = next;
    if (pulsed.length) {
      const now = { ...untrack(() => pulse) };
      for (const id of pulsed) now[id] = (now[id] ?? 0) + 1;
      pulse = now;
    }
  });
  // Two identical animations in turn: a second event restarts the pulse.
  const pulseClass = (id: string) => pulse[id] ? (pulse[id] % 2 ? 'pulse-a' : 'pulse-b') : '';
  const pulseDone = (id: string) => { const { [id]: _, ...rest } = pulse; pulse = rest; };

  // What the button shows is part of its name too: how many birds don't fit, or that there are none.
  const shows = $derived(!birds.shown.length ? t('app.noActive') : birds.extra ? t('app.notShown', { n: birds.extra }) : '');
  const named = (action: string) => shows ? `${shows} · ${action}` : action;

  $effect(() => {
    if (drag?.target) {
      const to = birdName(drag.target.session, drag.target.node);
      hint = { session: t('handoff.dropOn', { target: to.session }), own: to.own };
    } else hint = active && (drag || focused || !ignoreHover) ? birdName(active.session, active.node) : null;
  });
</script>

<!-- The hovered bird is let go only when the pointer leaves the strip or reaches
     the chevron: the gaps between birds keep it, so the name doesn't blink. -->
<span class="strip" role="presentation" onpointerleave={() => { hovered = ''; }}>
  {#each birds.shown as bird, index (bird.node.id)}
    {@const {node,session} = bird}
    {@const lit = store.unopened.includes(node.id)}
    {@const label = [birdLabel(session, node), t(`state.${lit ? 'completed' : node.state}`), ...(node.repeat ? [t('node.repeatMark')] : []),
      ...(store.carries(node.id) ? [t('queued.mark')] : [])].join(' · ')}
    <button class="critter" class:divider={index > 0 && birds.shown[index-1].session.key !== session.key}
      class:zoom={active?.node.id === node.id}
      class:lifted={drag?.from === node.id} class:receives={drag?.target?.nodeId === node.id}
      data-handoff={node.id} use:handoffDrag={{ handoffs: store.handoffs, nodeId: node.id }}
      onpointerenter={() => { hovered = node.id; }}
      onfocus={(e) => { if (e.currentTarget.matches(':focus-visible')) focused = node.id; }}
      onblur={() => { focused = ''; }}
      aria-label={label} onclick={(e)=>open(node.id, e.detail === 0)}>
      <Avatar {node} harness={session.harness} size={32} now={store.serverNow} speaking={!!store.speaking[node.id]} bubble={false} note={store.carries(node.id)}/>
      <i class="{node.state} {pulseClass(node.id)}" class:lit onanimationend={(e) => {
        if (e.animationName.includes('mark-pulse')) pulseDone(node.id);
      }}></i>
    </button>
  {/each}
  {#if listening || store.speakingProject}
    <span class="avatar signal" role="status" aria-label={t(listening ? 'voice.listening' : 'voice.speakingProject')}>
      <span class="talk" aria-hidden="true"><i></i><i></i><i></i></span>
    </span>
  {/if}
  {#if silent.length}
    <span class="silentmark" role="status" aria-label={t('silent.mark')} title={t('silent.mark')}>?</span>
  {/if}
  {#if store.returnedQueued.length}
    <span class="silentmark" role="status" aria-label={t('queued.returnedMark')} title={t('queued.returnedMark')}>!</span>
  {/if}
  {#if store.closedErrors.length}
    {@const label = t('session.errorsMark', { n: store.closedErrors.length })}
    <button class="handed" aria-label={label} title={label} onclick={(e) => open(null, e.detail === 0)}>
      <svg class="failed" width="13" height="13" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M6 1.4 11.2 10.6H.8ZM6 4.9V7.2M6 8.9v.1"/>
      </svg>{store.closedErrors.length}
    </button>
  {/if}
  {#if store.handoffs.count}
    <button class="handed" aria-label={t('handoff.mark', { n: store.handoffs.count })} title={t('handoff.mark', { n: store.handoffs.count })}
      onclick={(e) => open(null, e.detail === 0)}>
      <svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true">
        <path d="M1.5 6H10M6.5 2.5 10 6 6.5 9.5" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/>
      </svg>{store.handoffs.count}
    </button>
  {/if}
  <button class="all" class:up={expanded} aria-expanded={expanded}
    onpointerenter={() => { hovered = ''; }}
    aria-label={named(expanded ? t('app.collapse') : t('app.openPill'))}
    title={named(expanded ? t('app.collapseHint') : t('app.openPill'))}
    onclick={(e)=>{ if (expanded) close(); else open(null,e.detail === 0); }}>
    {#if !birds.shown.length}{t('app.noActive')}{:else if birds.extra}+{birds.extra}{/if}
    <svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true">
      <path d="M2 4.5 6 8.5 10 4.5" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/>
    </svg>
  </button>
</span>

<style>
  .strip { display:flex; align-items:center; width:max-content; gap:3px; }
  button { padding:0; border:0; color:var(--text); background:transparent; cursor:pointer; border-radius:12px; height:40px; }
  .critter { display:grid; justify-items:center; align-content:center; gap:3px; width:34px; }
  .divider { margin-left:6px; position:relative; }
  .divider::before { content:''; position:absolute; left:-5px; top:9px; height:22px; width:1px; background:var(--hair); }
  .all { display:flex; gap:5px; min-width:24px; box-sizing:border-box; padding:0 3px; align-items:center; justify-content:center; font:550 12px var(--f-ui); color:var(--muted); }
  .critter :global(.avatar) {
    pointer-events:none;
    transition:transform 180ms ease-out;
  }
  .zoom :global(.avatar) {
    transform:translateY(-1px) scale(1.25);
    transition:transform 250ms cubic-bezier(.2,1.42,.4,1);
  }
  .lifted :global(.avatar) { opacity:.35; }
  .receives { outline:2px dashed var(--ink); outline-offset:-3px; }
  .handed { display:flex; gap:3px; align-items:center; padding:0 5px; font:600 12px var(--f-ui); color:var(--ink); }
  .failed { color:var(--err); }
  .handed:hover { background:var(--wash); }
  .all svg { transition:transform 150ms ease-out; }
  .all.up svg { transform:rotate(180deg); }
  .all:hover { background:var(--wash); color:var(--ink); }
  .critter > i { height:4px; width:4px; border-radius:4px; background:var(--muted); transition: width 240ms, background-color 240ms; }
  .critter > .working { width:11px; background:var(--ok); }
  .critter > .needs_attention { width:15px; background:var(--orange); }
  .critter > .completed { background:var(--done); }
  /* Finished and not opened yet: a round lit mark. The ring is a shadow, so nothing moves. */
  .critter > .lit { background:var(--finish); box-shadow:0 0 0 1px var(--finish), 0 0 7px 2px color-mix(in srgb, var(--finish) 55%, transparent); }
  /* Needs the user: the mark breathes for as long as it waits (the island does too). */
  .critter > .needs_attention { animation:mark-breathe 1.8s ease-in-out infinite alternate; }
  @keyframes mark-breathe { from { opacity:.4; } to { opacity:1; } }
  /* Just changed: the mark swells and glows, twice. Not a state: it stops by itself. */
  .critter > .pulse-a { animation:mark-pulse-a 700ms ease-out 2; }
  .critter > .pulse-b { animation:mark-pulse-b 700ms ease-out 2; }
  @keyframes mark-pulse-a { 35% { transform:scale(3.5,1.5); box-shadow:0 0 6px 1px var(--glow); } }
  @keyframes mark-pulse-b { 35% { transform:scale(3.5,1.5); box-shadow:0 0 6px 1px var(--glow); } }
  @media (prefers-reduced-motion: reduce) {
    .critter > i, .all svg { animation:none; transition:none; }
  }
  .silentmark { display:grid; place-items:center; width:20px; height:20px; border-radius:10px; background:var(--orange); color:var(--on-orange); font:700 13px/1 var(--f-ui); }
  .signal { width:24px; height:18px; }
  .signal .talk { top:0; right:0; }
</style>
