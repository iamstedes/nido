<script lang="ts">
  import type { Harness } from '$contract/desk-api';
  import type { DeskStore } from '$lib/desk/store.svelte';
  import { agentCapabilities } from '$lib/desk/derive';
  import { t } from '$lib/i18n';
  import Capabilities from './Capabilities.svelte';
  import Section from './Section.svelte';

  // One closed line for each tool: found or not, its version and its hooks. The table is inside.
  let { store }: { store: DeskStore } = $props();
  const harnesses = ['claude', 'codex'] as const;
  const server = $derived(store.tree?.server);
  const info = (h: Harness) => server?.agents?.find((x) => x.harness === h);
  const hooks = (h: Harness) => (h === 'claude' ? server?.hooksClaude : server?.hooksCodex);

  function now(h: Harness): string {
    const a = info(h);
    if (a && !a.found) return t('settings.notFound');
    const state = needsHooks(h) ? undefined : hooks(h);
    // A daemon older than 1.4 does not say if the tool is there, but knows the hooks.
    return [!a ? t('caps.note.noInfo') : a.version ? t('agents.version', { v: a.version }) : t('settings.found'), ...(state ? [t('settings.hooks', { state: t(`caps.hooksState.${state}`) })] : [])].join(' · ');
  }
  /** Hooks the person has to put right; Codex's trust is given in Codex. */
  const needsHooks = (h: Harness) => !!info(h)?.found && ['missing', 'partial', 'outdated'].includes(hooks(h) ?? '');
  function untested(h: Harness): string {
    const a = info(h);
    if (a?.versionTested !== 'no') return '';
    return server?.claudeTested ? t('version.untested', { tested: server.claudeTested }) : t('version.untestedNoList');
  }
</script>

{#each harnesses as h (h)}
  <Section name={h} title={t(`agents.${h}`)} now={now(h)} needs={needsHooks(h) ? t('settings.hooksNeeded', { state: t(`caps.hooksState.${hooks(h)}`) }) : ''} note={untested(h)}>
    <Capabilities caps={agentCapabilities(store.tree, h, { nativeFocus: store.nativeFocus })} detailed />
  </Section>
{/each}
