<script lang="ts">
  import icon from '../icon.svg';

  let { href }: { href?: string } = $props();
</script>

{#snippet name()}<img src={icon} alt="" width="32" height="32" />Thunderpoll{/snippet}

{#if href}<a {href}>{@render name()}</a>{:else}<span>{@render name()}</span>{/if}

<style>
  a,
  span {
    display: inline-flex;
    align-items: center;
    gap: 0.625rem;
    min-height: 2.75rem;
    color: var(--ink);
    font-weight: 700;
    text-decoration: none;
  }
</style>
