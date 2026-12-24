<script lang="ts">
  import { t } from '../i18n';
  import { toast } from './toast.svelte';

  function undo() {
    const back = toast.now?.undo;
    toast.clear();
    back?.();
  }
</script>

<div role="status">
  {#if toast.now}
    <p>
      {toast.now.text}
      {#if toast.now.undo}
        <button onclick={undo} onpointerenter={() => toast.hold(true)} onpointerleave={() => toast.hold(false)} onfocus={() => toast.hold(true)} onblur={() => toast.hold(false)}>{toast.now.label ?? t('undo')}</button>
      {/if}
    </p>
  {/if}
</div>

<style>
  p {
    pointer-events: none;
    position: fixed;
    inset-block-end: 1.25rem;
    inset-inline: 0;
    z-index: 10;
    display: flex;
    align-items: center;
    gap: 0.75rem;
    width: max-content;
    max-width: calc(100% - 2rem);
    margin: 0 auto;
    padding: 0.625rem 1rem;
    border-radius: 1rem;
    background: var(--night);
    color: #fff;
    box-shadow: 0 0 0 1px #3b377e, 0 8px 24px #0006;
  }
  button {
    pointer-events: auto;
    flex: none;
    background: #2d2a68;
    color: #fff;
  }
</style>
