<script lang="ts">
  import type { PendingRun } from '$contract/desk-api';
  import { t } from '$lib/i18n';

  let { run }: { run: PendingRun } = $props();
  const name = $derived(run.program === 'claude' ? 'Claude' : run.program === 'codex' ? 'Codex' : run.program);
</script>

<section class="card silent" data-run={run.id} role="status">
  <header>
    <span class="folder" title={run.cwd}>{run.folder}</span>
  </header>
  <p class="why">{t('silent.title', { name })}</p>
  <p class="hint">{t('silent.hint')}</p>
</section>

<style>
  .card { background: var(--panel); border: 1px solid var(--rule); border-left: 3px solid var(--orange); }
  header { display: flex; align-items: center; gap: 8px; padding: 8px 10px 4px; font: 11px/1 var(--f-mono); color: var(--soft); }
  .folder { flex: 1; min-width: 0; color: var(--ink); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .why { margin: 2px 10px 2px; font: 600 13px/1.3 var(--f-ui); color: var(--ink); }
  .hint { margin: 0 10px 10px; font: 12px/1.4 var(--f-ui); color: var(--text); }
</style>
