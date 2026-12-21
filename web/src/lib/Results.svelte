<script lang="ts">
  import { t } from '../i18n';
  import type { Option } from './live';
  import { percentages } from './percent';

  type Props = { options: Option[]; results: number[]; mine?: number; colourful?: boolean; correct?: number };
  let { options, results, mine = 0, colourful = false, correct = 0 }: Props = $props();
  const percent = $derived(percentages(results));
</script>

<ol class={{ colourful, marked: correct }}>
  {#each options as o, i (o.id)}
    <li class={[`c${i}`, { good: o.id === correct }]}>
      <div class="line">
        <b aria-hidden="true">{o.letter}</b>
        <span class="label"><span dir="auto">{o.label}</span>{#if o.id === correct}<small class="right">✓ {t('correct')}</small>{/if}{#if o.id === mine}<small>{correct ? '' : '✓ '}{t('yourAnswer')}</small>{/if}</span>
        <strong>{percent[i]}%</strong>
      </div>
      <div class="track"><div class="bar" style:--p={(percent[i] ?? 0) / 100}></div></div>
    </li>
  {/each}
</ol>

<style>
  ol {
    display: grid;
    gap: 0.7em;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .line {
    display: flex;
    align-items: center;
    gap: 0.6em;
  }
  b {
    flex: none;
    display: grid;
    place-items: center;
    width: 1.7em;
    height: 1.7em;
    border-radius: 0.4em;
    background: var(--c);
    color: var(--t);
  }
  .label {
    flex: 1;
    overflow-wrap: anywhere;
  }
  small {
    display: block;
    color: var(--dim);
  }
  .track {
    height: 0.65em;
    margin-block-start: 0.4em;
    border-radius: 1em;
    overflow: hidden;
    background: var(--soft);
  }
  .bar {
    height: 100%;
    border-radius: 1em;
    background: var(--acc);
    transform: scaleX(var(--p));
    transform-origin: left;
    transition: transform 0.4s ease-out;
    animation: grow 0.7s cubic-bezier(0.2, 0.8, 0.2, 1);
  }
  .colourful .bar {
    background: var(--c);
  }
  .marked .bar {
    background: var(--line);
  }
  .marked .good .bar {
    background: var(--ok);
  }
  .right {
    color: var(--ok);
    font-weight: 700;
  }
  :global([dir='rtl']) .bar {
    transform-origin: right;
  }
  @keyframes grow {
    from {
      transform: scaleX(0);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .bar {
      animation: none;
      transition: none;
    }
  }
</style>
