<script lang="ts">
  import { t } from '../i18n';
  import type { Act, Word } from './live';

  let { poll, words, act, text = false }: { poll: number; words: Word[]; act: Act; text?: boolean } = $props();
</script>

<section class="review" aria-labelledby="review">
  <h2 id="review">{t(text ? 'checkAnswers' : 'checkWords')}</h2>
  {#if words.length}
    <ul>
      {#each words as w (w.text)}
        <li class={{ gone: w.hidden }}>
          <span><bdi>{w.text}</bdi> · {w.n}{w.hidden ? ` · ${t(w.held ? 'heldAnswer' : 'hiddenWord')}` : ''}</span>
          <button onclick={() => act({ do: 'hideWord', poll, text: w.text, hidden: !w.hidden })} aria-label="{t(w.hidden ? 'showWord' : 'hideWord')}: {w.text}">{t(w.hidden ? 'showWord' : 'hideWord')}</button>
        </li>
      {/each}
    </ul>
  {:else}
    <p class="quiet">{t(text ? 'noAnswersYet' : 'noWordsYet')}</p>
  {/if}
</section>

<style>
  ul {
    display: grid;
    gap: 0.25rem;
    max-height: 18rem;
    margin: 0;
    padding: 0;
    overflow-y: auto;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
  }
  li span {
    overflow-wrap: anywhere;
  }
  .gone span {
    text-decoration: line-through;
    color: var(--dim);
  }
  p {
    margin: 0;
  }
</style>
