<script lang="ts">
  import { chosenKinds, NOTICE_KINDS, type NoticeKind } from '$lib/desk/notices';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import type { Settings } from '$lib/desk/transport';
  import { t } from '$lib/i18n';
  import Section from './Section.svelte';

  // Which events send a system notification. It can be chosen while they are off: the closed line says so.
  let { store, settings }: { store: DeskStore; settings: Settings } = $props();

  const chosen = $derived(chosenKinds(settings));
  const all = $derived(chosen.length === NOTICE_KINDS.length);
  const now = $derived(
    !settings.notifications ? t('noticeKinds.off')
    : all ? t('noticeKinds.all')
    : chosen.length ? chosen.map((k) => t(`noticeKinds.${k}`)).join(' · ')
    : t('noticeKinds.none'),
  );
  let failed = $state('');

  async function save(patch: Partial<Settings>) {
    try {
      // Only if changed: the app reads a save with nothing new as «reconnect».
      await store.saveSettings(patch, true);
      failed = '';
    } catch (err) {
      failed = String((err as Error).message ?? err);
    }
  }

  async function toggle(kind: NoticeKind, box: HTMLInputElement) {
    await save({ [kind]: box.checked });
    // Not saved: the box goes back to what is true.
    if (failed) box.checked = chosen.includes(kind);
  }

  const pick = (on: boolean) => save(Object.fromEntries(NOTICE_KINDS.map((k) => [k, on])));
</script>

<Section name="notices" title={t('noticeKinds.title')} {now} warn={failed ? [failed] : []}>
  <fieldset aria-describedby="notice-kinds-covers">
    <legend>{t('noticeKinds.legend')}</legend>
    {#each NOTICE_KINDS as kind (kind)}
      <label>
        <span>{t(`noticeKinds.${kind}`)}<small>{t(`noticeKinds.${kind}Hint`)}</small></span>
        <input type="checkbox" checked={chosen.includes(kind)} onchange={(e) => toggle(kind, e.currentTarget)} />
      </label>
    {/each}
    <div class="quick">
      <button type="button" aria-pressed={all} onclick={() => pick(true)}>{t('noticeKinds.pickAll')}</button>
      <button type="button" aria-pressed={!chosen.length} onclick={() => pick(false)}>{t('noticeKinds.pickNone')}</button>
    </div>
  </fieldset>
  <p id="notice-kinds-covers">{t('noticeKinds.covers')}</p>
</Section>

<style>
  fieldset { border: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 10px; }
  legend { font: 12px/1.35 var(--f-ui); color: var(--soft); padding: 0 0 8px; }
  label { display: flex; align-items: center; gap: 12px; font: 13px/1.3 var(--f-ui); color: var(--ink); cursor: pointer; }
  label span { flex: 1; min-width: 0; }
  small { display: block; margin-top: 2px; font: 12px/1.35 var(--f-ui); color: var(--soft); }
  input { width: 16px; height: 16px; margin: 0; accent-color: var(--ink); }
  .quick { display: flex; gap: 8px; }
  button { font: 600 12px/1 var(--f-ui); padding: 7px 12px; border: 1px solid var(--rule); border-radius: 6px; background: transparent; color: var(--ink); cursor: pointer; }
  button:hover { background: var(--raised); }
  button[aria-pressed='true'] { border-color: var(--ink); }
  input:focus-visible, button:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  p { margin: 0; font: 12px/1.4 var(--f-ui); color: var(--soft); }
</style>
