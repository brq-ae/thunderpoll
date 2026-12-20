<script lang="ts">
  import { t } from '../i18n';
  import type { Act, Listed } from './live';
  import QuestionCard from './QuestionCard.svelte';
  import { toast } from './toast.svelte';

  let { polls, act }: { polls: Listed[]; act: Act } = $props();
  let open = $state(0);
  let busy = $state(false);

  // Only questions that were not asked yet can change places.
  const firstReady = $derived(polls.findIndex((p) => p.phase === 'ready'));

  async function add() {
    if (busy) return;
    busy = true;
    const before = new Set(polls.map((p) => p.id));
    if ((await act({ do: 'add', question: '', options: [] })) === 'ok') open = polls.find((p) => !before.has(p.id))?.id ?? 0;
    busy = false;
  }

  async function remove(p: Listed, at: number) {
    if ((await act({ do: 'remove', poll: p.id })) !== 'ok') return;
    toast.show(t('questionRemoved'), () => act({ do: 'add', question: p.question, options: p.options, live: p.live, at }));
  }

  function move(p: Listed, at: number) {
    if (at >= firstReady && at < polls.length) act({ do: 'place', poll: p.id, at });
  }
</script>

<section aria-label={t('questions')}>
  <h2>{t('questions')}</h2>
  {#if polls.length}
    <ol>
      {#each polls as p, i (p.id)}
        {#if p.phase === 'ready'}
          <QuestionCard {p} {act} number={i + 1} first={i === firstReady} last={i === polls.length - 1} open={open === p.id} toggle={() => (open = open === p.id ? 0 : p.id)} move={(by) => move(p, i + by)} remove={() => remove(p, i)} />
        {:else}
          <li><strong><span class="quiet">{i + 1}.</span> <span dir="auto">{p.question}</span></strong> <span class="quiet small">{p.phase === 'open' ? t('openNow') : t('asked')}</span></li>
        {/if}
      {/each}
    </ol>
  {:else}
    <p class="quiet">{t('noQuestions')}</p>
  {/if}
  <button onclick={add}>+ {t('addQuestion')}</button>
</section>

<style>
  section {
    display: grid;
    gap: 0.75rem;
  }
  h2,
  p {
    margin: 0;
  }
  h2 {
    font-size: 1.25rem;
  }
  ol {
    margin: 0;
    padding: 0;
    list-style: none;
    border-radius: 1.25rem;
    background: var(--card);
    box-shadow: inset 0 0 0 1px var(--hair);
  }
  ol > :global(li + li) {
    border-block-start: 1px solid var(--hair);
  }
  li {
    padding: 0.875rem 1rem;
    overflow-wrap: anywhere;
  }
  .small {
    display: block;
    font-size: 0.875rem;
  }
</style>
