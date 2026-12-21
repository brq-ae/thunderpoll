<script lang="ts">
  import { onMount } from 'svelte';
  import { t } from '../i18n';
  import Board from './Board.svelte';
  import Cloud from './Cloud.svelte';
  import Answers from './Answers.svelte';
  import type { Asked, Line, Option, Word } from './live';
  import Results from './Results.svelte';
  import Columns from './Columns.svelte';

  type Result = { question: string; kind?: string; options?: Option[]; results?: number[]; total: number; right?: number; correct?: number; accepted?: string[]; cancelled?: boolean; low?: string; high?: string; words?: Word[] };
  let { id }: { id: number } = $props();
  let list = $state.raw<Result[]>();
  let winners = $state.raw<Line[]>();
  let asked = $state.raw<Asked[]>();
  let failed = $state(false);

  async function load() {
    failed = false;
    try {
      const res = await fetch(`/host/events/${id}/results`, { signal: AbortSignal.timeout(10_000) });
      if (!res.ok) throw new Error();
      ({ questions: list, winners, asked } = await res.json());
    } catch {
      failed = true;
    }
  }
  onMount(load);
</script>

{#if failed}
  <p class="problem" role="alert">{t('noConnection')}</p>
  <button onclick={load}>{t('tryAgain')}</button>
{:else if list}
  <a class="download" href="/host/events/{id}/results.csv" download>{t('downloadResults')}</a>
  {#if winners?.length}
    <section aria-labelledby="winners">
      <h2 id="winners">{t('winners')}</h2>
      <Board board={winners} />
      <p class="quiet">{t('namesGo')}</p>
    </section>
  {/if}
  {#each list as r, i}
    <section aria-labelledby="r{i}">
      <h2 id="r{i}" dir="auto">{r.question}</h2>
      <p class="quiet">{t('answered')}: {r.total}{#if (r.kind === 'quiz' || r.kind === 'typed') && !r.cancelled}{' · '}{t('gotRight')}: {r.right ?? 0}{/if}</p>
      {#if r.cancelled}<p>{t('notCounted')}</p>{/if}
      {#if r.accepted}<p>{t('theAnswer')}: <strong>{#each r.accepted as a, j}{j ? ' · ' : ''}<bdi>{a}</bdi>{/each}</strong></p>{/if}
      {#if r.words?.length && r.kind === 'text'}<Answers words={r.words} />{:else if r.words?.length}<Cloud words={r.words.slice(0, 60)} />{/if}
      {#if r.options && r.results && r.kind === 'scale'}<Columns options={r.options} results={r.results} low={r.low} high={r.high} />
      {:else if r.options && r.results}<Results options={r.options} results={r.results} correct={r.correct} />{/if}
    </section>
  {:else}
    <p>{t('noResults')}</p>
  {/each}
  {#if asked?.length}
    <section aria-labelledby="asked">
      <h2 id="asked">{t('audienceQuestions')}</h2>
      <ol class="asked">
        {#each asked as q (q.id)}<li><span dir="auto">{q.text}</span> <span class="quiet">· <bdi>{q.name || t('anonymous')}</bdi> · ▲ {q.likes}</span></li>{/each}
      </ol>
    </section>
  {/if}
{/if}

<style>
  section {
    display: grid;
    gap: 0.5rem;
    padding: 1rem;
    border-radius: 1.25rem;
    background: var(--card);
    box-shadow: inset 0 0 0 1px var(--hair);
  }
  h2,
  p {
    margin: 0;
  }
  .download {
    display: flex;
    align-items: center;
    justify-content: center;
    min-height: 2.75rem;
    border-radius: 0.75rem;
    background: var(--soft);
    color: var(--ink);
    font-weight: 600;
    text-decoration: none;
  }
  .asked {
    display: grid;
    gap: 0.5rem;
    margin: 0;
    padding-inline-start: 1.25rem;
    overflow-wrap: anywhere;
  }
  h2 {
    font-size: 1.125rem;
    overflow-wrap: anywhere;
  }
</style>
