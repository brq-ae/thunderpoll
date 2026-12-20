<script lang="ts">
  import { onMount } from 'svelte';
  import { t, type Text } from './i18n';
  import { Autosave, type Outcome } from './lib/autosave.svelte';
  import Brand from './lib/Brand.svelte';
  import Credit from './lib/Credit.svelte';
  import EventResults from './lib/EventResults.svelte';
  import { follow, type State } from './lib/live';
  import Questions from './lib/Questions.svelte';
  import SaveStatus from './lib/SaveStatus.svelte';
  import Toast from './lib/Toast.svelte';
  import { toast } from './lib/toast.svelte';

  let { id, site, state: first }: { id: number; site: string; state: State } = $props();

  // svelte-ignore state_referenced_locally
  let s = $state.raw(first);
  // svelte-ignore state_referenced_locally
  let title = $state(first.title);
  // svelte-ignore state_referenced_locally
  let lang = $state(first.lang ?? 'en');
  let problem = $state<Text | ''>('');
  let sure = $state(false);
  let changed = 0;

  const polls = $derived(s.polls ?? []);
  const next = $derived(polls.find((p) => p.phase === 'ready' && p.complete));
  const link = $derived(`${site}/${s.code}`);
  const canReopen = $derived(!!s.endedAt && Date.now() / 1000 - s.endedAt < 24 * 3600);

  onMount(() => follow(`/host/events/${id}`, { state: apply }));

  function apply(got: State) {
    if (got.v < s.v) return;
    if (got.phase !== s.phase || got.poll?.id !== s.poll?.id) {
      changed = Date.now();
      sure = false;
    }
    s = got;
  }

  // One request at a time, in the order they were made.
  let line: Promise<unknown> = Promise.resolve();
  function act(order: object): Promise<Outcome> {
    const mine = line.then(() => send(JSON.stringify(order)));
    line = mine;
    return mine;
  }

  async function send(body: string): Promise<Outcome> {
    problem = '';
    try {
      const res = await fetch(`/host/events/${id}/do`, { method: 'POST', body, signal: AbortSignal.timeout(12_000) });
      if (res.ok) {
        apply((await res.json()).state);
        return 'ok';
      }
      if (res.status === 401 || res.status === 404) problem = 'signInFirst';
      // "Not possible now" means something else just changed; the page shows it.
      if (res.status < 500 && res.status !== 429) return 'refused';
    } catch {
      // no connection
    }
    problem = 'noConnection';
    return 'offline';
  }

  // The big button changes its job after each press, so a quick second press
  // would do something the host never asked for.
  function press(order: object) {
    if (Date.now() - changed > 700) act(order);
  }

  const naming = new Autosave(() => act({ do: 'rename', title, lang }));

  async function copy() {
    try {
      await navigator.clipboard.writeText(link);
      toast.show(t('copied'));
    } catch {
      toast.show(link);
    }
  }

  // Everything typed is saved first, so the rehearsal has the newest words.
  let making = false;
  async function rehearse() {
    if (making) return;
    making = true;
    problem = '';
    try {
      await naming.flush();
      await line;
      const res = await fetch(`/host/events/${id}/rehearse`, { method: 'POST', signal: AbortSignal.timeout(12_000) });
      if (!res.ok) throw new Error();
      location.assign(`/host/events/${(await res.json()).id}`);
    } catch {
      problem = 'noConnection';
      making = false;
    }
  }

  // A finished rehearsal has nothing to show, so go back to the real event.
  $effect(() => {
    if (s.rehearses && s.stage === 'ended') location.replace(`/host/events/${s.rehearses}`);
  });

  function end() {
    if (sure) press({ do: 'end' });
    else sure = true;
  }
</script>

<svelte:head><title>{s.title}</title></svelte:head>

{#snippet join()}
  <section class="join" aria-label={t('joining')}>
    <p dir="ltr"><strong>{link.replace(/^https?:\/\//, '')}</strong></p>
    <a class="button" href="/screen/{id}" target="_blank">{t('openScreen')}</a>
    <button onclick={copy}>{t('copyLink')}</button>
  </section>
{/snippet}

<div class="page">
  <header><Brand href="/host" /><a href="/host">{t('yourEvents')}</a></header>
  <main>
    {#if s.stage === 'draft'}
      <h1>{t('prepare')}</h1>
      <div class="name" onfocusout={naming.flush}>
        <label for="title">{t('eventName')}</label>
        <input id="title" bind:value={title} oninput={naming.touch} maxlength="100" dir="auto" />
        <fieldset>
          <legend>{t('eventLanguage')}</legend>
          <label><input type="radio" name="lang" value="en" bind:group={lang} onchange={naming.touch} /> <span lang="en">English</span></label>
          <label><input type="radio" name="lang" value="ar" bind:group={lang} onchange={naming.touch} /> <span lang="ar">العربية</span></label>
        </fieldset>
        <SaveStatus save={naming} refused="badTitle" />
      </div>
      <Questions {polls} {act} />
      <section class="ready">
        <button class="main" onclick={() => press({ do: 'open' })}>{t('openEvent')}</button>
        <p class="quiet">{t('openHelp')}</p>
        <button onclick={rehearse}>{t('rehearse')}</button>
        <p class="quiet">{t('rehearseHelp')}</p>
      </section>
      {@render join()}
    {:else if s.stage === 'live'}
      {#if s.rehearsal}
        <section class="rehearsal" aria-label={t('rehearsal')}>
          <p class="mark">{t('rehearsal')}</p>
          <p>{t('rehearsalHelp')}</p>
          <button onclick={() => press({ do: 'end' })}>{t('finishRehearsal')}</button>
        </section>
      {/if}
      <h1 dir="auto">{s.title}</h1>
      <section class="now" aria-label={t('now')}>
        <p class="quiet">{t('now')}</p>
        <h2 dir="auto">{s.poll?.question ?? t('waitingRoom')}</h2>
        <p>{t('people')}: <strong>{s.people}</strong>{#if s.poll}{' · '}{t('answered')}: <strong>{s.answered}</strong>{/if}</p>
      </section>

      {#if s.phase === 'open' && s.poll}
        <button class="main" onclick={() => press({ do: 'show', poll: s.poll?.id })}>{t('showResults')}</button>
        <button onclick={() => press({ do: 'undo', poll: s.poll?.id })}>{t('undoStart')}</button>
      {:else if s.phase === 'closing'}
        <button class="main" aria-disabled="true">{t('collecting')}</button>
      {:else}
        {#if next}
          <button class="main" onclick={() => press({ do: 'start', poll: next.id })}>{t('start')}: <span dir="auto">{next.question}</span></button>
        {:else}
          <p>{t('lastQuestion')}</p>
        {/if}
        {#if s.poll && s.phase === 'shown'}
          <button onclick={() => press({ do: 'hide', poll: s.poll?.id })}>{t('hideResults')}</button>
        {:else if s.poll && s.phase === 'hidden'}
          <button onclick={() => press({ do: 'show', poll: s.poll?.id })}>{t('showAgain')}</button>
        {/if}
      {/if}

      {@render join()}
      {#if !s.rehearsal}
        <Questions {polls} {act} />
        <section class="ready">
          <button onclick={end}>{sure ? t('endConfirm') : t('endEvent')}</button>
          <p class="quiet">{t('endHelp')}</p>
        </section>
      {/if}
    {:else if !s.rehearsal}
      <h1 dir="auto">{s.title}</h1>
      <p>{t('endedNow')}</p>
      <EventResults {id} />
      {#if canReopen}
        <button onclick={() => press({ do: 'reopen' })}>{t('reopen')}</button>
        <p class="quiet">{t('reopenHelp')}</p>
      {/if}
    {/if}
    <p class="problem" role="alert">{problem ? t(problem) : ''}</p>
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
  header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 1rem;
  }
  h1 {
    margin: 0;
    font-size: 1.75rem;
    line-height: 1.25;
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
  main {
    display: grid;
    gap: 0.75rem;
    margin-block: 1rem;
  }
  p {
    margin: 0;
  }
  section,
  .name {
    display: grid;
    gap: 0.5rem;
    margin-block: 0.5rem;
  }
  fieldset {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem 1.5rem;
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend {
    padding: 0;
  }
  fieldset label {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: 2.75rem;
  }
  .name input[type='radio'] {
    width: 1.375rem;
    min-height: 1.375rem;
    height: 1.375rem;
    margin: 0;
    accent-color: var(--acc);
  }
  .rehearsal {
    padding: 1rem;
    border: 2px dashed var(--acc);
    border-radius: 1rem;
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
</style>
