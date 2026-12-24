<script lang="ts">
  import type { Node, SessionTree } from '$contract/desk-api';
  import { motionFor, birdFrames, frameMs, poseFor } from '$lib/pixel/avatar';
  import { birdFor } from '$lib/pixel/flock.svelte';
  import { t } from '$lib/i18n';

  interface Props {
    node: Node;
    session: Pick<SessionTree, 'cwd' | 'folder' | 'harness'>;
    now: number;
    size?: number;
    speaking?: boolean;
    bubble?: boolean;
    /** A message waits here for the end of the turn: a slip of paper in the beak. */
    note?: boolean;
  }
  let { node, session, now, size = 40, speaking = false, bubble = true, note = false }: Props = $props();

  const pose = $derived(poseFor(node, now));
  const bird = $derived(birdFor(node.role, session));
  const motion = $derived(motionFor(pose, speaking));
  let canvas: HTMLCanvasElement;
  $effect(() => {
    const ctx = canvas.getContext('2d');
    if (!ctx) return;
    const frames = birdFrames(bird, motion, note);
    const once = motion === 4 || motion === 6;
    const reduced = matchMedia('(prefers-reduced-motion: reduce)');
    let timer: number | undefined;
    const play = () => {
      window.clearInterval(timer);
      let i = 0;
      ctx.putImageData(frames[i], 0, 0);
      if (reduced.matches || document.hidden) return;
      timer = window.setInterval(() => {
        i = (i + 1) % frames.length;
        ctx.putImageData(frames[i], 0, 0);
        if (once && i === frames.length - 1) window.clearInterval(timer);
      }, frameMs);
    };
    play();
    reduced.addEventListener('change', play);
    document.addEventListener('visibilitychange', play);
    return () => {
      window.clearInterval(timer);
      reduced.removeEventListener('change', play);
      document.removeEventListener('visibilitychange', play);
    };
  });
</script>

<span class="avatar" style:width="{size}px" style:height="{Math.round(size * 17 / 20)}px"
  title={speaking ? t('node.speaking') : undefined} data-pose={pose}>
  <canvas bind:this={canvas} width="40" height="34" aria-hidden="true"></canvas>
  {#if speaking && bubble && pose !== 'wait' && pose !== 'err'}
    <span class="talk" aria-label={t('node.speaking')}><i></i><i></i><i></i></span>
  {/if}
</span>

<style>
  canvas { width: 100%; height: 100%; image-rendering: pixelated; }
</style>
