<script lang="ts">
  import { onMount } from 'svelte';
  import { t } from '../i18n';
  import type { Option } from './live';
  import Results from './Results.svelte';

  type Result = { question: string; options: Option[]; results: number[] };
  let { id }: { id: number } = $props();
  let list = $state.raw<Result[]>();
  let failed = $state(false);

  async function load() {
    failed = false;
    try {
      const res = await fetch(`/host/events/${id}/results`, { signal: AbortSignal.timeout(10_000) });
      if (!res.ok) throw new Error();
      list = await res.json();
    } catch {
      failed = true;
    }
  }
  onMount(load);
  const total = (r: Result) => r.results.reduce((a, b) => a + b, 0);
</script>

{#if failed}
  <p class="problem" role="alert">{t('noConnection')}</p>
  <button onclick={load}>{t('tryAgain')}</button>
{:else if list}
  {#each list as r, i}
    <section aria-labelledby="r{i}">
      <h2 id="r{i}" dir="auto">{r.question}</h2>
      <p class="quiet">{t('answered')}: {total(r)}</p>
      <Results options={r.options} results={r.results} />
    </section>
  {:else}
    <p>{t('noResults')}</p>
  {/each}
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
  h2 {
    font-size: 1.125rem;
    overflow-wrap: anywhere;
  }
</style>
