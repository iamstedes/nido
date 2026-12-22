<script lang="ts">
  import type { Tokens } from '$contract/desk-api';
  import { formatTokens, totalInput } from '$lib/desk/derive';
  import { t } from '$lib/i18n';

  let { tokens }: { tokens: Tokens } = $props();
</script>

<div>
<table class="tokens">
  <caption>{t('inspector.tokens')}</caption>
  <tbody>
    <tr><th>{t('inspector.inputTotal')}</th><td>{formatTokens(totalInput(tokens))}</td><th>{t('inspector.output')}</th><td>{formatTokens(tokens.output)}</td></tr>
  </tbody>
</table>
<p class="parts">{t('inspector.inputParts', {
  uncached: formatTokens(tokens.input), written: formatTokens(tokens.cacheWrite), read: formatTokens(tokens.cacheRead),
})}</p>
</div>

<style>
  .tokens { width: 100%; border-collapse: collapse; font: 12px/1.3 var(--f-mono); }
  .tokens caption { text-align: left; font: 700 11px/1 var(--f-mono); letter-spacing: .06em; text-transform: uppercase; color: var(--soft); padding-bottom: 4px; }
  .tokens th { text-align: left; font-weight: 400; color: var(--soft); padding: 3px 0; }
  .tokens td { color: var(--ink); text-align: right; padding: 3px 12px 3px 6px; font-variant-numeric: tabular-nums; }
  .parts { margin: 2px 0 0; font: 11px/1.4 var(--f-mono); color: var(--soft); font-variant-numeric: tabular-nums; }
</style>
