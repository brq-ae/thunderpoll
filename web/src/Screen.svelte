<script lang="ts">
  import { onMount } from 'svelte';
  import { t } from './i18n';
  import Board from './lib/Board.svelte';
  import Cloud from './lib/Cloud.svelte';
  import Answers from './lib/Answers.svelte';
  import { Clock, sync } from './lib/clock.svelte';
  import { follow, type State } from './lib/live';
  import Results from './lib/Results.svelte';
  import Columns from './lib/Columns.svelte';
  import TimeBar from './lib/TimeBar.svelte';

  let { id, site, state: first }: { id: number; site: string; state: State } = $props();

  // svelte-ignore state_referenced_locally
  sync(first.now);
  // svelte-ignore state_referenced_locally
  let s = $state.raw(first);
  let full = $state(false);
  let middle = $state<HTMLElement>();
  const quiz = $derived(s.poll?.kind === 'quiz' || s.poll?.kind === 'typed');
  const board = $derived(s.poll?.kind === 'board' || s.poll?.kind === 'podium');
  const clock = new Clock(() => quiz && (s.phase === 'open' || s.phase === 'reading'));
  // While people read, the answers count down in the place they will appear.
  const soon = $derived(Math.max(1, Math.ceil(((s.poll?.startsAt ?? 0) - clock.now) / 1000)));
  const limit = $derived((s.poll?.seconds ?? 0) * 1000);
  const left = $derived((s.poll?.startsAt ?? 0) + limit - clock.now);
  const address = $derived(`${site.replace(/^https?:\/\//, '')}/${s.code}`);

  // Shrinks the answers until they fit, so long ones never cover anything.
  function fit() {
    const inner = middle?.firstElementChild as HTMLElement | null | undefined;
    if (!middle || !inner) return;
    for (let size = 2; size >= 0.6; size -= 0.1) {
      inner.style.fontSize = `${size}rem`;
      if (inner.offsetHeight <= middle.clientHeight) break;
    }
  }
  $effect(() => {
    void s.poll?.id;
    void !s.results;
    void s.phase;
    void s.poll?.cancelled;
    void s.poll?.accepted?.length;
    void s.words?.length;
    fit();
  });

  onMount(() => {
    document.fonts.ready.then(fit);
    // Keeps the projector awake where the browser allows it.
    const stayOn = () => document.visibilityState === 'visible' && navigator.wakeLock?.request('screen').catch(() => {});
    stayOn();
    document.addEventListener('visibilitychange', stayOn);
    const stop = follow(`/screen/events/${id}`, { state: (next) => (s = next) });
    return () => {
      document.removeEventListener('visibilitychange', stayOn);
      stop();
    };
  });
</script>

<svelte:head><title>{s.title}</title></svelte:head>
<svelte:window onresize={fit} />
<svelte:document onfullscreenchange={() => (full = !!document.fullscreenElement)} />

<main class={{ dark: !s.poll || s.poll.kind === 'podium' || !!s.spotlight }}>
  {#if s.rehearsal}<p class="mark">{t('rehearsal')}</p>{/if}
  {#if s.phase === 'ended'}
    <div class="over"><h1>{t('thanks')}</h1></div>
  {:else if s.spotlight}
    <div class="over spot"><p class="who"><bdi>{s.spotlight.name || t('anonymous')}</bdi> · ▲ {s.spotlight.likes}</p><h1 dir="auto">{s.spotlight.text}</h1></div>
  {:else if !s.poll}
    <div class="join">
      <div>
        <h1 dir="auto">{s.title}</h1>
        <p>{t('scan')}</p>
        {#if s.closed}<p class="address">{t('joiningStoppedScreen')}</p>{:else}<p class="address" dir="ltr">{address}</p>{/if}
        <p class="soft"><strong>{s.people}</strong> {t('peopleIn')}</p>
      </div>
      {#if !s.closed}{#key s.code}<img src="/host/events/{id}/qr.svg?{s.code}" alt={address} />{/key}{/if}
    </div>
  {:else}
    <h1 dir="auto" class={{ long: s.poll.question.length > 80 }}>{s.poll.question || t(s.poll.kind === 'podium' ? 'podium' : 'leaderboard')}</h1>
    {#if quiz && s.phase === 'open'}<div class="time"><TimeBar {left} of={limit} /></div>{/if}
    <div class="middle" bind:this={middle}>
      {#if s.phase === 'reading'}
        <p class="answer countdown" aria-live="off">{t('answersIn')} <strong>{soon}</strong></p>
      {:else if board}
        <div class="results"><Board board={s.board ?? []} podium={s.poll.kind === 'podium'} /></div>
      {:else if s.poll.cancelled}
        <p class="answer">{t('notCounted')}</p>
      {:else if s.poll.accepted}
        <div class="answer">
          <p>{t('theAnswer')}</p>
          <p class="right">{#each s.poll.accepted as a, i}{i ? ' · ' : ''}<bdi>{a}</bdi>{/each}</p>
          <p>{t('gotRight')}: {s.poll.right} / {s.poll.total}</p>
        </div>
      {:else if s.words && s.poll.kind === 'text'}
        <div class="results"><Answers words={s.words} page={6} /></div>
      {:else if s.words}
        <div class="results"><Cloud words={s.words} /></div>
      {:else if s.results && s.poll.options && s.poll.kind === 'scale'}
        <div class="results"><Columns options={s.poll.options} results={s.results} low={s.poll.low} high={s.poll.high} /></div>
      {:else if s.results && s.poll.options}
        <div class="results"><Results options={s.poll.options} results={s.results} colourful correct={s.poll.correct} /></div>
      {:else if s.poll.kind === 'typed'}
        <p class="answer">{t('typeOnPhone')}</p>
      {:else if s.poll.kind === 'cloud'}
        <p class="answer">{t('wordOnPhone')}</p>
      {:else if s.poll.kind === 'text'}
        <p class="answer">{t('textOnPhone')}</p>
      {:else if s.poll.kind === 'scale' && s.poll.options}
        <div class="answer">
          <p class="points">{s.poll.options[0]?.label} – {s.poll.options.at(-1)?.label}</p>
          {#if s.poll.low || s.poll.high}<p class="ends"><span dir="auto">{s.poll.options[0]?.label} · {s.poll.low}</span><span dir="auto">{s.poll.options.at(-1)?.label} · {s.poll.high}</span></p>{/if}
        </div>
      {:else if s.poll.options}
        <ul>
          {#each s.poll.options as o, i (o.id)}
            <li class="c{i}"><b aria-hidden="true">{o.letter}</b><span dir="auto">{o.label}</span></li>
          {/each}
        </ul>
      {/if}
      {#if s.phase !== 'shown' && s.phase !== 'reading'}
        <p class="count"><strong>{s.answered}</strong>{t('answered')}</p>
      {/if}
    </div>
  {/if}
  <footer>
    {#if s.poll}<span dir="ltr">{address}</span>{:else}<span>{t('poweredBy')} Brq.ae</span>{/if}
    {#if !full}<button onclick={() => document.documentElement.requestFullscreen()}>{t('fullScreen')}</button>
    {:else if s.phase === 'ended'}<button class="exit" onclick={() => document.exitFullscreen()}>{t('exitFullScreen')}</button>{/if}
  </footer>
</main>

<style>
  main {
    display: flex;
    flex-direction: column;
    height: 100vh;
    gap: 1.25rem;
    padding: 2rem 4rem 1rem;
    border-block-start: 0.5rem solid;
    border-image: var(--grad) 1;
    font-size: 2rem;
    overflow: hidden;
  }
  .dark {
    background: var(--night);
    color: #fff;
  }
  h1 {
    margin: 0;
    font-size: 3rem;
    line-height: 1.2;
    text-wrap: balance;
    overflow-wrap: anywhere;
  }
  .long {
    font-size: 2rem;
  }
  p {
    margin: 0;
  }
  .mark {
    flex: none;
    margin-block: -0.75rem;
    font-size: 1.25rem;
  }
  .join {
    flex: 1;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 3rem;
  }
  .over {
    flex: 1;
    display: grid;
    place-content: center;
    text-align: center;
  }
  .address {
    margin-block: 0.5rem 1.5rem;
    text-align: start;
    font-size: 3rem;
    font-weight: 700;
    overflow-wrap: anywhere;
  }
  :global([dir='rtl']) .address {
    text-align: end;
  }
  .soft,
  .dark footer {
    color: #c1bde8;
  }
  img {
    flex: none;
    width: 22rem;
    height: 22rem;
    border-radius: 1rem;
  }
  .points {
    font-size: 2.5em;
    font-weight: 700;
  }
  .ends {
    display: flex;
    justify-content: space-between;
    gap: 2rem;
    color: var(--dim);
  }
  .spot h1 {
    font-size: 4rem;
  }
  .who {
    color: var(--sun);
  }
  .countdown {
    color: var(--dim);
  }
  .countdown strong {
    display: inline-block;
    min-width: 1.2em;
    color: var(--ink);
    font-variant-numeric: tabular-nums;
  }
  /* The answers arrive where the countdown was, without moving the question. */
  .middle > ul,
  .middle > .results {
    animation: arrive 0.45s ease-out;
  }
  @keyframes arrive {
    from {
      opacity: 0;
      transform: translateY(0.4em);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .middle > ul,
    .middle > .results {
      animation: none;
    }
  }
  .time {
    flex: none;
    font-size: 1.5rem;
  }
  .answer {
    flex: 1;
    text-align: center;
    overflow-wrap: anywhere;
  }
  .right {
    color: var(--ok);
    font-size: 2em;
    font-weight: 700;
    line-height: 1.3;
  }
  .middle {
    flex: 1;
    display: flex;
    align-items: center;
    gap: 3rem;
    min-height: 0;
  }
  .results,
  ul {
    flex: 1;
  }
  ul {
    display: grid;
    gap: 0.6em;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    gap: 1rem;
  }
  li span {
    overflow-wrap: anywhere;
  }
  b {
    flex: none;
    display: grid;
    place-items: center;
    width: 1.7em;
    height: 1.7em;
    border-radius: 0.4em;
    background: var(--c);
    color: var(--t);
  }
  .count {
    flex: none;
    min-width: 12rem;
    text-align: center;
  }
  .count strong {
    display: block;
    color: var(--violet);
    font-size: 8rem;
    line-height: 1.1;
    font-variant-numeric: tabular-nums;
  }
  footer {
    display: flex;
    align-items: center;
    justify-content: space-between;
    min-height: 2.5rem;
    font-size: 1.25rem;
    color: var(--dim);
  }
  button {
    min-height: 0;
    font-size: max(1rem, 12px);
    background: #edecfb;
    color: var(--night);
  }
  .exit {
    min-height: 24px;
    padding: 0 0.5rem;
    border-radius: 0.5rem;
    font-size: max(0.6rem, 11px);
    font-weight: 400;
    background: none;
    color: inherit;
  }
</style>
