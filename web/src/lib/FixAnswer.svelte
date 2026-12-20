<script lang="ts">
  import { t } from '../i18n';
  import type { Act, Given, Poll } from './live';

  let { poll, given = [], act }: { poll: Poll; given?: Given[]; act: Act } = $props();
  let open = $state(false);

  async function fix(order: object) {
    if ((await act({ poll: poll.id, ...order })) === 'ok') open = false;
  }
</script>

<button onclick={() => (open = !open)} aria-expanded={open}>{t('fixAnswer')}</button>
{#if open}
  <div class="fix">
    {#if poll.kind === 'quiz'}
      <p>{t('whichRight')}</p>
      {#each poll.options ?? [] as o (o.id)}
        <button aria-pressed={o.id === poll.correct} onclick={() => fix({ do: 'correct', option: o.id })}>{o.letter} · <bdi>{o.label}</bdi>{o.id === poll.correct ? ' ✓' : ''}</button>
      {/each}
    {:else}
      <p>{t(given.length ? 'acceptToo' : 'nothingElse')}</p>
      {#each given as g (g.text)}
        <button onclick={() => fix({ do: 'accept', text: g.text })}>{t('accept')}: <bdi>{g.text}</bdi> ({g.n})</button>
      {/each}
    {/if}
    <button class="danger" onclick={() => fix({ do: 'cancel' })}>{t('cancelQuestion')}</button>
  </div>
{/if}

<style>
  .fix {
    display: grid;
    gap: 0.5rem;
    padding: 1rem;
    border-radius: 1rem;
    box-shadow: inset 0 0 0 1px var(--hair);
  }
  p {
    margin: 0;
  }
  button {
    overflow-wrap: anywhere;
  }
  [aria-pressed='true'] {
    box-shadow: inset 0 0 0 2px var(--ok);
  }
  .danger {
    color: var(--no);
  }
</style>
