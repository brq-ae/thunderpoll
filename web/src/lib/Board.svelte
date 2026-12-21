<script lang="ts">
  import type { Line } from './live';

  let { board, podium = false }: { board: Line[]; podium?: boolean } = $props();
</script>

<ol class={{ podium }}>
  {#each board as p, i}
    <li class={{ first: p.place === 1 }} style:--i={board.length - i}>
      <b>{p.place}</b><bdi>{p.name}</bdi><strong>{p.score}</strong>
    </li>
  {/each}
</ol>

<style>
  ol {
    display: grid;
    gap: 0.5em;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    gap: 0.75em;
    padding: 0.4em 0.75em;
    border-radius: 0.6em;
    background: var(--soft);
    color: var(--ink);
    animation: rise 0.4s ease-out backwards;
    animation-delay: calc(var(--i) * 0.12s);
  }
  bdi {
    flex: 1;
    overflow-wrap: anywhere;
  }
  b {
    min-width: 1.25em;
  }
  strong {
    font-variant-numeric: tabular-nums;
  }
  .podium .first {
    font-size: 1.4em;
    background: var(--sun);
    color: var(--night);
  }
  @keyframes rise {
    from {
      opacity: 0;
      transform: translateY(0.75em);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    li {
      animation: none;
    }
  }
</style>
