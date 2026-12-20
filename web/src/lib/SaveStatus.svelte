<script lang="ts">
  import { t, type Text } from '../i18n';
  import type { Autosave } from './autosave.svelte';

  let { save, refused }: { save: Autosave; refused: Text } = $props();
</script>

<p role="status" class={{ problem: save.status === 'refused' || save.status === 'offline', quiet: save.status === 'saving', ok: save.status === 'saved' }}>{#if save.status === 'saving'}{t('savingNow')}{:else if save.status === 'saved'}✓ {t('savedNow')}{:else if save.status === 'offline'}{t('notSaved')}{:else if save.status === 'refused'}{t(refused)}{/if}</p>

<style>
  p {
    min-height: 1.5rem;
    margin: 0;
    font-size: 0.875rem;
  }
  .ok {
    color: var(--ok);
  }
</style>
