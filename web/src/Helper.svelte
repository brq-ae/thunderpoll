<script lang="ts">
  import { onMount } from 'svelte';
  import { t } from './i18n';
  import { follow, type State } from './lib/live';
  import QuestionDesk from './lib/QuestionDesk.svelte';

  // The first time, the link's secret (after #) is handed to the server, which
  // keeps it in a cookie, and the page comes back without it.
  let { state: first, enter = false }: { state?: State; enter?: boolean } = $props();
  // svelte-ignore state_referenced_locally
  let s = $state.raw(first);
  let problem = $state(false);
  let gone = $state(false);

  async function act(order: object) {
    try {
      const res = await fetch('/h/do', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(order), signal: AbortSignal.timeout(8000) });
      if (!res.ok) throw new Error(res.statusText);
      const got: { state: State } = await res.json();
      if (!s || got.state.v >= s.v) s = got.state;
      problem = false;
      return 'ok' as const;
    } catch {
      problem = true;
      return 'offline' as const;
    }
  }

  onMount(() => {
    if (!enter) return follow('/h', { state: (next) => (s = next) });
    const token = decodeURIComponent(location.hash.slice(1));
    history.replaceState(null, '', location.pathname + location.search);
    if (!token) {
      gone = true;
      return;
    }
    fetch('/h/enter', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ token }), signal: AbortSignal.timeout(8000) })
      .then((r) => (r.ok ? location.replace('/help' + location.search) : (gone = true)))
      .catch(() => (problem = true));
  });
</script>

<svelte:head><title>{t('helperTitle')}{s ? ` · ${s.title}` : ''}</title></svelte:head>
{#if !s}
  <main>
    <h1>{t('helperTitle')}</h1>
    <p role="status">{gone ? t('helperGone') : problem ? t('noConnection') : ''}</p>
  </main>
{:else}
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
{/if}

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
