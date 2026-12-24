<script lang="ts">
  import { untrack } from 'svelte';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import type { Settings } from '$lib/desk/transport';
  import { asChoice, localePref, LOCALES, setLanguage, t } from '$lib/i18n';
  import { features } from '$lib/voice/features';
  import { showAccelerator } from '$lib/voice/shortcut';
  import { centerPref, setCentered } from '$lib/desk/center.svelte';
  import { flock, setPerProject } from '$lib/pixel/flock.svelte';
  import { setTheme, THEMES, themePref } from '$lib/theme.svelte';
  import { STEPS } from '$lib/desk/trial';
  import AgentsPanel from './AgentsPanel.svelte';
  import NoticeKinds from './NoticeKinds.svelte';
  import Section from './Section.svelte';
  import Diagnosis from './Diagnosis.svelte';
  import TourStart from './TourStart.svelte';
  import TrialStart from './TrialStart.svelte';
  import VoiceSettings from './VoiceSettings.svelte';

  // The two choices of every day, then one closed line for each subject. What is wrong shows on the closed line.
  let { store }: { store: DeskStore } = $props();

  // A copy to edit. Each form saves only its own fields: what is half written in another one stays there.
  const initial = untrack(() => store.settings);
  let draft = $state<Settings | null>(initial ? { ...initial, serveArgs: [...initial.serveArgs] } : null);
  let args = $state(initial?.serveArgs.join(' ') ?? '');
  let notes = $state({ notifications: '', touchBar: '', files: '', daemon: '' });

  async function save(form: keyof typeof notes, patch: Partial<Settings>, ifChanged = false): Promise<boolean> {
    try {
      await store.saveSettings(patch, ifChanged);
      notes[form] = form === 'notifications' || form === 'touchBar' ? '' : t('settings.saved');
      return true;
    } catch (err) {
      notes[form] = String((err as Error).message ?? err);
      return false;
    }
  }

  async function saveNotifications(box: HTMLInputElement) {
    const on = box.checked;
    // Not saved: the box goes back to what is true.
    if (!(await save('notifications', { notifications: on }))) box.checked = !!store.settings?.notifications;
  }

  async function saveTouchBar(box: HTMLInputElement) {
    if (!(await save('touchBar', { touchBar: box.checked }, true))) box.checked = store.settings?.touchBar !== false;
  }

  function saveFiles(e: SubmitEvent) {
    e.preventDefault();
    if (!draft) return;
    const { piperModel, piperProgram, whisperModel, whisperProgram } = draft;
    void save('files', { piperModel, piperProgram, whisperModel, whisperProgram }, true);
  }

  function saveDaemon(e: SubmitEvent) {
    e.preventDefault();
    if (!draft) return;
    const { daemonMode, transport, socketPath, httpUrl } = draft;
    void save('daemon', { daemonMode, transport, socketPath, httpUrl, serveArgs: args.split(/\s+/).filter(Boolean) });
  }

  const sidecarLine = $derived.by(() => {
    const s = store.sidecar;
    if (!s) return '';
    switch (s.state) {
      case 'running': return t('settings.sidecarRunning', { pid: s.pid ?? '?' });
      case 'restarting': return t('settings.sidecarRestarting', { s: Math.ceil((s.restartInMs ?? 0) / 1000) });
      case 'external': return t('settings.sidecarExternal');
      case 'adopted': return t('settings.sidecarAdopted');
      default: return t('settings.sidecarStopped') + (s.error ? ` · ${s.error}` : '');
    }
  });
  const sidecarBad = $derived(store.sidecar?.state === 'stopped' || store.sidecar?.state === 'restarting');

  const st = $derived(store.voiceStatus);
  const voiceNow = $derived([showAccelerator(st?.ptt || store.ptt), t('settings.engineLine', { state: t(`settings.engine.${st?.stt ?? 'unknown'}`) })].filter(Boolean).join(' · '));
  const voiceWarn = $derived([
    ...(st?.pttError ? [t('settings.pttNotRegistered', { error: st.pttError })] : []),
    // A model nobody asked for yet is not something wrong: its button says it. A download that failed is.
    ...(st && st.stt !== 'ready' && st.sttError && st.sttError !== t('core.modelToDownload') ? [t('settings.sttWhy', { reason: st.sttError })] : []),
  ]);

  // Each language is named in itself, so it can be found from the other one.
  const LANGUAGE_NAMES = { en: 'English', it: 'Italiano' } as const;

  const trialNow = $derived(!store.trial.started ? '' : store.trial.step ? t('settings.trialAt', { i: STEPS.indexOf(store.trial.step) + 1, n: STEPS.length }) : t('settings.trialDone'));
</script>

<section class="settings" aria-label={t('settings.title')}>
  <header>
    <h2>{t('settings.title')}</h2>
    <button class="close" aria-label={t('app.close')} onclick={() => (store.settingsOpen = false)}>×</button>
  </header>
  <fieldset class="themes">
    <legend>{t('settings.theme')}</legend>
    {#each THEMES as name}
      <label>
        <input type="radio" name="theme" checked={themePref.name === name} onchange={() => setTheme(name)} />
        <span class="swatch {name}" aria-hidden="true"><i></i></span>
        {t(`settings.themes.${name}`)}
      </label>
    {/each}
  </fieldset>
  <div class="now">
    <label class="toggle"><span>{t('settings.language')}</span>
      <select value={localePref.choice} onchange={(e) => setLanguage(asChoice(e.currentTarget.value))}>
        <option value="system">{t('settings.languageSystem')}</option>
        {#each LOCALES as name}<option value={name} lang={name}>{LANGUAGE_NAMES[name]}</option>{/each}
      </select></label>
    <label class="toggle"><span>{t('app.center')}</span><input type="checkbox" checked={centerPref.on}
      onchange={(e) => setCentered(e.currentTarget.checked)} /></label>
    <label class="toggle"><span>{t('birds.perProject')}<small>{t(flock.perProject ? 'birds.perProjectOn' : 'birds.perProjectOff')}</small></span><input type="checkbox" checked={flock.perProject}
      onchange={(e) => setPerProject(e.currentTarget.checked)} /></label>
    {#if store.settings}
      <label class="toggle" title={t('settings.notificationsHint')}><span>{t('settings.notifications')}<small>{t('settings.notificationsShort')}</small></span><input type="checkbox" checked={!!store.settings.notifications}
        onchange={(e) => saveNotifications(e.currentTarget)} /></label>
      {#if notes.notifications}<p class="note err" role="alert">{notes.notifications}</p>{/if}
      <NoticeKinds {store} settings={store.settings} />
      {#if store.touchBar}
        <label class="toggle"><span>{t('touchBar.title')}<small>{t('touchBar.hint')}</small></span><input type="checkbox" checked={store.settings.touchBar !== false}
          onchange={(e) => saveTouchBar(e.currentTarget)} /></label>
        {#if notes.touchBar}<p class="note err" role="alert">{notes.touchBar}</p>{/if}
      {/if}
    {/if}
  </div>
  <div class="sections">
    <AgentsPanel {store} />
    <Section name="voice" title={t('settings.dictation')} now={voiceNow} warn={voiceWarn}>
      <VoiceSettings {store} />
      {#if draft && draft.piperModel !== undefined}
        <Section name="files" title={t('settings.filesMore')}>
          <form onsubmit={saveFiles}>
            {#if features.reading}
              <label class="field">{t('settings.piperModel')}<input bind:value={draft.piperModel} /></label>
              <label class="field">{t('settings.piperProgram')}<input bind:value={draft.piperProgram} /></label>
            {/if}
            <label class="field">{t('settings.whisperModel')}<input bind:value={draft.whisperModel} /></label>
            <label class="field">{t('settings.whisperProgram')}<input bind:value={draft.whisperProgram} /></label>
            <p class="note">{t('settings.engineFilesHint')}</p>
            <button type="submit">{t('settings.filesSave')}</button>
            {#if notes.files}<p class="note" role="status">{notes.files}</p>{/if}
          </form>
        </Section>
      {/if}
    </Section>
    <Section name="daemon" title={t('settings.daemonAndLink')} now={sidecarBad ? '' : store.sidecar?.state === 'running' ? t('settings.running') : sidecarLine} warn={sidecarBad ? [sidecarLine] : []}>
      {#if !draft}
        <p class="note">{t('settings.browserOnly')}</p>
      {:else}
        <form onsubmit={saveDaemon}>
          <fieldset>
            <legend>{t('settings.daemonMode')}</legend>
            <label><input type="radio" bind:group={draft.daemonMode} value="mock" /> {t('settings.modeMock')}</label>
            <label><input type="radio" bind:group={draft.daemonMode} value="serve" /> {t('settings.modeServe')}</label>
            <label><input type="radio" bind:group={draft.daemonMode} value="external" /> {t('settings.modeExternal')}</label>
          </fieldset>
          {#if draft.daemonMode === 'serve'}
            <label class="field">{t('settings.serveArgs')}<input bind:value={args} /></label>
          {/if}
          <fieldset>
            <legend>{t('settings.transport')}</legend>
            <label><input type="radio" bind:group={draft.transport} value="socket" /> {t('settings.transportSocket')}</label>
            <label><input type="radio" bind:group={draft.transport} value="http" /> {t('settings.transportHttp')}</label>
          </fieldset>
          {#if draft.transport === 'socket'}
            <label class="field">{t('settings.socketPath')}<input bind:value={draft.socketPath} placeholder={t('settings.socketDefault')} /></label>
          {:else}
            <label class="field">{t('settings.httpUrl')}<input bind:value={draft.httpUrl} /></label>
          {/if}
          <button type="submit">{t('settings.save')}</button>
          {#if notes.daemon}<p class="note" role="status">{notes.daemon}</p>{/if}
        </form>
      {/if}
      <p class="note">{[sidecarLine, store.connection.endpoint].filter(Boolean).join(' · ')}</p>
      {#if store.sidecar?.state === 'adopted'}<p class="note">{t('settings.sidecarAdoptedNote')}</p>{/if}
    </Section>
    <Diagnosis {store} />
    <Section name="tour" title={t('tour.title')}><TourStart {store} /></Section>
    <Section name="trial" title={t('trial.title')} now={trialNow}><TrialStart {store} /></Section>
  </div>
</section>

<style>
  .settings { padding: 12px; background: var(--ground); border: 1px solid var(--sheet-edge); display: flex; flex-direction: column; gap: 10px; }
  header { display: flex; align-items: center; }
  h2 { flex: 1; margin: 0; font: 600 14px/1 var(--f-ui); color: var(--ink); }
  .close { background: none; border: none; color: var(--soft); font-size: 20px; line-height: 1; cursor: pointer; }
  .now { display: flex; flex-direction: column; gap: 12px; padding: 4px 0 2px; }
  .toggle { display: flex; align-items: center; gap: 12px; font: 600 13px/1.3 var(--f-ui); cursor: pointer; }
  .toggle span { flex: 1; min-width: 0; }
  .toggle small { display: block; margin-top: 3px; font: 12px/1.35 var(--f-ui); color: var(--soft); }
  .toggle select { font: 12px/1 var(--f-ui); padding: 5px 6px; background: var(--term); border: 1px solid var(--rule); color: var(--ink); border-radius: 4px; }
  .toggle select:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .toggle input { width: 16px; height: 16px; margin: 0; accent-color: var(--ink); }
  .toggle input:focus-visible, button:focus-visible, .field input:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  form { display: flex; flex-direction: column; gap: 10px; }
  fieldset { border: 1px solid var(--rule); margin: 0; padding: 6px 10px 8px; display: flex; flex-direction: column; gap: 4px; }
  legend { font: 700 11px/1 var(--f-mono); letter-spacing: .06em; text-transform: uppercase; color: var(--soft); padding: 0 4px; }
  label { font: 12px/1.4 var(--f-ui); color: var(--ink); }
  .themes { flex-direction: row; gap: 8px; }
  .themes label {
    position: relative; flex: 1; display: flex; flex-direction: column; align-items: center; gap: 6px;
    padding: 8px 4px; border: 1px solid transparent; border-radius: 8px; cursor: pointer;
  }
  .themes label:hover { background: var(--hover); }
  .themes label:has(:checked) { border-color: var(--ink); font-weight: 600; }
  .themes label:has(:focus-visible) { outline: 2px solid var(--focus); outline-offset: 2px; }
  .themes input { position: absolute; opacity: 0; pointer-events: none; }
  /* A small pill in the theme's own colours, whatever theme is on: the values of themes.css. */
  .swatch { display: grid; place-items: center; width: 62px; height: 22px; border: 1px solid #4d4d4d; border-radius: 12px; background: #000; }
  .swatch i { width: 22px; height: 5px; border-radius: 3px; background: #ff7a1a; }
  .swatch.carta { background: #fbf6ec; border-color: #cbbda5; }
  .swatch.carta i { background: #b93c0a; }
  .swatch.tramonto { background: linear-gradient(170deg, #4a2fa8, #2b1a69 70%); border-color: #a895ff; }
  .swatch.tramonto i { background: #ffc53d; }
  .field { display: flex; flex-direction: column; gap: 4px; }
  .field input { font: 12px/1 var(--f-mono); padding: 6px 8px; background: var(--term); border: 1px solid var(--rule); color: var(--ink); border-radius: 4px; }
  button[type='submit']:hover { background: var(--raised); }
  button[type='submit'] { align-self: flex-start; font: 600 12px/1 var(--f-ui); padding: 7px 12px; border: 1px solid var(--edge); border-radius: 6px; background: transparent; color: var(--ink); cursor: pointer; }
  .note { margin: 0; font: 11px/1.4 var(--f-mono); color: var(--soft); overflow-wrap: anywhere; }
  .note.err { color: var(--err); }
</style>
