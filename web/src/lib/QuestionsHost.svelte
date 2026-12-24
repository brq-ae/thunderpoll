<script lang="ts">
  import { t } from '../i18n';
  import type { Act, State } from './live';
  import QuestionDesk from './QuestionDesk.svelte';

  // Opening audience questions, and the helper link.
  let { s, act, site }: { s: State; act: Act; site: string } = $props();
  let copied = $state(false);
  const link = $derived(s.helper ? `${site}/help#${s.helper}` : '');
  // Folded to one line until the host opens it, so the controls stay near.
  let open = $state(false);
  // Cancelling the helper link cuts the helper off at once, and a new link is a
  // different one, so it asks for a second press.
  let sure = $state(false);
  function cancel() {
    if (!sure) {
      sure = true;
      setTimeout(() => (sure = false), 5000);
      return;
    }
    sure = false;
    act({ do: 'noHelper' });
  }
  const waiting = $derived((s.questions ?? []).filter((q) => q.state === 'waiting').length);
  const shown = $derived((s.questions ?? []).filter((q) => q.state === 'live').length);
  const summary = $derived(!s.qa ? t('qaOff') : [`${t(s.qa === 'open' ? 'openToAll' : 'approveFirst')}`, waiting ? `${waiting} ${t('qaNew')}` : '', `${shown} ${t('qaShown')}`].filter(Boolean).join(' · '));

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
  <h2 id="qa-title">
    <button class="fold" aria-expanded={open} onclick={() => (open = !open)}>
      <span>{t('audienceQuestions')}</span>
      <span class="sum quiet">{summary}</span>
      <span class="chev" aria-hidden="true">{open ? '▴' : '▾'}</span>
    </button>
  </h2>
  {#if !open}
    <!-- folded -->
  {:else if !s.qa}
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
          <button class={{ danger: sure }} onclick={cancel}>{t(sure ? 'cancelHelperSure' : 'cancelHelper')}</button>
        </div>
        {#if sure}<p class="problem" role="alert">{t('cancelHelperHelp')}</p>{/if}
      {:else}
        <p class="quiet">{t('helperHelp')}</p>
        <button onclick={() => act({ do: 'helper' })}>{t('makeHelper')}</button>
      {/if}
    </div>
  {/if}
</section>

<style>
  h2 {
    margin: 0;
    font-size: inherit;
  }
  .fold {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.25rem 0.75rem;
    width: 100%;
    min-height: 3rem;
    padding: 0.75rem 1rem;
    border-radius: 1rem;
    background: var(--soft);
    color: var(--ink);
    text-align: start;
  }
  .fold > span:first-child {
    font-size: 1.125rem;
    font-weight: 700;
  }
  .sum {
    flex: 1;
    font-size: 0.875rem;
    font-weight: 500;
  }
  .chev {
    margin-inline-start: auto;
  }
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
  .danger {
    color: var(--no);
  }
</style>
