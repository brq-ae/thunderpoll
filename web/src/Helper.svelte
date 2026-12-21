<script lang="ts">
  import { onMount } from 'svelte';
  import { t } from './i18n';
  import { follow, type State } from './lib/live';
  import QuestionDesk from './lib/QuestionDesk.svelte';

  let { token, state: first }: { token: string; state: State } = $props();
  // svelte-ignore state_referenced_locally
  let s = $state.raw(first);
  let problem = $state(false);

  async function act(order: object) {
    try {
      const res = await fetch(`/h/${token}/do`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(order), signal: AbortSignal.timeout(8000) });
      if (!res.ok) throw new Error(res.statusText);
      const got: { state: State } = await res.json();
      if (got.state.v >= s.v) s = got.state;
      problem = false;
      return 'ok' as const;
    } catch {
      problem = true;
      return 'offline' as const;
    }
  }

  onMount(() => follow(`/h/${token}`, { state: (next) => (s = next) }));
</script>

<svelte:head><title>{t('helperTitle')} · {s.title}</title></svelte:head>
<main>
  {#if s.rehearsal}<p class="mark">{t('rehearsal')}</p>{/if}
  <p class="quiet" dir="auto">{s.title}</p>
  <h1>{t('helperTitle')}</h1>
  {#if s.phase === 'ended'}
    <p>{t('helperOver')}</p>
  {:else if !s.qa}
    <p>{t('questionsClosedNow')}</p>
  {:else}
    <p class="quiet">{t(s.qa === 'open' ? 'openToAll' : 'approveFirst')}</p>
    <QuestionDesk questions={s.questions ?? []} {act} host={false} />
  {/if}
  <p class="problem" role="alert">{problem ? t('noConnection') : ''}</p>
  <p class="quiet">{t('helperLimits')}</p>
</main>

<style>
  main {
    display: grid;
    gap: 1rem;
    max-width: 40rem;
    margin: 0 auto;
    padding: 1.5rem 1rem 3rem;
  }
  h1,
  p {
    margin: 0;
  }
  .problem:empty {
    display: none;
  }
</style>
