<script lang="ts">
  import { tick, untrack } from 'svelte';
  import type { Node, SessionTree } from '$contract/desk-api';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { armBlock } from '$lib/desk/handoff';
  import { t } from '$lib/i18n';
  import HandoffPicker from './HandoffPicker.svelte';

  // «Passa a…»: the same as dragging this node's bird onto another one, from the keyboard too.
  // While the session works, also «Quando finisce…», for its main agent: the one that finishes a task.
  let { store, node, session, ondone }: { store: DeskStore; node: Node; session: SessionTree; ondone?: () => void } = $props();
  let open = $state<'pass' | 'arm' | null>(null);
  let opener: HTMLButtonElement | null = null;
  const block = $derived(node.id === session.rootId ? armBlock(session) : 'idle');
  const canArm = $derived(block === null);
  // It finished while the person was choosing: that list is no longer about anything.
  // The keyboard stays in the menu, or its next Esc would close the whole pill.
  let menu = $state<HTMLElement>();
  $effect.pre(() => {
    if (canArm) return;
    untrack(() => {
      const inside = !!menu?.contains(document.activeElement);
      if (open === 'arm') open = null;
      if (inside) void tick().then(() => { if (document.activeElement === document.body) menu?.querySelector('button')?.focus(); });
    });
  });

  function toggle(e: MouseEvent & { currentTarget: HTMLButtonElement }, mode: 'pass' | 'arm') {
    opener = e.currentTarget;
    open = open === mode ? null : mode;
  }

  function pick(to: string) {
    const mode = open;
    open = null;
    opener?.focus();
    ondone?.();
    if (mode === 'arm') store.handoffs.arm(node.id, to);
    else void store.handoffs.pass(node.id, to);
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions: Esc closes the list, not the pill -->
<div class="menu" bind:this={menu} onkeydown={(e) => {
  if (e.key !== 'Escape' || !open) return;
  e.stopPropagation();
  open = null;
  opener?.focus();
}}>
  <button type="button" aria-expanded={open === 'pass'} title={t('handoff.passTitle')} onclick={(e) => toggle(e, 'pass')}>{t('handoff.pass')}</button>
  {#if canArm}
    <button type="button" aria-expanded={open === 'arm'} title={t('handoff.armTitle')} onclick={(e) => toggle(e, 'arm')}>{t('handoff.arm')}</button>
  {:else if block === 'noEnd'}<p>{t('handoff.noEnd')}</p>{/if}
  {#if open}
    {#key open}
      <HandoffPicker handoffs={store.handoffs} fromSession={session.key} label={t(open === 'arm' ? 'handoff.armChoose' : 'handoff.choose')} {pick} autofocus />
    {/key}
  {/if}
</div>

<style>
  .menu { display: contents; }
  p { margin: 0; flex-basis: 100%; font: 11px/1.3 var(--f-mono); color: var(--soft); }
  .menu > button { font: 600 12px/1 var(--f-ui); padding: 7px 10px; border: 1px solid var(--rule); border-radius: 6px; background: transparent; color: var(--ink); cursor: pointer; }
  .menu > button:hover { background: var(--raised); }
  .menu > button:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
</style>
