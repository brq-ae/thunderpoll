<script lang="ts">
  import icon from '../icon.svg';

  let { href }: { href?: string } = $props();
</script>

<!-- The name is written as in the logo. -->
{#snippet name()}<img src={icon} alt="" width="32" height="32" /><span class="word">thunderpoll</span>{/snippet}

{#if href}<a class="brand" {href}>{@render name()}</a>{:else}<span class="brand">{@render name()}</span>{/if}

<style>
  .brand {
    display: inline-flex;
    align-items: center;
    gap: 0.625rem;
    min-height: 2.75rem;
    color: var(--ink);
    font-weight: 700;
    text-decoration: none;
  }
  .word {
    color: var(--link);
    font-size: 1.125rem;
    letter-spacing: -0.01em;
  }
</style>
