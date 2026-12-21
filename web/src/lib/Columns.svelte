<script lang="ts">
  import { t } from '../i18n';
  import type { Option } from './live';
  import { percentages } from './percent';
  import { average } from './scale';

  // A scale's results: one column per point, with its ends named underneath.
  type Props = { options: Option[]; results: number[]; low?: string; high?: string; mine?: number };
  let { options, results, low = '', high = '', mine = 0 }: Props = $props();
  const percent = $derived(percentages(results));
  const tallest = $derived(Math.max(1, ...percent));
</script>

<div class="scale">
  <p class="average">{t('average')}: <strong>{average(results)}</strong></p>
  <ol style:--n={options.length}>
    {#each options as o, i (o.id)}
      <li class={{ mine: o.id === mine }}>
        <span class="share">{percent[i]}%</span>
        <span class="track"><span class="bar" style:--p={(percent[i] ?? 0) / tallest}></span></span>
        <b>{o.label}</b>
      </li>
    {/each}
  </ol>
  {#if low || high}<p class="ends"><span dir="auto">{options[0]?.label} · {low}</span><span dir="auto">{options.at(-1)?.label} · {high}</span></p>{/if}
  {#if mine}<p class="quiet">{t('yourAnswer')}: {options.find((o) => o.id === mine)?.label}</p>{/if}
</div>

<style>
  .scale {
    display: grid;
    gap: 0.5em;
  }
  p {
    margin: 0;
  }
  ol {
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    gap: 0.4em;
    height: 9em;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: grid;
    grid-template-rows: auto 1fr auto;
    justify-items: center;
    gap: 0.25em;
    min-height: 0;
  }
  .share {
    font-size: 0.75em;
    font-variant-numeric: tabular-nums;
  }
  .track {
    display: flex;
    align-items: flex-end;
    width: 100%;
    border-radius: 0.3em;
    background: var(--soft);
    overflow: hidden;
  }
  .bar {
    width: 100%;
    height: 100%;
    background: var(--acc);
    transform: scaleY(var(--p));
    transform-origin: bottom;
    transition: transform 0.4s ease-out;
  }
  .mine b {
    color: var(--acc);
    text-decoration: underline;
  }
  .ends {
    display: flex;
    justify-content: space-between;
    gap: 1em;
    color: var(--dim);
    font-size: 0.8em;
  }
  @media (prefers-reduced-motion: reduce) {
    .bar {
      transition: none;
    }
  }
</style>
