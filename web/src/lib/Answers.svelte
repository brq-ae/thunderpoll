<script lang="ts">
  import { onMount } from 'svelte';
  import { t } from '../i18n';
  import type { Word } from './live';

  // Open text answers as cards. On the big screen they turn pages by themselves,
  // because a room cannot scroll.
  let { words, page = 0 }: { words: Word[]; page?: number } = $props();
  let at = $state(0);
  const pages = $derived(page ? Math.max(1, Math.ceil(words.length / page)) : 1);
  const shown = $derived(page ? words.slice((at % pages) * page, (at % pages) * page + page) : words);

  onMount(() => {
    if (!page) return;
    const turn = setInterval(() => (at = (at + 1) % pages), 12000);
    return () => clearInterval(turn);
  });
</script>

<div class="answers">
  {#key at % pages}
    <ul class={{ big: !!page }} style:--cols={Math.min(3, Math.ceil(Math.sqrt(shown.length)))}>
      {#each shown as w (w.text)}
        <li><span dir="auto">{w.text}</span>{#if w.n > 1}<b>× {w.n}</b>{/if}</li>
      {/each}
    </ul>
  {/key}
  {#if pages > 1}<p class="pages" aria-hidden="true">{(at % pages) + 1} / {pages}</p>{/if}
  {#if !words.length}<p class="quiet">{t('noAnswersShown')}</p>{/if}
</div>

<style>
  .answers {
    display: grid;
    gap: 0.75rem;
    width: 100%;
  }
  ul {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 16rem), 1fr));
    gap: 0.75rem;
    margin: 0;
    padding: 0;
    list-style: none;
    animation: fade 0.5s ease-out;
  }
  .big {
    grid-template-columns: repeat(var(--cols), minmax(0, 1fr));
    gap: 0.6em;
  }
  li {
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    gap: 0.5rem;
    padding: 0.875rem 1rem;
    border-radius: 1rem;
    background: var(--card, transparent);
    box-shadow: inset 0 0 0 1px var(--hair);
    overflow-wrap: anywhere;
    line-height: 1.35;
  }
  .big li {
    padding: 0.7em 0.9em;
    border-radius: 0.6em;
    font-size: 0.8em;
    background: var(--card);
  }
  b {
    align-self: flex-end;
    color: var(--acc);
  }
  .pages {
    margin: 0;
    text-align: center;
    color: var(--dim);
  }
  p {
    margin: 0;
  }
  @keyframes fade {
    from {
      opacity: 0;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    ul {
      animation: none;
    }
  }
  @media (max-width: 50rem) {
    .big {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
