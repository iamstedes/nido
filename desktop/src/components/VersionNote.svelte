<script lang="ts">
  import { t } from '$lib/i18n';

  // The plain line for a Claude Code version nobody has tried with Nidō.
  // Nothing is shown for a tried or unknown one. Not an alert: a quiet note.
  let { tested, list }: { tested?: string; list?: string } = $props();
</script>

{#if tested === 'no'}
  <p class="version-note" data-version-note>{list ? t('version.untested', { tested: list }) : t('version.untestedNoList')}</p>
{/if}

<style>
  .version-note { margin: 4px 0 0; font: 11px/1.35 var(--f-mono); color: var(--soft); }
</style>
