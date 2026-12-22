<script lang="ts">
  import type { DeskStore, Draft } from '$lib/desk/store.svelte';
  import { timeOfDay } from '$lib/desk/derive';
  import { shortName } from '$lib/desk/panel';
  import { byteLength, MAX_TEXT_BYTES, type HandoffOrigin } from '$lib/desk/handoff';
  import { recipientLabel } from '$lib/voice/recipient';
  import { t } from '$lib/i18n';

  // Next to a draft that reports other sessions' answers: whose they are, and what is missing.
  const SETTLE_MS = 1500;
  // `title`: only whose answer the draft reports, on the line that stands for a draft put away.
  let { store, draft, title = false }: { store: DeskStore; draft: Draft; title?: boolean } = $props();
  const size = $derived(byteLength(draft.text));
  // The folder is enough when it can only be that session and the draft reports its main agent.
  const name = (o: HandoffOrigin) => {
    const s = store.sessions.find((x) => x.key === o.sessionKey);
    const root = s?.nodes.find((n) => n.id === s.rootId);
    return (s && root && o.label === recipientLabel(s, root) && shortName(store.sessions, s)) || o.label;
  };
  const what = (o: HandoffOrigin) => [o.preview ? t('handoff.preview') : '', o.cut ? t('handoff.cut') : ''].filter(Boolean).join(' · ');
  const full = (o: HandoffOrigin) => `${o.label}${o.at ? ` · ${t('handoff.answerAt', { time: timeOfDay(o.at) })}` : ''}`;
  // The focus lands here and not in the text: the Enter that chose the recipient must never send.
  // The panel goes on growing above it (the last answer loads, a question is drawn): the draft is
  // kept in sight while it settles, until the person does something.
  function show(el: HTMLElement) {
    el.focus({ preventScroll: true });
    const panel = el.closest('aside');
    if (!panel) return;
    const place = () => {
      el.style.scrollMarginTop = `${(panel.querySelector('header')?.offsetHeight ?? 0) + 8}px`; // the header is sticky
      el.scrollIntoView({ block: 'start' });
    };
    const observer = new ResizeObserver(place);
    observer.observe(panel);
    const stop = () => {
      clearTimeout(timer);
      observer.disconnect();
      for (const e of ['pointerdown', 'wheel', 'keydown']) window.removeEventListener(e, stop, true);
    };
    const timer = setTimeout(stop, SETTLE_MS);
    for (const e of ['pointerdown', 'wheel', 'keydown']) window.addEventListener(e, stop, { capture: true, passive: true });
    return { destroy: stop };
  }
</script>

{#if title}
  {t('inspector.draftWith', { source: (draft.handoffs ?? []).map(name).join(', ') })}
{:else}
<div class="origins" role="group" aria-label={t('handoff.title')} tabindex="-1" use:show>
  {#each draft.handoffs ?? [] as o, i (i)}
    <p class="from" title={full(o)}>{t('handoff.with', { source: name(o) })}{what(o) ? ` · ${what(o)}` : ''}</p>
  {/each}
  <p>{t('handoff.inDraft')}</p>
  {#if size > MAX_TEXT_BYTES}<p class="long" role="status">{t('handoff.tooLong', { n: size, max: MAX_TEXT_BYTES })}</p>
  {:else if size > MAX_TEXT_BYTES * .9}<p>{t('handoff.size', { n: size, max: MAX_TEXT_BYTES })}</p>{/if}
</div>
{/if}

<style>
  .origins { display: flex; flex-direction: column; gap: 4px; }
  .origins:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  p { margin: 0; font: 12px/1.4 var(--f-ui); color: var(--soft); overflow-wrap: anywhere; }
  .from { color: var(--ink); }
  .long { color: var(--err); }
</style>
