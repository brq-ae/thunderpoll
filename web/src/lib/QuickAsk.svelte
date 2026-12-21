<script lang="ts">
  import { t } from '../i18n';
  import type { Act } from './live';

  // A question the host asks aloud, without preparing it.
  let { act }: { act: Act } = $props();
  let open = $state(false);
  const kinds = [
    ['yesno', 'quickYesNo'],
    ['abcd', 'quickABCD'],
    ['scale', 'quickScale'],
    ['cloud', 'quickCloud'],
    ['text', 'quickText'],
  ] as const;

  async function ask(kind: string) {
    if ((await act({ do: 'quick', kind })) === 'ok') open = false;
  }
</script>

<button aria-expanded={open} onclick={() => (open = !open)}>{t('askNow')}</button>
{#if open}
  <div class="sheet">
    <p>{t('askNowHelp')}</p>
    <div class="kinds">
      {#each kinds as [kind, label] (kind)}<button onclick={() => ask(kind)}>{t(label)}</button>{/each}
    </div>
  </div>
{/if}

<style>
  .sheet {
    display: grid;
    gap: 0.5rem;
    padding: 1rem;
    border-radius: 1rem;
    box-shadow: inset 0 0 0 1px var(--hair);
  }
  p {
    margin: 0;
  }
  .kinds {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.5rem;
  }
</style>
