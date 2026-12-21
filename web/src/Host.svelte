<script lang="ts">
  import Reset from './lib/Reset.svelte';
  import { onMount } from 'svelte';
  import { day, other, t, type Text } from './i18n';
  import Account from './lib/Account.svelte';
  import AiPanel from './lib/AiPanel.svelte';
  import Brand from './lib/Brand.svelte';
  import Credit from './lib/Credit.svelte';
  import Door from './lib/Door.svelte';
  import Hosts, { type HostList } from './lib/Hosts.svelte';
  import PrivacyForm, { type PrivacyInfo } from './lib/PrivacyForm.svelte';
  import Toast from './lib/Toast.svelte';
  import { toast } from './lib/toast.svelte';

  type Card = { id: number; title: string; state: 'draft' | 'live' | 'ended'; questions: number; asked: number; people: number; at: number };
  let { setup = false, username = '', events: first, hosts, privacy }: { setup?: boolean; username?: string; events?: Card[]; hosts?: HostList | null; privacy?: PrivacyInfo | null } = $props();

  // svelte-ignore state_referenced_locally
  let events = $state.raw(first ?? []);
  // An invitation's secret part comes after the #.
  const invited = location.hash.startsWith('#invite-') ? location.hash.slice(8) : '';
  const resetCode = location.hash.startsWith('#reset-') ? location.hash.slice(7) : '';
  // svelte-ignore state_referenced_locally
  let invite = $state(setup ? '' : invited);
  let more = $state(0);
  let ai = $state(false);
  let problem = $state<Text | ''>('');
  let busy = $state(false);
  const signedIn = $derived(!!username);
  const heading = $derived(signedIn ? t('yourEvents') : t(resetCode && !signedIn ? 'resetTitle' : setup || invite ? 'signUpTitle' : 'signInTitle'));
  const groups = $derived([
    { state: 'live', name: t('liveNow') },
    { state: 'draft', name: t('readyToRun') },
    { state: 'ended', name: t('endedList') },
  ].map((g) => ({ ...g, list: events.filter((e) => e.state === g.state) })).filter((g) => g.list.length));

  const facts = (e: Card) => {
    const when = day(e.at);
    if (e.state === 'live') return `${t('people')}: ${e.people} · ${t('questions')}: ${e.asked} / ${e.questions}`;
    if (e.state === 'draft') return `${t('questions')}: ${e.questions} · ${when}`;
    return `${t('attended')}: ${e.people} · ${when}`;
  };

  async function call(path: string, body?: object): Promise<any> {
    problem = '';
    try {
      const res = await fetch(path, { ...(body && { method: 'POST', body: JSON.stringify(body) }), signal: AbortSignal.timeout(12_000) });
      if (res.status === 401) location.reload();
      if (res.ok) return res.status === 204 ? true : await res.json();
    } catch {
      // no connection
    }
    problem = 'noConnection';
  }

  async function refresh() {
    const list = await call('/host/events');
    if (list) events = list;
  }

  // The list may be old after coming back from another page or a locked phone.
  onMount(() => {
    if (!signedIn) return;
    if (invited) toast.show(t('inviteForOthers'));
    const look = () => {
      busy = false;
      if (document.visibilityState === 'visible') refresh();
    };
    document.addEventListener('visibilitychange', look);
    window.addEventListener('pageshow', look);
    return () => {
      document.removeEventListener('visibilitychange', look);
      window.removeEventListener('pageshow', look);
    };
  });

  async function create(kind: string) {
    if (busy) return;
    busy = true;
    const made = await call('/host/events', { do: kind });
    if (made) location.assign(`/host/events/${made.id}`);
    else busy = false;
  }

  async function rehearse(e: Card) {
    if (busy) return;
    busy = true;
    const made = await call(`/host/events/${e.id}/rehearse`, {});
    if (made) location.assign(`/host/events/${made.id}`);
    else busy = false;
  }

  async function copy(e: Card) {
    more = 0;
    if (await call(`/host/events/${e.id}/copy`, {})) {
      await refresh();
      toast.show(t('eventCopied'));
    }
  }

  // The event and the instructions, for an AI to work on.
  async function forAI(e: Card) {
    more = 0;
    const r = await fetch(`/host/events/${e.id}/ai`).catch(() => undefined);
    if (!r?.ok) return toast.show(t('noConnection'));
    try {
      await navigator.clipboard.writeText(await r.text());
      toast.show(t('aiCopied'));
    } catch {
      toast.show(t('aiCopyFailed'));
    }
  }

  async function remove(e: Card) {
    more = 0;
    if (!(await call(`/host/events/${e.id}/delete`, {}))) return;
    events = events.filter((x) => x.id !== e.id);
    toast.show(t('eventDeleted'), async () => {
      await call(`/host/events/${e.id}/restore`, {});
      refresh();
    });
  }
</script>

<!-- Pasting a link into an open page changes only the part after the #. -->
<svelte:window onhashchange={() => location.hash && location.reload()} />
<svelte:head><title>{heading}</title></svelte:head>

<div class={['page', { wide: signedIn }]}>
  <header><Brand /><a href="/host?lang={other}{location.hash}" lang={other} hreflang={other}>{t('otherLanguage')}</a></header>
  <main>
    <div class="title">
      <h1>{heading}</h1>
      {#if signedIn && events.length}
        <div class="adds">
          <button aria-expanded={ai} onclick={() => (ai = !ai)}>{t('aiCreateOpen')}</button>
          <button class="new" onclick={() => create('empty')}>{t('newEvent')}</button>
        </div>
      {/if}
    </div>
    {#if !signedIn && resetCode}
      <Reset code={resetCode} />
    {:else if !signedIn}
      <Door {setup} bind:invite />
    {:else}
      {#if ai}<AiPanel />{/if}
      {#each groups as g (g.state)}
        <section aria-labelledby={g.state}>
          <h2 id={g.state}>{g.name}</h2>
          <ul class={g.state}>
            {#each g.list as e (e.id)}
              <li>
                <div class="what"><strong dir="auto">{e.title}</strong><span class="quiet">{facts(e)}</span></div>
                <a class="button" href="/host/events/{e.id}" aria-label="{t(e.state === 'live' ? 'goBack' : e.state === 'draft' ? 'open' : 'results')}: {e.title}">{t(e.state === 'live' ? 'goBack' : e.state === 'draft' ? 'open' : 'results')}</a>
                {#if e.state !== 'live'}
                  <button onclick={() => (more = more === e.id ? 0 : e.id)} aria-expanded={more === e.id} aria-label="{t('more')}: {e.title}">{t('more')}</button>
                  {#if more === e.id}
                    <div class="more">
                      {#if e.state === 'draft'}<button onclick={() => rehearse(e)}>{t('rehearse')}</button>{/if}
                      <button onclick={() => copy(e)}>{t('makeCopy')}</button>
                      <button onclick={() => forAI(e)}>{t('aiCopyEvent')}</button>
                      <button class="danger" onclick={() => remove(e)}>{t('remove')}</button>
                    </div>
                  {/if}
                {/if}
              </li>
            {/each}
          </ul>
        </section>
      {:else}
        <div class="empty">
          <h2>{t('firstEvent')}</h2>
          <p class="quiet">{t('firstEventHelp')}</p>
          <button class="main" onclick={() => create('empty')}>{t('newEvent')}</button>
          <button onclick={() => create('sample')}>{t('trySample')}</button>
          {#if !ai}<button onclick={() => (ai = true)}>{t('aiCreateOpen')}</button>{/if}
        </div>
      {/each}
      <p class="problem" role="alert">{problem ? t(problem) : ''}</p>
      {#if hosts}<Hosts first={hosts} />{/if}
      {#if privacy}<PrivacyForm first={privacy} />{/if}
      <Account {username} />
    {/if}
  </main>
  <Credit />
</div>
<Toast />

<style>
  .page {
    max-width: 40rem;
    margin: 0 auto;
    padding: 0.75rem 1.25rem;
  }
  .wide {
    max-width: 56rem;
  }
  header,
  .title {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    align-items: center;
    gap: 0.75rem;
  }
  main {
    display: grid;
    gap: 1.25rem;
    margin-block: 1rem;
  }
  h1 {
    margin: 0;
    font-size: 1.75rem;
    line-height: 1.25;
  }
  section h2 {
    margin: 0 0 0.5rem;
    font-size: 1rem;
    color: var(--dim);
  }
  a {
    padding-block: 0.625rem;
  }
  p {
    margin: 0;
  }
  .adds {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .new {
    background: var(--acc);
    color: var(--on);
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
    border-radius: 1.25rem;
    background: var(--card);
    box-shadow: inset 0 0 0 1px var(--hair);
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem 0.75rem;
    padding: 0.875rem 1rem;
  }
  li + li {
    border-block-start: 1px solid var(--hair);
  }
  .what {
    flex: 1 1 12rem;
    min-width: 0;
  }
  .what > * {
    display: block;
    overflow-wrap: anywhere;
  }
  .what span {
    font-size: 0.875rem;
  }
  .button {
    display: grid;
    place-items: center;
    min-height: 2.75rem;
    padding: 0.5rem 1rem;
    border-radius: 0.75rem;
    background: var(--soft);
    color: var(--ink);
    font-weight: 600;
    text-decoration: none;
  }
  .live {
    background: var(--night);
    color: #fff;
  }
  .live .quiet {
    color: #c1bde8;
  }
  .live strong {
    font-size: 1.25rem;
  }
  .live .button {
    background: var(--sun);
    color: var(--night);
  }
  .more {
    flex-basis: 100%;
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .danger {
    color: var(--no);
  }
  .empty {
    display: grid;
    justify-items: center;
    gap: 1rem;
    max-width: 24rem;
    margin: 3rem auto;
    text-align: center;
  }
  .empty h2 {
    margin: 0;
    font-size: 1.5rem;
  }
  @media (max-width: 30rem) {
    .new {
      width: 100%;
    }
    .what {
      flex-basis: 100%;
    }
    li > button,
    .button {
      flex: 1;
    }
  }
</style>
