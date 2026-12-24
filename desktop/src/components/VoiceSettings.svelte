<script lang="ts">
  import { untrack } from 'svelte';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { t } from '$lib/i18n';
  import { features } from '$lib/voice/features';
  import { acceleratorOf, showAccelerator, validAccelerator } from '$lib/voice/shortcut';

  // The voice's settings: automatic announcements (off by default), the
  // push-to-talk shortcut, and the state of the engines. They go to the
  // voice layer (voice_settings), which saves and applies them.
  let { store }: { store: DeskStore } = $props();

  let announcements = $state(untrack(() => store.voiceStatus?.announcements ?? store.settings?.announcements ?? false));
  let ptt = $state(untrack(() => store.voiceStatus?.ptt || store.ptt));
  let recording = $state(false);
  let note = $state('');
  let input = $state<HTMLInputElement>();

  // «Registra» moves the focus to the field, which catches the next key press (Esc cancels).
  function toggleRecord() {
    recording = !recording;
    if (recording) input?.focus();
  }

  const valid = $derived(validAccelerator(ptt));
  // The model comes only from this button. It stays while the model arrives, and keeps the focus.
  const toDownload = $derived(!!store.voiceStatus?.sttDownload);
  let asked = $state(false);
  async function download() {
    if (!toDownload) return;
    asked = true;
    await store.downloadModel().catch((e) => (note = String(e.message ?? e)));
  }

  const fake = $derived(store.voice.kind === 'fake');

  function record(e: KeyboardEvent) {
    if (!recording) return;
    e.preventDefault();
    if (e.key === 'Escape') {
      recording = false;
      return;
    }
    const acc = acceleratorOf(e);
    if (acc) {
      ptt = acc;
      recording = false;
    }
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (!valid) return;
    note = '';
    try {
      await store.saveVoiceSettings({ announcements, ptt });
      note = fake ? t('settings.voiceUnavailable') : t('settings.voiceSaved');
    } catch (err) {
      note = String((err as Error).message ?? err);
    }
  }

</script>

<form class="voice" onsubmit={save} aria-label={t('settings.voice')}>
  <div class="fields">
    {#if features.reading}
      <label class="check"><input type="checkbox" bind:checked={announcements} /> {t('settings.announcements')}</label>
      <p class="note">{t('settings.announcementsHint')}</p>
    {/if}

    {#if toDownload || (asked && store.voiceStatus?.stt === 'missing')}
      <p class="note">{t('settings.modelDownloadHint')}</p>
      <button type="button" aria-disabled={!toDownload} onclick={download}>{t('settings.modelDownload')}</button>
    {/if}
    <label class="field" for="ptt">{t('settings.ptt')}</label>
    <div class="row">
      <input id="ptt" bind:this={input} bind:value={ptt} onkeydown={record} readonly={recording} aria-invalid={!valid}
        placeholder={recording ? t('settings.pttRecording') : ''} class:recording />
      <button type="button" onclick={toggleRecord} aria-pressed={recording}>
        {recording ? t('settings.pttRecording') : t('settings.pttRecord')}
      </button>
    </div>
    <p class="note" class:err={!valid}>{valid ? `${showAccelerator(ptt)} · ${t('settings.pttHint')}` : t('settings.pttInvalid')}</p>
    <p class="note">{t('settings.voiceApprovals')}</p>

    {#if features.reading}<p class="note">{t('settings.tts')}: {t(`settings.engine.${store.voiceStatus?.tts ?? 'unknown'}`)}</p>{/if}
    <button type="submit" disabled={!valid}>{t('settings.voiceSave')}</button>
    {#if note}<p class="note" role="status">{note}</p>{/if}
  </div>
</form>

<style>
  .fields { display: flex; flex-direction: column; gap: 8px; }
  label { font: 12px/1.4 var(--f-ui); color: var(--ink); }
  .row { display: flex; gap: 6px; }
  .row input { flex: 1; min-width: 0; font: 12px/1 var(--f-mono); padding: 6px 8px; background: var(--term); border: 1px solid var(--rule); color: var(--ink); border-radius: 4px; }
  .row input.recording { border-color: var(--orange); }
  .row input[aria-invalid='true'] { border-color: var(--err); }
  button { align-self: flex-start; font: 600 12px/1 var(--f-ui); padding: 7px 12px; border: 1px solid var(--edge); border-radius: 6px; background: transparent; color: var(--ink); cursor: pointer; }
  button:disabled, button[aria-disabled='true'] { opacity: .5; cursor: default; }
  .note { margin: 0; font: 11px/1.4 var(--f-mono); color: var(--soft); overflow-wrap: anywhere; }
  .note.err { color: var(--err); }
</style>
