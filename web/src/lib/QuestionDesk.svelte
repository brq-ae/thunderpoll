<script lang="ts">
  import { t } from '../i18n';
  import type { Act, Asked } from './live';

  // The host's and the helper's list of audience questions.
  type Props = { questions: Asked[]; act: Act; host: boolean; spotlight?: number };
  let { questions, act, host, spotlight = 0 }: Props = $props();
  const waiting = $derived(questions.filter((q) => q.state === 'waiting').length);
</script>

{#if questions.length}
  {#if waiting}<p><strong>{t('waitingCount')}: {waiting}</strong></p>{/if}
  <ol class="desk">
    {#each questions as q (q.id)}
      <li class={{ gone: q.state === 'hidden', up: q.id === spotlight }}>
        <p dir="auto">{q.text}</p>
        <p class="quiet">
          <bdi>{q.name || t('anonymous')}</bdi> · ▲ {q.likes}
          {#if q.state === 'waiting'}· {t(q.held ? 'heldByFilter' : 'waitingApproval')}{/if}
          {#if q.state === 'hidden'}· {t('hiddenWord')}{/if}
          {#if q.suggested}· <strong>{t(host ? 'helperSuggests' : 'youSuggested')}</strong>{/if}
          {#if q.id === spotlight}· <strong>{t('onScreenNow')}</strong>{/if}
        </p>
        <div class="do">
          {#if q.state !== 'live'}<button onclick={() => act({ do: 'approve', asked: q.id })} aria-label="{t('approve')}: {q.text}">{t('approve')}</button>{/if}
          {#if q.state !== 'hidden'}<button onclick={() => act({ do: host ? 'hideQuestion' : 'hide', asked: q.id })} aria-label="{t('hideWord')}: {q.text}">{t('hideWord')}</button>{/if}
          {#if host && q.state === 'live'}
            {#if q.id === spotlight}<button onclick={() => act({ do: 'unshow' })}>{t('offScreen')}</button>
            {:else}<button onclick={() => act({ do: 'show', asked: q.id })} aria-label="{t('onScreen')}: {q.text}">{t('onScreen')}</button>{/if}
          {/if}
          {#if !host && q.state !== 'hidden'}<button aria-pressed={!!q.suggested} onclick={() => act({ do: 'suggest', asked: q.id })} aria-label="{t('suggest')}: {q.text}">{t('suggest')}</button>{/if}
        </div>
      </li>
    {/each}
  </ol>
{:else}
  <p class="quiet">{t('noQuestionsYet')}</p>
{/if}

<style>
  p {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .desk {
    display: grid;
    gap: 0.5rem;
    max-height: 28rem;
    margin: 0;
    padding: 0;
    overflow-y: auto;
    list-style: none;
  }
  li {
    display: grid;
    gap: 0.25rem;
    padding: 0.75rem;
    border-radius: 0.75rem;
    background: var(--soft);
  }
  .gone > p:first-child {
    text-decoration: line-through;
    color: var(--dim);
  }
  .up {
    box-shadow: inset 0 0 0 2px var(--acc);
  }
  .quiet {
    font-size: 0.875rem;
  }
  .do {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  [aria-pressed='true'] {
    box-shadow: inset 0 0 0 2px var(--acc);
  }
</style>
