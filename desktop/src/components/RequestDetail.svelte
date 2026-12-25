<script lang="ts">
  import { t } from '$lib/i18n';

  /** What a request wants to do (a command, a path), read before deciding. It says when it doesn't all fit. */
  let { text }: { text: string } = $props();
  let box = $state<HTMLElement>();
  let cut = $state(false);
  $effect(() => {
    if (!box) return;
    void text;
    const el = box;
    const measure = () => { cut = el.scrollHeight > el.clientHeight + 1; };
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    return () => observer.disconnect();
  });
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex: when it scrolls, the keyboard must reach it -->
<code bind:this={box} role={cut ? 'region' : undefined} tabindex={cut ? 0 : undefined} aria-label={cut ? t('permission.detail') : undefined}>{text}</code>
<!-- It stays after scrolling too: the buttons below must not move. -->
{#if cut}<p>{t('permission.more')}</p>{/if}

<style>
  code { display: block; margin: 6px 0 10px; white-space: pre-wrap; user-select: text; -webkit-user-select: text; max-height: 180px; overflow: auto; font: 13px/1.4 var(--f-mono); color: var(--text); }
  p { margin: 0 0 10px; padding: 6px 8px; border: 1px solid var(--orange); border-radius: 6px; font: 12px/1.4 var(--f-ui); color: var(--ink); }
</style>
