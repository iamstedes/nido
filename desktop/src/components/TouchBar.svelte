<script lang="ts">
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { t } from '$lib/i18n';
  import { ArrivalGuard } from '$lib/desk/open-guard';
  import { answered, barNode, barView, type TouchBarAnswer } from '$lib/desk/touch-bar';
  import { motionFor, poseFor } from '$lib/pixel/avatar';
  import { birdFor } from '$lib/pixel/flock.svelte';
  import { birdStill } from '$lib/pixel/still';
  import { themePref } from '$lib/theme.svelte';

  // Draws nothing in the page: it keeps the Mac's Touch Bar in step (docs/touch-bar.md). App.svelte
  // mounts it only where there is one and it is on.
  let { store }: { store: DeskStore } = $props();

  let sending = $state('');
  let note = $state('');
  let before: string | null = null;
  const shown = $derived.by(() => {
    const now = store.connection.state === 'connected' ? barNode(store.tree, store.selected, before, store.serverNow) : null;
    before = now?.node.id ?? null;
    return now;
  });
  const view = $derived.by(() => {
    if (!shown || !store.tree) return null;
    const { node, session } = shown;
    const bird = birdStill(birdFor(node.role, session), motionFor(poseFor(node, store.serverNow), false), store.carries(node.id));
    return barView(store.tree, shown, { now: store.serverNow, theme: themePref.name, bird, sending: sending === shown.request?.id, note });
  });
  // The tree is a new object at every event and the clock ticks: only a real change is sent.
  const text = $derived(JSON.stringify(view));
  $effect(() => {
    void store.transport.showTouchBar?.(JSON.parse(text)).catch((e) => console.warn('touch bar:', e));
  });
  $effect(() => () => void store.transport.showTouchBar?.(null).catch(() => {}));

  // A finger already on its way must not answer what just appeared under it: when a request
  // arrives, and when the bar itself does (Nidō takes the focus).
  let guard = new ArrivalGuard();
  const requestId = $derived(shown?.request?.id);
  $effect(() => {
    if (requestId) guard = new ArrivalGuard();
  });

  $effect(() => {
    if (!note) return;
    const id = setTimeout(() => (note = ''), 4000);
    return () => clearTimeout(id);
  });

  async function answer(a: TouchBarAnswer) {
    if (sending) return;
    const request = answered(store.tree, a);
    if (!request) return void (note = t('permission.notOpen'));
    if (!guard.allows()) return void (note = t('touchBar.ignored'));
    sending = request.id;
    note = '';
    const r = await store.decide(request, a.decision); // the pill's own way
    sending = '';
    if (!r.ok) note = r.status === 409 ? t('permission.notOpen') : t('permission.failed', { error: r.error });
  }
  $effect(() => {
    const off = store.transport.onTouchBar?.((a) => void answer(a));
    return () => void off?.then((stop) => stop()).catch(() => {});
  });
</script>

<svelte:window onfocus={() => (guard = new ArrivalGuard())} />
