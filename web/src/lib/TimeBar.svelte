<script lang="ts">
  import { t } from '../i18n';

  let { left, of }: { left: number; of: number } = $props();
  const seconds = $derived(Math.max(0, Math.ceil(left / 1000)));
</script>

<div class="track" aria-hidden="true"><div style:--p={Math.min(1, Math.max(0, left / of))}></div></div>
<p role="timer">{seconds ? `${t('timeLeft')}: ${seconds}` : t('bonusOver')}</p>

<style>
  .track {
    height: 0.5em;
    border-radius: 1em;
    overflow: hidden;
    background: var(--soft);
  }
  .track div {
    height: 100%;
    border-radius: 1em;
    background: var(--acc);
    transform: scaleX(var(--p));
    transform-origin: left;
    transition: transform 0.2s linear;
  }
  :global([dir='rtl']) .track div {
    transform-origin: right;
  }
  p {
    margin: 0.25rem 0 0;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
</style>
