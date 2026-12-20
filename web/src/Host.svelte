<script lang="ts">
  import { onMount } from 'svelte';
  import { other, t, type Text } from './i18n';
  import Credit from './lib/Credit.svelte';
  import { follow, type Listed, type State } from './lib/live';

  let { id, site, state: first }: { id?: number; site?: string; state?: State } = $props();

  // svelte-ignore state_referenced_locally
  let s = $state.raw(first);
  let problem = $state<Text | ''>('');
  let code = $state('');
  let copied = $state(false);
  let sure = $state(false);
  let question = $state('');
  let answers = $state(['', '', '', '']);
  let live = $state(false);
  let busy = false;
  let changed = 0;

  const next = $derived(s?.polls?.find((p) => p.phase === 'ready'));
  const link = $derived(`${site}/${s?.code}`);

  onMount(() => (id ? follow(`/host/events/${id}`, { state: apply }) : undefined));

  function apply(got: State) {
    if (s && got.v < s.v) return;
    if (got.phase !== s?.phase || got.poll?.id !== s?.poll?.id) changed = Date.now();
    s = got;
  }

  async function send(url: string, body: BodyInit): Promise<Response | undefined> {
    if (busy) return;
    busy = true;
    problem = '';
    try {
      return await fetch(url, { method: 'POST', body, signal: AbortSignal.timeout(12_000) });
    } catch {
      problem = 'noConnection';
    } finally {
      busy = false;
    }
  }

  async function act(order: object): Promise<boolean> {
    const res = await send(`/host/events/${id}/do`, JSON.stringify(order));
    if (!res) return false;
    if (res.status === 401) location.reload();
    if (res.status === 204) return true;
    if (res.ok) apply((await res.json()).state);
    else if (res.status === 400) problem = 'addProblem';
    // "Not possible now" means something else just changed; the page shows it.
    else if (res.status !== 409) problem = 'noConnection';
    return res.ok;
  }

  // The big button changes its job after each press, so a quick second press
  // would do something the host never asked for.
  function press(order: object) {
    if (Date.now() - changed > 700) act(order);
  }

  async function enter(e: SubmitEvent) {
    e.preventDefault();
    const res = await send('/host/enter', new URLSearchParams({ code }));
    if (res?.ok) location.reload();
    else if (res) problem = res.status === 403 ? 'wrongCode' : 'noConnection';
  }

  async function add(e: SubmitEvent) {
    e.preventDefault();
    if (await act({ do: 'add', question, options: answers, live })) {
      question = '';
      answers = ['', '', '', ''];
      live = false;
    }
  }

  async function copy() {
    await navigator.clipboard.writeText(link);
    copied = true;
    setTimeout(() => (copied = false), 2000);
  }

  async function fresh() {
    if (!sure) sure = true;
    else if (await act({ do: 'fresh' })) location.reload();
  }

  const label = (p: Listed) => t(p.phase === 'ready' ? 'ready' : p.phase === 'open' ? 'openNow' : 'done');
</script>

<svelte:head><title>{t('hostTitle')}</title></svelte:head>

<div class="page">
  <header>
    <h1 dir="auto">{s?.title ?? t('hostTitle')}</h1>
    <a href="/host?lang={other}" lang={other} hreflang={other}>{t('otherLanguage')}</a>
  </header>
  <main>
    {#if !s}
      <form onsubmit={enter}>
        <label for="code">{t('hostCode')}</label>
        <input id="code" bind:value={code} autocomplete="off" autocapitalize="characters" spellcheck="false" dir="ltr" required aria-describedby="help" />
        <p class="quiet" id="help">{t('hostCodeHelp')}</p>
        <button class="main">{t('enter')}</button>
      </form>
    {:else}
      <section class="now" aria-label={t('now')}>
        <p class="quiet">{t('now')}</p>
        <h2 dir="auto">{s.poll?.question ?? t('waitingRoom')}</h2>
        <p>{t('people')}: <strong>{s.people}</strong>{#if s.poll}{' · '}{t('answered')}: <strong>{s.answered}</strong>{/if}</p>
      </section>

      {#if s.phase === 'open' && s.poll}
        <button class="main" onclick={() => press({ do: 'show', poll: s?.poll?.id })}>{t('showResults')}</button>
        <button onclick={() => press({ do: 'undo', poll: s?.poll?.id })}>{t('undoStart')}</button>
      {:else if s.phase === 'closing'}
        <button class="main" aria-disabled="true">{t('collecting')}</button>
      {:else}
        {#if next}
          <button class="main" onclick={() => press({ do: 'start', poll: next.id })}>{t('start')}: <span dir="auto">{next.question}</span></button>
        {:else}
          <p>{t('lastQuestion')}</p>
        {/if}
        {#if s.poll && s.phase === 'shown'}
          <button onclick={() => press({ do: 'hide', poll: s?.poll?.id })}>{t('hideResults')}</button>
        {:else if s.poll && s.phase === 'hidden'}
          <button onclick={() => press({ do: 'show', poll: s?.poll?.id })}>{t('showAgain')}</button>
        {/if}
      {/if}

      <section class="join">
        <p dir="ltr"><strong>{link.replace(/^https?:\/\//, '')}</strong></p>
        <a class="button" href="/screen" target="_blank">{t('openScreen')}</a>
        <button onclick={copy}>{copied ? `✓ ${t('copied')}` : t('copyLink')}</button>
      </section>

      <section>
        <h2>{t('questions')}</h2>
        <ol>
          {#each s.polls ?? [] as p (p.id)}
            <li><span dir="auto">{p.question}</span> <span class="quiet">{label(p)}{p.live ? ` · ${t('liveResults')}` : ''}</span></li>
          {/each}
        </ol>
      </section>

      <details>
        <summary>{t('addQuestion')}</summary>
        <form onsubmit={add}>
          <label for="question">{t('question')}</label>
          <input id="question" bind:value={question} maxlength="200" dir="auto" required />
          {#each answers as _, i}
            <label for="answer{i}">{t('answer')} {i + 1}{i > 1 ? ` (${t('optional')})` : ''}</label>
            <input id="answer{i}" bind:value={answers[i]} maxlength="100" dir="auto" required={i < 2} />
          {/each}
          <label class="check"><input type="checkbox" bind:checked={live} /> {t('liveHelp')}</label>
          <button>{t('add')}</button>
        </form>
      </details>

      <section>
        <button onclick={fresh}>{sure ? t('freshConfirm') : t('fresh')}</button>
        <p class="quiet">{t('freshHelp')}</p>
      </section>
    {/if}
    <p class="problem" role="alert">{problem ? t(problem) : ''}</p>
  </main>
  <Credit />
</div>

<style>
  .page {
    max-width: 40rem;
    margin: 0 auto;
    padding: 1rem 1.25rem;
  }
  header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 1rem;
  }
  h1 {
    margin: 0;
    font-size: 1.5rem;
    overflow-wrap: anywhere;
  }
  h2 {
    margin: 0;
    font-size: 1.25rem;
    overflow-wrap: anywhere;
  }
  a {
    padding-block: 0.625rem;
  }
  main,
  form {
    display: grid;
    gap: 0.75rem;
    margin-block: 1rem;
  }
  form {
    gap: 0.5rem;
  }
  p {
    margin: 0;
  }
  section {
    display: grid;
    gap: 0.5rem;
    margin-block: 0.5rem;
  }
  .now {
    padding: 1rem;
    border-radius: 1rem;
    background: var(--soft);
  }
  .join {
    grid-template-columns: repeat(auto-fit, minmax(11rem, 1fr));
  }
  .join p {
    grid-column: 1 / -1;
    text-align: start;
    font-size: 1.25rem;
    overflow-wrap: anywhere;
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
    text-align: center;
    text-decoration: none;
  }
  ol {
    display: grid;
    gap: 0.5rem;
    margin: 0;
    padding-inline-start: 1.5rem;
  }
  li .quiet {
    display: block;
    font-size: 0.875rem;
  }
  summary {
    padding-block: 0.625rem;
    font-weight: 600;
    cursor: pointer;
  }
  .check {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    min-height: 2.75rem;
  }
  .check input {
    flex: none;
    width: 1.5rem;
    height: 1.5rem;
    accent-color: var(--acc);
  }
</style>
