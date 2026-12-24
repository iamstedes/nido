<script lang="ts">
  import { tick, untrack } from 'svelte';
  import type { Harness } from '$contract/desk-api';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { newSessionAgents, newSessionBlock, recentFolders } from '$lib/desk/derive';
  import { ProjectFolder } from '$lib/desk/project-folder.svelte';
  import { t } from '$lib/i18n';

  let { store }: { store: DeskStore } = $props();

  const block = $derived(newSessionBlock(store.settings, store.transport.kind));
  const agents = $derived(newSessionAgents(store.tree));
  const folders = $derived(recentFolders(store.tree));

  let program = $state<Harness>('claude');
  const folder = untrack(() => new ProjectFolder(store));
  let chooser = $state<HTMLButtonElement>();
  let busy = $state(false);
  let asked = $state('');
  let error = $state('');

  // A tool the daemon did not find cannot stay chosen.
  $effect(() => {
    if (!agents.find((a) => a.harness === program)?.enabled) {
      const first = agents.find((a) => a.enabled);
      if (first) program = first.harness;
    }
  });

  const ready = $derived(!block && !busy && folder.cwd !== '' && !!agents.find((a) => a.harness === program)?.enabled);

  async function open(e: SubmitEvent) {
    e.preventDefault();
    if (!ready) return;
    busy = true;
    asked = '';
    error = '';
    try {
      await store.openSession(program, folder.cwd);
      asked = t('newSession.asked', { tool: t(`agents.${program}`) });
    } catch (err) {
      error = t('newSession.error', { error: String((err as Error).message ?? err) });
    } finally {
      busy = false;
    }
  }

  async function choose() {
    error = '';
    try {
      await folder.choose();
    } catch (err) {
      error = t('newSession.chooseError', { error: String((err as Error).message ?? err) });
    }
    // The pill is inert until the page has been updated.
    await tick();
    chooser?.focus();
  }
</script>

<section class="new" aria-label={t('newSession.title')}>
  <header>
    <h2>{t('newSession.title')}</h2>
    <button class="close" aria-label={t('newSession.close')} onclick={() => (store.newSessionOpen = false)}>×</button>
  </header>
  {#if block}
    <p class="note" role="status">{t(`newSession.blocked.${block}`)}</p>
  {/if}
  <form onsubmit={open}>
    <fieldset disabled={!!block}>
      <legend>{t('newSession.agent')}</legend>
      {#each agents as a (a.harness)}
        <label>
          <input type="radio" name="agent" value={a.harness} bind:group={program} disabled={!a.enabled} />
          {t(`agents.${a.harness}`)}
          {#if a.reason}<span class="soft">· {t(`newSession.${a.reason}`)}</span>
          {:else if a.unverified}<span class="soft">· {t('newSession.unverified')}</span>{/if}
        </label>
      {/each}
    </fieldset>
    <fieldset disabled={!!block}>
      <legend>{t('newSession.folder')}</legend>
      {#if folders.length}
        <div class="recent" role="group" aria-label={t('newSession.recent')}>
          {#each folders as f (f.cwd)}
            <button type="button" class:on={folder.path === f.cwd} title={f.cwd} onclick={() => (folder.path = f.cwd)}>{f.folder}</button>
          {/each}
        </div>
      {/if}
      <div class="row">
        <label class="field">{t('newSession.path')}<input bind:value={folder.path} spellcheck="false" autocomplete="off" /></label>
        {#if store.transport.chooseFolder}
          <button type="button" class="choose" bind:this={chooser} aria-haspopup="dialog" onclick={choose}>{t('newSession.choose')}</button>
        {/if}
      </div>
      <p class="soft">{t('newSession.pathHint')}</p>
    </fieldset>
    <button type="submit" class="go" disabled={!ready}>{busy ? t('newSession.opening') : t('newSession.open')}</button>
  </form>
  {#if asked}<p class="ok" role="status">{asked}</p>{/if}
  {#if error}<p class="err" role="alert">{error}</p>{/if}
</section>

<style>
  .new { padding: 12px; background: var(--ground); border: 1px solid var(--sheet-edge); display: flex; flex-direction: column; gap: 10px; }
  header { display: flex; align-items: center; }
  h2 { flex: 1; margin: 0; font: 600 14px/1 var(--f-ui); color: var(--ink); }
  .close { background: none; border: none; color: var(--soft); font-size: 20px; line-height: 1; cursor: pointer; }
  form { display: flex; flex-direction: column; gap: 10px; }
  fieldset { border: 1px solid var(--rule); margin: 0; padding: 6px 10px 8px; display: flex; flex-direction: column; gap: 6px; }
  legend { font: 700 11px/1 var(--f-mono); letter-spacing: .06em; text-transform: uppercase; color: var(--soft); padding: 0 4px; }
  label { font: 12px/1.4 var(--f-ui); color: var(--ink); }
  .row { display: flex; align-items: flex-end; gap: 6px; }
  .field { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 4px; }
  .field input { font: 12px/1 var(--f-mono); padding: 6px 8px; background: var(--term); border: 1px solid var(--rule); color: var(--ink); border-radius: 4px; }
  .choose { flex: none; font: 600 12px/1 var(--f-ui); padding: 7px 10px; border: 1px solid var(--edge); border-radius: 4px; background: var(--raised); color: var(--ink); cursor: pointer; }
  .choose:disabled { opacity: .5; cursor: default; }
  .recent { display: flex; flex-wrap: wrap; gap: 6px; }
  .recent button { font: 600 11px/1 var(--f-ui); padding: 5px 8px; border: 1px solid var(--edge); border-radius: 4px; background: var(--raised); color: var(--ink); cursor: pointer; }
  .recent button.on { border-color: var(--orange); }
  .go { align-self: flex-start; font: 600 12px/1 var(--f-ui); padding: 7px 12px; border: 1px solid var(--orange); border-radius: 4px; background: var(--raised); color: var(--ink); cursor: pointer; }
  .go:disabled { opacity: .5; cursor: default; border-color: var(--edge); }
  .note, .soft { margin: 0; font: 11px/1.4 var(--f-mono); color: var(--soft); }
  .ok { margin: 0; font: 12px/1.4 var(--f-ui); color: var(--ok); }
  .err { margin: 0; font: 12px/1.4 var(--f-ui); color: var(--err); overflow-wrap: anywhere; }
</style>
