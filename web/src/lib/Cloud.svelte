<script lang="ts">
  import type { Word } from './live';

  let { words }: { words: Word[] } = $props();
  const most = $derived(Math.max(1, ...words.map((w) => w.n)));
</script>

<ul>
  {#each words as w, i (w.text)}
    <li class={{ top: w.n === most }} style:order={(i * 7) % 11} style:--s={0.9 + 2.1 * Math.sqrt(w.n / most)} style:--d="{(words.length - i) * 0.05}s"><bdi>{w.text}</bdi></li>
  {/each}
</ul>

<style>
  ul {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: center;
    gap: 0.2em 0.9em;
    margin: 0;
    padding: 0;
    list-style: none;
    font-weight: 700;
    line-height: 1.2;
  }
  li {
    font-size: calc(var(--s) * 1em);
    overflow-wrap: anywhere;
    animation: pop 0.4s ease-out backwards;
    animation-delay: var(--d);
  }
  .top {
    color: var(--acc);
  }
  @keyframes pop {
    from {
      opacity: 0;
      transform: scale(0.6);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    li {
      animation: none;
    }
  }
</style>
