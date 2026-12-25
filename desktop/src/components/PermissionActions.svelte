<script lang="ts">
  import { tick } from 'svelte';
  import type { Node, PermissionRequest } from '$contract/desk-api';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { secondsLeft } from '$lib/desk/derive';
  import { expiryFraction } from '$lib/desk/expiry';
  import { t } from '$lib/i18n';
  import { permissionTitle } from '$lib/desk/titles';
  import ChangeView from './ChangeView.svelte';
  import { guarded, sourceOf, IGNORED_SIGN_MS, type OpenGuard } from '$lib/desk/open-guard';

  interface Props {
    store: DeskStore;
    node: Node;
    compact?: boolean;
    /** The pill draws the countdown bar on its own edge: leave it out here. */
    hideBar?: boolean;
    /** Set while the pill opened by itself or in a round. Elsewhere only a request that just arrived is guarded. */
    guard?: OpenGuard | null;
    /** The round follows its answer: on its way, sent, or not sent. */
    onanswer?: (state: 'sending' | 'sent' | 'failed') => void;
  }
  let { store, node, compact = false, hideBar = false, guard = null, onanswer }: Props = $props();

  const request = $derived(store.permissionOf(node));
  const closed = $derived(store.closedFor(node));
  const left = $derived(request ? secondsLeft(request, store.serverNow) : 0);
  const fraction = $derived(request ? expiryFraction(request, store.serverNow) : 0);

  let sending = $state<'' | 'allow' | 'deny'>('');
  let error = $state('');
  /** The button whose click the guard ignored: it shows the sign for a moment. */
  let ignoredBtn = $state<'' | 'allow' | 'deny'>('');
  let ignoredTimer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => () => clearTimeout(ignoredTimer));

  // The decision goes to the request this button was drawn for (its id is
  // on the element), never to whatever the node shows at click time.
  async function decide(shown: PermissionRequest, decision: 'allow' | 'deny', e: MouseEvent) {
    e.stopPropagation();
    if (sending) return;
    const go = guarded(guard ?? store.arrivalOf(node.id), sourceOf(e), () => {
      ignoredBtn = decision;
      clearTimeout(ignoredTimer);
      ignoredTimer = setTimeout(() => (ignoredBtn = ''), IGNORED_SIGN_MS);
    }, () => {});
    if (!go) return;
    sending = decision;
    error = '';
    const report = onanswer;
    const button = e.currentTarget as HTMLElement;
    report?.('sending');
    const r = await store.decide(shown, decision);
    sending = '';
    report?.(r.ok ? 'sent' : 'failed');
    if (!r.ok) error = r.status === 409 ? t('permission.notOpen') : t('permission.failed', { error: r.error });
    // Off while it was sending, the button let the focus go.
    if (!r.ok) void tick().then(() => { if (document.activeElement === document.body) button.focus(); });
  }
</script>

{#if request && left > 0}
  {#each [request] as shownRequest (shownRequest.id)}
  <div class="perm" class:compact role="group" aria-label={permissionTitle(shownRequest.tool)} data-request={shownRequest.id}>
    {#if shownRequest.change}<ChangeView change={shownRequest.change} {compact} />{/if}
    <div class="buttons">
      <button type="button" data-once class="allow" class:ignored={ignoredBtn === 'allow'} disabled={!!sending} onclick={(e) => decide(shownRequest, 'allow', e)}>
        <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true">
          <path d="M3 8.5 6.5 12 13 4.5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" />
        </svg>
        {sending === 'allow' ? t('permission.sending') : t('permission.approve')}
      </button>
      <button type="button" data-once class="deny" class:ignored={ignoredBtn === 'deny'} disabled={!!sending} onclick={(e) => decide(shownRequest, 'deny', e)}>
        <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true">
          <path d="M4 4 12 12 M12 4 4 12" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" />
        </svg>
        {sending === 'deny' ? t('permission.sending') : t('permission.deny')}
      </button>
      <!-- A timer is not read out at every second. -->
      <span class="left" role="timer">{t('permission.expiresIn', { s: left })}</span>
    </div>
    {#if !hideBar}
      <div class="bar" aria-hidden="true"><i style:width="{fraction * 100}%"></i></div>
    {/if}
    <p class="sr" role="status" aria-live="polite">{ignoredBtn ? t('permission.ignored') : ''}</p>
    {#if error}<p class="err" role="alert">{error}</p>{/if}
  </div>
  {/each}
{:else if request}
  <p class="note expired">{t('permission.expired')}</p>
{:else if closed}
  <p class="note {closed.state}">{t(`permission.closed.${closed.state}`)}</p>
{:else if error}
  <p class="note err" role="alert">{error}</p>
{:else if node.state === 'needs_attention' && node.attention?.requestId}
  <p class="note expired">{t('permission.notOpen')}</p>
{/if}

<style>
  .perm { display: flex; flex-direction: column; gap: 6px; margin-top: 6px; }
  .buttons { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
  .allow, .deny {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
    min-height: 36px;
    padding: 0 15px;
    border-radius: 999px;
    border: 1px solid transparent;
    box-shadow: inset 0 1px 0 #ffffff17, 0 2px 5px #0002;
    font: 600 13px/1.2 system-ui, sans-serif;
    cursor: pointer;
    transition: background-color 180ms ease-out, transform 150ms ease-out, opacity 180ms ease-out;
  }
  /* The theme's main button for the yes, an outline for the no. Never the
     colours that mean «working» and «needs you» on their own (themes.css). */
  .allow { background: var(--main); color: var(--on-main); border-color: var(--main); }
  .deny { background: transparent; color: var(--ink); border-color: var(--edge); }
  .allow:hover:not(:disabled) { background: var(--main-hover); }
  .deny:hover:not(:disabled) { background: var(--raised); }
  button:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  button:active:not(:disabled) { transform: scale(.96); }
  button:disabled { opacity: .65; cursor: default; }
  .compact button { min-height: 30px; gap: 4px; padding: 0 9px; font-size: 12px; }
  .compact svg { width: 14px; height: 14px; }
  /* An ignored click: a short shake and a ring, so it reads without colour. Reduced motion: the ring only. */
  button.ignored { outline: 2px dashed var(--soft); outline-offset: 2px; animation: ignored 260ms ease-out; }
  @keyframes ignored { 20% { transform: translateX(-4px); } 50% { transform: translateX(4px); } 80% { transform: translateX(-2px); } }
  .sr { position: absolute; width: 1px; height: 1px; margin: -1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  @media (prefers-reduced-motion: reduce) {
    button.ignored { animation: none; }
    .allow, .deny, .perm .bar i { transition: none; }
    button:active:not(:disabled) { transform: none; }
  }
  .left { font: 12px/1 var(--f-mono); color: var(--soft); margin-left: auto; }
  .bar { height: 3px; background: var(--line); }
  .bar i { display: block; height: 100%; background: var(--orange); transition: width .5s linear; }
  .note { margin: 6px 0 0; font: 12px/1.3 var(--f-mono); color: var(--soft); }
  .note.expired, .note.answered_elsewhere { color: var(--orange); }
  .note.allowed { color: var(--ok); }
  .note.denied { color: var(--soft); }
  .err { margin: 0; font: 12px/1.3 var(--f-mono); color: var(--err); }
</style>
