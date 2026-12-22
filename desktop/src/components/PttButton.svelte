<script lang="ts">
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { t } from '$lib/i18n';

  // Push-to-talk from the window, like the global shortcut: held down while
  // speaking, released to finish. What is heard becomes a draft to check and
  // send by hand (the inspector shows it); nothing is sent from here.
  let { store }: { store: DeskStore } = $props();

  let down = $state(false);

  const st = $derived(store.voiceStatus);
  const unavailable = $derived(!!st && st.stt !== 'ready');
  const listening = $derived(store.listening?.state === 'start');
  const title = $derived(
    unavailable ? (st?.sttError ? t('settings.sttWhy', { reason: st.sttError }) : t('voice.sttUnavailable')) : listening ? t('voice.listening') : `${t('voice.ptt')} · ${store.ptt}`,
  );

  function press() {
    if (down) return;
    down = true;
    store.pttDown();
  }
  function release() {
    if (!down) return;
    down = false;
    store.pttUp();
  }
</script>

<button
  class="ptt"
  class:listening
  class:unavailable
  aria-pressed={listening}
  aria-label={title}
  {title}
  data-ptt
  onpointerdown={(e) => {
    if (e.button !== 0) return;
    e.currentTarget.setPointerCapture?.(e.pointerId);
    press();
  }}
  onpointerup={release}
  onpointercancel={release}
  onlostpointercapture={release}
  onkeydown={(e) => {
    if ((e.key === ' ' || e.key === 'Enter') && !e.repeat) {
      e.preventDefault();
      press();
    }
  }}
  onkeyup={(e) => {
    if (e.key === ' ' || e.key === 'Enter') {
      e.preventDefault();
      release();
    }
  }}
  onblur={release}
>
  <svg viewBox="0 0 10 12" width="10" height="12" aria-hidden="true" shape-rendering="crispEdges">
    <path d="M3 0h4v1h1v5h-1v1h-4v-1h-1v-5h1z M0 5h1v2h1v1h6v-1h1v-2h1v2h-1v1h-1v1h-2v2h-1v-2h-2v-1h-1v-1h-1z" fill="currentColor" />
  </svg>
  {#if listening}<span class="lbl">{t('voice.listeningShort')}</span>{/if}
</button>

<style>
  .ptt {
    display: inline-flex; align-items: center; justify-content: center; gap: 5px;
    min-width: 24px; height: 22px; padding: 0 6px; background: none; border: 1px solid transparent; border-radius: 4px;
    color: var(--soft); cursor: pointer; touch-action: none; user-select: none;
  }
  .ptt:hover { border-color: var(--rule); color: var(--ink); }
  .ptt.listening { background: var(--orange); border-color: var(--orange); color: var(--on-orange); }
  .ptt.unavailable { opacity: .45; }
  .lbl { font: 700 10px/1 var(--f-mono); letter-spacing: .06em; text-transform: uppercase; }
  .ptt.listening svg { animation: rec 1s steps(2) infinite; }
  @keyframes rec { 50% { opacity: .4; } }
  @media (prefers-reduced-motion: reduce) { .ptt.listening svg { animation: none; } }
</style>
