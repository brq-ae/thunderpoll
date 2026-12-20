<script lang="ts">
  import { onMount } from 'svelte';
  import { t } from './i18n';
  import Credit from './lib/Credit.svelte';
  import { follow, pause, type State, type You } from './lib/live';
  import Results from './lib/Results.svelte';

  let { code, state: first, you: mine }: { code: string; state: State; you: You } = $props();

  // svelte-ignore state_referenced_locally
  let s = $state.raw(first);
  // svelte-ignore state_referenced_locally
  let saved = $state.raw(mine);
  let sending = $state.raw<You | null>(null);
  let slow = $state(false);
  let lateFor = $state(0);
  let online = $state(true);
  let news = $state('');

  const poll = $derived(s.poll);
  const chosen = $derived(!poll ? 0 : sending?.poll === poll.id ? sending.option : saved.poll === poll.id ? saved.option : 0);

  onMount(() =>
    follow(`/p/${code}`, {
      state(next) {
        if (next.phase !== s.phase || next.poll?.id !== s.poll?.id) {
          if (next.phase === 'open') news = `${t('newQuestion')}: ${next.poll?.question}`;
          else if (next.phase === 'shown') news = t('resultsShown');
          else news = '';
        }
        s = next;
      },
      you(y) {
        if (y.poll !== saved.poll || y.seq > saved.seq) saved = y;
      },
      online: (ok) => (online = ok),
    }),
  );

  function choose(option: number) {
    if (!poll || s.phase !== 'open' || option === chosen) return;
    const idle = !sending;
    // Always above the last number, even if this phone's clock is wrong.
    const last = Math.max(saved.poll === poll.id ? saved.seq : 0, sending?.seq ?? 0);
    sending = { poll: poll.id, option, seq: Math.max(Date.now(), last + 1) };
    if (idle) deliver();
  }

  // Keeps trying until the server confirms. "Saved" is only shown after that.
  async function deliver() {
    let wait = 400;
    while (sending) {
      const vote = sending;
      try {
        const res = await fetch(`/p/${code}/vote`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(vote),
          signal: AbortSignal.timeout(8000),
        });
        if (res.ok) {
          const got: You & { open: boolean } = await res.json();
          if (got.poll !== saved.poll || got.seq >= saved.seq) saved = got;
          if (!got.open && got.seq !== vote.seq) lateFor = vote.poll;
          if (sending === vote) sending = null;
          slow = false;
          wait = 400;
          continue;
        }
        if (res.status < 500 && res.status !== 429) {
          sending = null; // the server understood and said no; asking again won't help
          lateFor = vote.poll;
          break;
        }
      } catch {
        // no connection: try again below
      }
      slow = true;
      await pause(wait + Math.random() * 300);
      wait = Math.min(wait * 2, 4000);
    }
    slow = false;
  }
</script>

<svelte:head><title>{s.title}</title></svelte:head>

<main class="phone">
  {#if s.rehearsal}<p class="mark">{t('rehearsal')}</p>{/if}
  <p class="event" dir="auto">{s.title}</p>
  {#if !poll}
    <div class="centre">
      {#if s.phase === 'ended'}
        <h1>{t(s.rehearsal ? 'rehearsalOver' : 'eventOver')}</h1>
        <p class="quiet">{t('thanks')}</p>
      {:else if s.phase === 'soon'}
        <h1>{t('notYet')}</h1>
        <p class="quiet">{t('notYetHelp')}</p>
      {:else}
        <h1>{t('youreIn')}</h1>
        <p class="quiet">{t('waitHere')}</p>
      {/if}
    </div>
  {:else}
    <h1 dir="auto">{poll.question}</h1>
    {#if s.phase === 'open' || s.phase === 'closing'}
      <div class="options">
        {#each poll.options as o, i (o.id)}
          <button class="option c{i}" aria-pressed={o.id === chosen} aria-disabled={s.phase === 'closing' ? 'true' : undefined} onclick={() => choose(o.id)}>
            <b aria-hidden="true">{o.letter}</b><span dir="auto">{o.label}</span>
          </button>
        {/each}
      </div>
    {/if}
    <p class={['status', { good: s.phase === 'open' && chosen && !sending, reserve: s.phase === 'open' }]} role="status">{#if sending}{slow ? t('retrying') : t('sending')}{:else if lateFor === poll.id}{t('late')}{:else if s.phase === 'open'}{chosen ? `✓ ${t('saved')}` : t('choose')}{:else if s.phase === 'closing'}{t('collecting')}{:else if s.phase === 'hidden'}{t('finished')}{/if}</p>
    {#if s.results}<Results options={poll.options} results={s.results} mine={chosen} />{/if}
  {/if}
  {#if !online}<p class="offline" role="status">{t('reconnecting')}</p>{/if}
  <p class="unseen" role="status">{news}</p>
</main>
{#if !poll}<Credit />{/if}

<style>
  .centre {
    margin-block: 30dvh 10dvh;
    text-align: center;
  }
  .status {
    margin-block: 0;
    font-weight: 600;
  }
  .status:not(:empty) {
    margin-block: 1rem;
  }
  .reserve {
    min-height: 1.5rem;
  }
  .good {
    color: var(--ok);
  }
  .offline {
    position: sticky;
    inset-block-end: 1rem;
    margin: 0 auto;
    width: max-content;
    padding: 0.5rem 1rem;
    border-radius: 2rem;
    background: var(--ink);
    color: var(--bg);
  }
</style>
