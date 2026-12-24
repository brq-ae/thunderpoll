<script lang="ts">
  import { onMount } from 'svelte';
  import { language, t, type Text } from './i18n';
  import { Autosave, type Outcome } from './lib/autosave.svelte';
  import AiPanel from './lib/AiPanel.svelte';
  import Brand from './lib/Brand.svelte';
  import { Clock, sync } from './lib/clock.svelte';
  import Credit from './lib/Credit.svelte';
  import EventResults from './lib/EventResults.svelte';
  import FixAnswer from './lib/FixAnswer.svelte';
  import WordReview from './lib/WordReview.svelte';
  import QuestionsHost from './lib/QuestionsHost.svelte';
  import QuickAsk from './lib/QuickAsk.svelte';
  import JoinControls from './lib/JoinControls.svelte';
  import { follow, type Reply, type State } from './lib/live';
  import Questions from './lib/Questions.svelte';
  import SaveStatus from './lib/SaveStatus.svelte';
  import TimeBar from './lib/TimeBar.svelte';
  import Toast from './lib/Toast.svelte';
  import { toast } from './lib/toast.svelte';

  let { id, site, state: first }: { id: number; site: string; state: State } = $props();

  // svelte-ignore state_referenced_locally
  sync(first.now);
  // svelte-ignore state_referenced_locally
  let s = $state.raw(first);
  // svelte-ignore state_referenced_locally
  let title = $state(first.title);
  // svelte-ignore state_referenced_locally
  let lang = $state(first.lang ?? 'en');
  let problem = $state<Text | ''>('');
  let sure = $state(false);
  let aiOpen = $state(false);
  let discarding = $state(false);
  // A rehearsal may be running on another of the host's devices.
  let rehearsing = $state(0);
  let early = $state(false);
  let changed = 0;

  const polls = $derived(s.polls ?? []);
  const next = $derived(polls.find((p) => p.phase === 'ready' && p.complete));
  const quiz = $derived(s.poll?.kind === 'quiz' || s.poll?.kind === 'typed');
  const scores = $derived(next?.kind === 'board' || next?.kind === 'podium');
  const busy = $derived(s.phase === 'open' || s.phase === 'reading' || s.phase === 'closing');
  const clock = new Clock(() => quiz && s.phase === 'open');
  const limit = $derived((s.poll?.seconds ?? 0) * 1000);
  const left = $derived((s.poll?.startsAt ?? 0) + limit - clock.now);
  const link = $derived(`${site}/${s.code}`);
  const canReopen = $derived(!!s.endedAt && Date.now() / 1000 - s.endedAt < 24 * 3600);

  onMount(() => follow(`/host/events/${id}`, { state: apply }));

  function apply(got: State) {
    if (got.v < s.v) return;
    if (got.phase !== s.phase || got.poll?.id !== s.poll?.id) {
      changed = Date.now();
      sure = early = false;
    }
    s = got;
  }

  // One request at a time, in the order they were made.
  let line: Promise<unknown> = Promise.resolve();
  function act(order: object, got?: (reply: Reply) => void): Promise<Outcome> {
    const mine = line.then(() => send(JSON.stringify(order), got));
    line = mine;
    return mine;
  }

  async function send(body: string, got?: (reply: Reply) => void): Promise<Outcome> {
    problem = '';
    try {
      const res = await fetch(`/host/events/${id}/do`, { method: 'POST', body, signal: AbortSignal.timeout(12_000) });
      if (res.ok) {
        const reply = await res.json();
        apply(reply.state);
        got?.({ id: reply.id });
        return 'ok';
      }
      if (res.status === 401 || res.status === 404) problem = 'signInFirst';
      // "Not possible now" means something else just changed; the page shows it.
      if (res.status < 500 && res.status !== 429) {
        got?.({ problem: (await res.text().catch(() => '')).trim() });
        return 'refused';
      }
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

  // Someone may still be answering a quiz question, so ask once.
  const unsure = $derived(quiz && (s.answered ?? 0) < (s.people ?? 0));
  const warned = $derived(early && unsure);
  function show() {
    if (unsure && !early) early = true;
    else press({ do: 'show', poll: s.poll?.id });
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

  onMount(() => {
    if (s.stage !== 'draft' || s.rehearses) return;
    const look = async () => {
      if (document.visibilityState !== 'visible') return;
      const r = await fetch(`/host/events/${id}/rehearsal`).catch(() => undefined);
      if (r?.ok) rehearsing = (await r.json()).id;
    };
    look();
    const every = setInterval(look, 5000);
    document.addEventListener('visibilitychange', look);
    return () => {
      clearInterval(every);
      document.removeEventListener('visibilitychange', look);
    };
  });

  // A new event left with nothing in it is not kept. The server checks again.
  const empty = () => s.stage === 'draft' && !s.rehearsal && !polls.length && title === first.title;
  const tidy = () => fetch(`/host/events/${id}/tidy`, { method: 'POST', keepalive: true }).catch(() => undefined);
  onMount(() => {
    const away = () => empty() && tidy();
    window.addEventListener('pagehide', away);
    return () => window.removeEventListener('pagehide', away);
  });
  async function back(e: MouseEvent) {
    if (!empty() || e.metaKey || e.ctrlKey || e.shiftKey) return;
    e.preventDefault();
    await tidy();
    location.assign('/host');
  }

  async function discard() {
    if (!discarding) {
      discarding = true;
      return;
    }
    problem = '';
    try {
      await line;
      const res = await fetch(`/host/events/${id}/delete`, { method: 'POST', signal: AbortSignal.timeout(12_000) });
      if (!res.ok) throw new Error();
      location.assign(`/host?discarded=${id}`);
    } catch {
      problem = 'noConnection';
    }
  }

  // The new total is sent, so pressing twice by accident adds it only once.
  const more = (by: number) => act({ do: 'moreTime', poll: s.poll?.id, seconds: Math.min((s.poll?.seconds ?? 0) + by, 600) });

  function end() {
    if (sure) press({ do: 'end' });
    else sure = true;
  }

  // Up next: the question the main button starts, and where it is in the list.
  const at = $derived(next ? polls.indexOf(next) + 1 : 0);
  const nextName = $derived(next ? next.question || t(next.kind === 'podium' ? 'podium' : 'leaderboard') : '');
  const done = $derived(!next && !busy && polls.length > 0 && polls.every((p) => p.phase !== 'ready'));

  // One main button that changes its job, so focus never leaves it.
  type Main = { label: string; name?: string; run: () => void; off?: boolean };
  const main = $derived.by((): Main | undefined => {
    const poll = s.poll;
    if (s.phase === 'reading' && poll) return { label: t('showAnswersNow'), run: () => press({ do: 'go', poll: poll.id }) };
    if (s.phase === 'open' && poll)
      return { label: t(warned ? 'showAnyway' : quiz ? 'showAnswer' : poll.kind === 'cloud' ? 'showWords' : poll.kind === 'text' ? 'showAnswers' : 'showResults'), run: show };
    if (s.phase === 'closing') return { label: t('collecting'), run: () => {}, off: true };
    if (next && scores) return { label: t(next.kind === 'podium' ? 'showPodium' : 'showBoard'), run: () => press({ do: 'start', poll: next.id }) };
    if (next) return { label: `${t('startQuestion')} ${at}`, name: `${t('startQuestion')} ${at}: ${nextName}`, run: () => press({ do: 'start', poll: next.id }) };
    if (done && !s.rehearsal) return { label: sure ? t('endConfirm') : t('endEvent'), run: end };
  });

  // Said once by screen readers when what is on the big screen changes.
  const onAir = $derived(s.poll ? `${t('now')}: ${s.poll.question || t(s.poll.kind === 'podium' ? 'podium' : 'leaderboard')}${s.phase === 'reading' ? `. ${t('readingNow')}` : ''}` : t('waitingRoom'));
</script>

<svelte:head><title>{s.title}</title></svelte:head>

{#snippet join()}
  <section class="join" aria-label={t('joining')}>
    <p dir="ltr"><strong>{link.replace(/^https?:\/\//, '')}</strong></p>
    <a class="button" href="/screen/{id}" target="_blank">{t('openScreen')}</a>
    <button onclick={copy}>{t('copyLink')}</button>
    {#if s.stage === 'live' && !s.rehearsal}<JoinControls {act} closed={!!s.closed} />{/if}
  </section>
{/snippet}

<div class="page">
  <header><Brand href="/host" /><a class="back" href="/host" onclick={back}><span aria-hidden="true">{language === 'ar' ? '→' : '←'}</span> {t('yourEvents')}</a></header>
  <main>
    {#if s.stage === 'draft'}
      <div class="title">
        <h1>{t('prepare')}</h1>
        {#if !discarding}<button class="danger" onclick={discard}>{t('discardEvent')}</button>{/if}
      </div>
      {#if rehearsing}
        <div class="rehearsing" role="status">
          <p>{t('rehearsalRunning')}</p>
          <a class="button" href="/host/events/{rehearsing}">{t('goToRehearsal')}</a>
        </div>
      {/if}
      {#if discarding}
        <div class="discard" role="alert">
          <p>{t('discardHelp')}</p>
          <button class="danger" onclick={discard}>{t('discardSure')}</button>
          <button onclick={() => (discarding = false)}>{t('keepIt')}</button>
        </div>
      {/if}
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
      <section class="ready">
        <button class="main" onclick={() => press({ do: 'open' })}>{t('openEvent')}</button>
        <p class="quiet">{t('openHelp')}</p>
        {#if rehearsing}
          <button onclick={rehearse}>{t('rehearseAgain')}</button>
          <p class="quiet">{t('rehearseAgainHelp')}</p>
        {:else}
          <button onclick={rehearse}>{t('rehearse')}</button>
          <p class="quiet">{t('rehearseHelp')}</p>
        {/if}
      </section>
      <Questions {polls} {act} />
      <button class="ai-open" aria-expanded={aiOpen} onclick={() => (aiOpen = !aiOpen)}>{t('aiAddOpen')}</button>
      {#if aiOpen}<AiPanel event={id} done={() => (aiOpen = false)} />{/if}
      {@render join()}
    {:else if s.stage === 'live'}
      <div class="live">
        <div class="controls">
          {#if s.rehearsal}
            <section class="rehearsal" aria-label={t('rehearsal')}>
              <p class="mark">{t('rehearsal')}</p>
              <p>{t('rehearsalHelp')}</p>
              <button onclick={() => press({ do: 'end' })}>{t('finishRehearsal')}</button>
            </section>
          {/if}
          <h1 dir="auto">{s.title}</h1>
          <p class="sr" aria-live="polite">{onAir}</p>
          <section class="now" aria-labelledby="now-title">
            <p class="quiet" id="now-title">{t('now')}</p>
            <h2 dir="auto">{s.poll ? s.poll.question || t(s.poll.kind === 'podium' ? 'podium' : 'leaderboard') : t('waitingRoom')}</h2>
            <p>{t('people')}: <strong>{s.people}</strong>{#if s.poll && s.poll.kind !== 'board' && s.poll.kind !== 'podium'}{' · '}{t('answered')}: <strong>{s.answered}</strong>{/if}</p>
            {#if s.phase === 'reading'}<p>{t('readingNow')}</p>{/if}
            {#if quiz && s.phase === 'open'}
              <TimeBar {left} of={limit} />
              <div class="more" role="group" aria-label={t('moreTime')}>
                {#each [15, 30] as n}<button onclick={() => more(n)} aria-label="{t('moreTime')}: +{n} {t('secondsShort')}">+{n} {t('secondsShort')}</button>{/each}
              </div>
            {/if}
            {#if s.poll?.cancelled}<p>{t('notCounted')}</p>{:else if s.poll?.right !== undefined}<p>{t('gotRight')}: <strong>{s.poll.right}</strong></p>{/if}
          </section>

          {#if !busy && scores && s.top}
            <section class="top" aria-labelledby="top">
              <h2 id="top">{t('checkNames')}</h2>
              <ol>
                {#each s.top as p (p.id)}
                  <li value={p.place}><span><bdi>{p.name}</bdi> · {p.score}</span><button onclick={() => act({ do: 'replace', player: p.id })} aria-label="{t('replaceName')}: {p.name}">{t('replaceName')}</button></li>
                {/each}
              </ol>
            </section>
          {/if}

          {#if next && !busy}
            <section class="next" aria-labelledby="next-title">
              <p class="quiet" id="next-title">{t('upNext')} · {at} {t('ofTotal')} {polls.length}</p>
              <h2 dir="auto">{nextName}</h2>
            </section>
          {:else if done}
            <p>{t('allDone')}</p>
          {:else if !next && !busy}
            <p>{t('lastQuestion')}</p>
          {/if}

          <p class="early" role="alert">{warned ? t('tooEarly') : ''}</p>
          {#if main}
            <div class="act">
              <button class="main" onclick={main.run} aria-disabled={main.off ? 'true' : undefined} aria-label={main.name}>{main.label}</button>
            </div>
          {/if}

          <div class="small">
            {#if !busy && quiz && s.poll && !s.poll.cancelled && !s.poll.final}
              {#key s.poll.id}<FixAnswer poll={s.poll} given={s.given} {act} />{/key}
            {:else if !busy && (s.poll?.kind === 'board' || s.poll?.kind === 'podium')}
              <button onclick={() => press({ do: 'undo', poll: s.poll?.id })}>{t('takeOff')}</button>
            {:else if !busy && s.poll && s.phase === 'shown'}
              <button onclick={() => press({ do: 'hide', poll: s.poll?.id })}>{t('hideResults')}</button>
            {:else if !busy && s.poll && s.phase === 'hidden'}
              <button onclick={() => press({ do: 'show', poll: s.poll?.id })}>{t('showAgain')}</button>
            {/if}
            {#if !busy}<QuickAsk {act} />{/if}
            {#if (s.phase === 'reading' || s.phase === 'open') && s.poll}
              <button class="undo" onclick={() => press({ do: 'undo', poll: s.poll?.id })}>{t('undoStart')}</button>
            {/if}
          </div>
        </div>

        <div class="rest">
          {#if s.poll?.kind === 'cloud' || s.poll?.kind === 'text'}<WordReview poll={s.poll.id} words={s.words ?? []} {act} text={s.poll.kind === 'text'} />{/if}
          {@render join()}
          <QuestionsHost {s} {act} {site} />
          {#if !s.rehearsal}
            <Questions {polls} {act} live running={busy} current={s.poll?.id} next={next?.id} start={(poll) => press({ do: 'start', poll })} />
            {#if !done}
              <section class="ready">
                <button onclick={end}>{sure ? t('endConfirm') : t('endEvent')}</button>
                <p class="quiet">{t('endHelp')}</p>
              </section>
            {:else}
              <p class="quiet">{t('endHelp')}</p>
            {/if}
          {/if}
        </div>
      </div>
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
  .page:has(.live) {
    max-width: 76rem;
  }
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
  .live,
  .controls,
  .rest {
    display: grid;
    gap: 0.75rem;
    align-content: start;
    min-width: 0;
  }
  .live {
    gap: 1.5rem;
  }
  .controls,
  .rest {
    max-width: 40rem;
    width: 100%;
    margin-inline: auto;
  }
  .next {
    padding: 1rem;
    border-radius: 1rem;
    box-shadow: inset 0 0 0 2px var(--acc);
  }
  .small {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    align-items: start;
  }
  .small > :global(*) {
    flex: 1 1 12rem;
  }
  .small .undo {
    flex: 0 0 auto;
    margin-inline-start: auto;
    margin-block-start: 0.75rem;
    background: transparent;
    color: var(--dim);
    font-weight: 500;
    text-decoration: underline;
    text-underline-offset: 0.2em;
  }
  .sr {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
  }
  /* A laptop: controls on one side stay put, everything else scrolls beside them. */
  @media (min-width: 64rem) {
    .live {
      grid-template-columns: minmax(22rem, 28rem) minmax(0, 1fr);
      align-items: start;
    }
    .controls {
      position: sticky;
      top: 1rem;
      max-height: calc(100vh - 2rem);
      overflow-y: auto;
      padding-inline-end: 0.25rem;
    }
    .controls,
    .rest {
      max-width: none;
    }
  }
  /* A phone: the main button stays under the thumb. Not when the text is large
     or a keyboard is open, where it would cover what is being typed. */
  @media (max-width: 63.99rem) and (min-height: 33rem) {
    .page:has(.act) {
      padding-block-end: 6.5rem;
    }
    .act {
      position: fixed;
      inset-inline: 0;
      bottom: 0;
      z-index: 5;
      padding: 0.75rem 1.25rem calc(0.75rem + env(safe-area-inset-bottom));
      background: var(--bg);
      box-shadow: 0 -1px 0 var(--hair);
    }
    .act .main {
      display: block;
      width: 100%;
      max-width: 37.5rem;
      margin-inline: auto;
    }
    .page:has(input:focus, textarea:focus, select:focus) .act {
      position: static;
      padding: 0;
      box-shadow: none;
    }
    :global(html:has(.act)) {
      scroll-padding-block-end: 7rem;
    }
  }
  .back {
    display: inline-flex;
    align-items: center;
    gap: 0.375rem;
    min-height: 2.75rem;
    padding: 0.375rem 0.875rem;
    border-radius: 999px;
    background: var(--soft);
    color: var(--ink);
    font-weight: 600;
    text-decoration: none;
  }
  .title {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    align-items: center;
    gap: 0.75rem;
  }
  .danger {
    color: var(--no);
  }
  .discard {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(11rem, 1fr));
    gap: 0.5rem;
    padding: 1rem;
    border-radius: 1rem;
    box-shadow: inset 0 0 0 2px var(--no);
  }
  .discard p {
    grid-column: 1 / -1;
  }
  .more {
    display: flex;
    gap: 0.5rem;
  }
  .more button {
    flex: 1;
    background: var(--card);
    box-shadow: inset 0 0 0 1px var(--hair);
  }
  .rehearsing {
    display: grid;
    gap: 0.5rem;
    padding: 1rem;
    border: 2px dashed var(--acc);
    border-radius: 1rem;
  }
  .rehearsing .button {
    background: var(--acc);
    color: var(--on);
  }
  .rehearsal {
    padding: 1rem;
    border: 2px dashed var(--acc);
    border-radius: 1rem;
  }
  .early:empty {
    display: none;
  }
  .early {
    font-weight: 600;
  }
  .top ol {
    display: grid;
    gap: 0.5rem;
    margin: 0;
    padding-inline-start: 1.5rem;
  }
  .top li span {
    display: inline-block;
    margin-inline-end: 0.75rem;
    overflow-wrap: anywhere;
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
