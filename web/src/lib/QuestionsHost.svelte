<script lang="ts">
  import { t } from '../i18n';
  import type { Act, State } from './live';
  import QuestionDesk from './QuestionDesk.svelte';

  // Opening audience questions, and the helper link.
  let { s, act, site }: { s: State; act: Act; site: string } = $props();
  let copied = $state(false);
  const link = $derived(s.helper ? `${site}/help/${s.helper}` : '');

  async function copy() {
    try {
      await navigator.clipboard.writeText(link);
      copied = true;
      setTimeout(() => (copied = false), 2500);
    } catch {
      copied = false; // the link stays visible to copy by hand
    }
  }
</script>

<section class="qa" aria-labelledby="qa-title">
  <h2 id="qa-title">{t('audienceQuestions')}</h2>
  {#if !s.qa}
    <p>{t('letThemAsk')}</p>
    <div class="row">
      <button onclick={() => act({ do: 'qa', mode: 'open' })}>{t('openToAll')}</button>
      <button onclick={() => act({ do: 'qa', mode: 'approve' })}>{t('approveFirst')}</button>
    </div>
    <p class="quiet">{t('approveHelp')}</p>
  {:else}
    <p><strong>{t(s.qa === 'open' ? 'openToAll' : 'approveFirst')}</strong> · {t('filterHelp')}</p>
    <div class="row">
      <button onclick={() => act({ do: 'qa', mode: s.qa === 'open' ? 'approve' : 'open' })}>{t(s.qa === 'open' ? 'switchToApprove' : 'switchToOpen')}</button>
      <button onclick={() => act({ do: 'qa', mode: 'closed' })}>{t('closeQuestions')}</button>
    </div>
    <QuestionDesk questions={s.questions ?? []} {act} host spotlight={s.spotlight?.id} />
    <div class="helper">
      {#if link}
        <p>{t('helperActive')}</p>
        <p class="link" dir="ltr">{link}</p>
        <div class="row">
          <button onclick={copy}>{copied ? `✓ ${t('copied')}` : t('copyHelper')}</button>
          <button onclick={() => act({ do: 'noHelper' })}>{t('cancelHelper')}</button>
        </div>
      {:else}
        <p class="quiet">{t('helperHelp')}</p>
        <button onclick={() => act({ do: 'helper' })}>{t('makeHelper')}</button>
      {/if}
    </div>
  {/if}
</section>

<style>
  .qa,
  .helper {
    display: grid;
    gap: 0.625rem;
  }
  .helper {
    padding-block-start: 0.625rem;
    border-block-start: 1px solid var(--hair);
  }
  h2,
  p {
    margin: 0;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .link {
    font-size: 0.875rem;
    overflow-wrap: anywhere;
  }
</style>
