<script lang="ts">
  import type { Capability } from '$lib/desk/derive';
  import { t } from '$lib/i18n';
  import { features } from '$lib/voice/features';

  let { caps, detailed = false, title = '' }: { caps: Capability[]; detailed?: boolean; title?: string } = $props();
  // «Lettura» is reading aloud: not offered while that is hidden.
  const shown = $derived(caps.filter((c) => features.reading || c.name !== 'read'));
  const mark = { yes: '✓', partial: '½', no: '–', unknown: '?' } as const;
  // A note's placeholders: the hooks state gets its own words ("Hook globali: mancanti").
  const note = (c: Capability) =>
    !c.note ? '' : t(`caps.note.${c.note}`, c.note === 'hooks' ? { state: t(`caps.hooksState.${c.params?.hooks ?? 'missing'}`) } : (c.params ?? {}));
</script>

{#if detailed}
  <table class="caps">
    <caption>{title || t('caps.title')}</caption>
    <tbody>
      {#each shown as c (c.name)}
        <tr class={c.level}>
          <th>{t(`caps.${c.name}`)}</th>
          <td class="lvl">{t(`caps.level.${c.level}`)}</td>
        </tr>
        <!-- The explanation has its own row: a third column is too narrow here. -->
        {#if c.note}<tr><td class="why" colspan="2">{note(c)}</td></tr>{/if}
      {/each}
    </tbody>
  </table>
{:else}
  <ul class="chips" aria-label={t('caps.title')}>
    {#each shown as c (c.name)}
      <li class={c.level} title="{t(`caps.${c.name}`)}: {t(`caps.level.${c.level}`)}{c.note ? ` · ${note(c)}` : ''}">
        <b>{mark[c.level]}</b>{t(`caps.${c.name}`)}
      </li>
    {/each}
  </ul>
{/if}

<style>
  .chips { display: flex; flex-wrap: wrap; gap: 4px; list-style: none; margin: 0; padding: 0 10px 6px; }
  .chips li { font: 10px/1 var(--f-mono); padding: 3px 5px; border: 1px solid var(--rule); color: var(--soft); display: flex; gap: 3px; }
  .chips b { font-weight: 700; }
  .yes { color: var(--ok) !important; }
  .chips .yes { border-color: color-mix(in srgb, var(--ok) 40%, transparent); }
  .no { color: var(--muted) !important; }
  .partial, .unknown { color: var(--text); }
  .caps { width: 100%; border-collapse: collapse; font: 11px/1.3 var(--f-mono); }
  .caps caption { text-align: left; font: 700 11px/1 var(--f-mono); letter-spacing: .06em; text-transform: uppercase; color: var(--soft); padding-bottom: 4px; }
  .caps th { width: 55%; text-align: left; font-weight: 400; color: var(--soft); padding: 2px 8px 2px 0; white-space: nowrap; }
  .caps .lvl { white-space: nowrap; padding-right: 8px; }
  .caps .why { color: var(--muted); padding-bottom: 4px; }
</style>
