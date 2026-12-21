<script lang="ts">
  import { onMount } from 'svelte';
  import { t } from './i18n';
  import Board from './lib/Board.svelte';
  import Cloud from './lib/Cloud.svelte';
  import Answers from './lib/Answers.svelte';
  import { Clock, sync } from './lib/clock.svelte';
  import Credit from './lib/Credit.svelte';
  import { follow, pause, type State, type You } from './lib/live';
  import AskPanel from './lib/AskPanel.svelte';
  import PlayerName from './lib/PlayerName.svelte';
  import Results from './lib/Results.svelte';
  import Columns from './lib/Columns.svelte';
  import TimeBar from './lib/TimeBar.svelte';

  let { code, state: first, you: mine }: { code: string; state: State; you: You } = $props();

  // svelte-ignore state_referenced_locally
  sync(first.now);
  // svelte-ignore state_referenced_locally
  let s = $state.raw(first);
  // svelte-ignore state_referenced_locally
  let saved = $state.raw(mine);
  let sending = $state.raw<You | null>(null);
  let slow = $state(false);
  let lateFor = $state(0);
  let online = $state(true);
  let news = $state('');
  let asking = $state(false); // the questions panel is open over a poll

  const poll = $derived(s.poll);
  const answer = $derived(sending && sending.poll === poll?.id ? sending : poll && saved.poll === poll.id ? saved : undefined);
  const chosen = $derived(answer?.option ?? 0);
  const answered = $derived(!!chosen || !!answer?.text);

  const quiz = $derived(poll?.kind === 'quiz' || poll?.kind === 'typed');
  const board = $derived(poll?.kind === 'board' || poll?.kind === 'podium');
  const clock = new Clock(() => quiz && s.phase === 'open');
  const limit = $derived((poll?.seconds ?? 0) * 1000);
  const left = $derived((poll?.startsAt ?? 0) + limit - clock.now);
  const timeUp = $derived(quiz && !!poll?.strict && left + (s.me?.more ? limit * 2 : 0) <= 0);
  const open = $derived(s.phase === 'open' && !timeUp);
  let words = $state('');
  const got = (next: State) => next.v >= s.v && (s = next);

  async function more() {
    try {
      const res = await fetch(`/p/${code}/more`, { method: 'POST', signal: AbortSignal.timeout(8000) });
      if (res.ok) got(await res.json());
    } catch {
      // no connection; the button stays, to try again
    }
  }

  function write(e: SubmitEvent) {
    e.preventDefault();
    if (words.trim()) choose(0, words.trim());
  }

  onMount(() =>
    follow(`/p/${code}`, {
      state(next) {
        if (next.phase !== s.phase || next.poll?.id !== s.poll?.id) {
          if (next.phase === 'open') news = `${t('newQuestion')}: ${next.poll?.question}`;
          else if (next.phase === 'reading') news = next.poll?.question ?? '';
          else if (next.phase === 'shown') news = next.poll?.kind === 'quiz' || next.poll?.kind === 'typed' ? '' : t('resultsShown');
          else news = '';
        }
        if (next.poll?.id !== s.poll?.id) words = '';
        s = next;
      },
      you(y) {
        if (y.poll !== saved.poll || y.seq > saved.seq) saved = y;
      },
      online: (ok) => (online = ok),
    }),
  );

  function choose(option: number, text = '') {
    if (!poll || !open || (text ? text === answer?.text : option === chosen)) return;
    const idle = !sending;
    // Always above the last number, even if this phone's clock is wrong.
    const last = Math.max(saved.poll === poll.id ? saved.seq : 0, sending?.seq ?? 0);
    sending = { poll: poll.id, option, text, seq: Math.max(Date.now(), last + 1) };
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
  {#if s.qa && poll && s.phase !== 'ended'}
    <button class="toggle" aria-expanded={asking} onclick={() => (asking = !asking)}>{asking ? t('backToPoll') : `${t('audienceQuestions')} (${s.questions?.length ?? 0})`}</button>
  {/if}
  {#if asking && s.qa && poll}
    <AskPanel {s} {code} />
  {:else if !poll}
    <div class="centre">
      {#if s.phase === 'ended'}
        <h1>{t(s.rehearsal ? 'rehearsalOver' : 'eventOver')}</h1>
        <p class="quiet">{t('thanks')}</p>
        {#if s.me?.total}<p class="score">{t('yourScore')}: <strong>{s.me.total}</strong>{#if s.me.place}{' · '}{t('place')}: <strong>{s.me.place}</strong>{/if}</p>{/if}
      {:else if s.phase === 'soon'}
        <h1>{t('notYet')}</h1>
        <p class="quiet">{t('notYetHelp')}</p>
      {:else}
        <h1>{t('youreIn')}</h1>
        <p class="quiet">{t('waitHere')}</p>
        {#if s.me}<PlayerName me={s.me} {code} {got} />{/if}
      {/if}
    </div>
    {#if s.qa && s.phase !== 'ended'}<AskPanel {s} {code} />{/if}
  {:else if board}
    <h1 dir="auto">{poll.question || t(poll.kind === 'podium' ? 'podium' : 'leaderboard')}</h1>
    {#if s.me}<p class="score"><bdi>{s.me.name}</bdi>: <strong>{s.me.total}</strong>{#if s.me.place}{' · '}{t('place')}: <strong>{s.me.place}</strong>{/if}</p>{/if}
    <Board board={s.board ?? []} podium={poll.kind === 'podium'} />
  {:else}
    {#if quiz && s.me && s.phase !== 'shown'}<PlayerName me={s.me} {code} {got} />{/if}
    <h1 dir="auto">{poll.question}</h1>
    {#if s.phase === 'reading'}<p class="quiet">{t('answersSoon')}</p>{/if}
    {#if quiz && s.phase === 'open'}
      <div class="time">
        {#if timeUp}
          <p><strong>{t('timeUp')}</strong></p>
        {:else if s.me?.more}
          <p>{t('moreOn')}</p>
        {:else}
          {#if left > 0}<TimeBar {left} of={limit} />{:else if !answered}<p>{t('stillOpen')}</p>{/if}
          {#if left > 0}<button onclick={more}>{t('moreTime')}</button>{/if}
        {/if}
      </div>
    {/if}
    {#if quiz && s.phase === 'shown'}
      {#if poll.cancelled}
        <p>{t('notCounted')}</p>
      {:else}
        <p class={['verdict', { good: s.me?.right }]} role="status">{s.me?.right ? `✓ ${t('correct')}` : answered ? t('notThisTime') : t('missedIt')}</p>
        {#if poll.accepted}<p>{t('theAnswer')}: <strong>{#each poll.accepted as a, i}{i ? ' · ' : ''}<bdi>{a}</bdi>{/each}</strong></p>{/if}
        {#if poll.accepted && answer?.text}<p class="quiet">{t('yourAnswer')}: <bdi>{answer.text}</bdi></p>{/if}
        {#if s.me}<p class="score"><bdi>+{s.me.points}</bdi> · {t('total')}: <strong>{s.me.total}</strong>{#if s.me.place}{' · '}{t('place')}: <strong>{s.me.place}</strong>{/if}</p>{/if}
      {/if}
    {/if}
    {#if poll.kind === 'text' && (s.phase === 'open' || s.phase === 'closing')}
      <form class="typed" onsubmit={write}>
        <label for="words">{t('yourAnswer')}</label>
        <textarea id="words" bind:value={words} maxlength="200" rows="4" dir="auto" readonly={!open}></textarea>
        <p class="quiet" aria-live="off"><bdi dir="ltr">{[...words].length} / 200</bdi> · {t('textPrivate')}</p>
        <button class="main" aria-disabled={open ? undefined : 'true'}>{t('send')}</button>
        {#if answer?.text}<p>{t('youSent')}: <strong><bdi>{answer.text}</bdi></strong></p>{/if}
      </form>
    {:else if (poll.kind === 'typed' || poll.kind === 'cloud') && (s.phase === 'open' || s.phase === 'closing')}
      <form class="typed" onsubmit={write}>
        <label for="words">{t(poll.kind === 'cloud' ? 'yourWord' : 'yourAnswer')}</label>
        <input id="words" bind:value={words} maxlength={poll.kind === 'cloud' ? 30 : 60} dir="auto" autocomplete="off" autocapitalize="none" spellcheck="false" readonly={!open} />
        <button class="main" aria-disabled={open ? undefined : 'true'}>{t('send')}</button>
        {#if answer?.text}<p>{t('youSent')}: <strong><bdi>{answer.text}</bdi></strong></p>{/if}
      </form>
    {:else if (s.phase === 'open' || s.phase === 'closing') && poll.kind === 'scale' && poll.options}
      <div class="scale" style:--n={poll.options.length}>
        {#each poll.options as o (o.id)}
          <button class="point" aria-pressed={o.id === chosen} aria-disabled={open ? undefined : 'true'} onclick={() => choose(o.id)} aria-label={[o.label, o === poll.options[0] ? poll.low : o === poll.options.at(-1) ? poll.high : ''].filter(Boolean).join(' · ')}>{o.label}</button>
        {/each}
      </div>
      {#if poll.low || poll.high}<p class="ends" aria-hidden="true"><span dir="auto">{poll.low}</span><span dir="auto">{poll.high}</span></p>{/if}
    {:else if (s.phase === 'open' || s.phase === 'closing') && poll.options}
      <div class="options">
        {#each poll.options as o, i (o.id)}
          <button class="option c{i}" aria-pressed={o.id === chosen} aria-disabled={open ? undefined : 'true'} onclick={() => choose(o.id)}>
            <b aria-hidden="true">{o.letter}</b><span dir="auto">{o.label}</span>
          </button>
        {/each}
      </div>
    {/if}
    <p class={['status', { good: s.phase === 'open' && answered && !sending, reserve: s.phase === 'open' }]} role="status">{#if sending}{slow ? t('retrying') : t('sending')}{:else if lateFor === poll.id}{t('late')}{:else if s.phase === 'open'}{answered ? `✓ ${t(open ? 'saved' : 'savedNow')}` : timeUp || poll.kind === 'typed' || poll.kind === 'cloud' || poll.kind === 'text' ? '' : t('choose')}{:else if s.phase === 'closing'}{t('collecting')}{:else if s.phase === 'hidden'}{t('finished')}{/if}</p>
    {#if s.results && poll.options && poll.kind === 'scale'}
      <Columns options={poll.options} results={s.results} low={poll.low} high={poll.high} mine={chosen} />
    {:else if s.results && poll.options}<Results options={poll.options} results={s.results} mine={chosen} correct={poll.correct} />{/if}
    {#if s.words && poll.kind === 'text'}<Answers words={s.words.slice(0, 20)} />{:else if s.words}<Cloud words={s.words.slice(0, 20)} />{/if}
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
  .toggle {
    width: 100%;
    margin-block-end: 1rem;
  }
  .time {
    display: grid;
    gap: 0.5rem;
    margin-block-end: 1rem;
  }
  .time p,
  .typed p {
    margin: 0;
  }
  .typed {
    display: grid;
    gap: 0.5rem;
  }
  .typed input,
  .typed textarea {
    min-height: 3.5rem;
    font-size: 1.25rem;
  }
  .typed textarea {
    resize: vertical;
    font: inherit;
    font-size: 1.125rem;
  }
  .scale {
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    gap: 0.375rem;
  }
  .point {
    min-height: 3.5rem;
    padding: 0;
    font-size: 1.25rem;
    font-weight: 700;
  }
  .point[aria-pressed='true'] {
    background: var(--acc);
    color: var(--on);
  }
  .ends {
    display: flex;
    justify-content: space-between;
    gap: 1rem;
    margin-block: 0.5rem 0;
    color: var(--dim);
    font-size: 0.9375rem;
  }
  .verdict {
    margin-block: 0 0.5rem;
    font-size: 1.5rem;
    font-weight: 700;
  }
  .score {
    font-size: 1.25rem;
    overflow-wrap: anywhere;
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
