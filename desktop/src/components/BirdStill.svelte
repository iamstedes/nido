<script lang="ts">
  import { birdImage } from '$lib/pixel/avatar';
  import type { Bird } from '$lib/pixel/species';

  // A bird that stands still, to be chosen.
  let { bird, size = 40 }: { bird: Bird; size?: number } = $props();
  let canvas: HTMLCanvasElement;
  $effect(() => canvas.getContext('2d')?.putImageData(birdImage(bird, 0), 0, 0));
</script>

<canvas bind:this={canvas} width="40" height="34" aria-hidden="true" style:width="{size}px" style:height="{Math.round(size * 17 / 20)}px"></canvas>

<style>
  canvas { display: block; image-rendering: pixelated; }
</style>
