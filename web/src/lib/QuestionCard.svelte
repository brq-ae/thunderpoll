<script lang="ts">
  import { untrack } from 'svelte';
  import { t } from '../i18n';
  import { Autosave } from './autosave.svelte';
  import { history } from './history.svelte';
  import type { Act, Listed } from './live';
  import SaveStatus from './SaveStatus.svelte';

  type Props = { p: Listed; number: number; first: boolean; last: boolean; act: Act; open: boolean; toggle: () => void; move: (by: number) => void; remove: () => void; edited: (before: Listed) => void; running?: boolean; up?: boolean; start?: () => void };
  let { p, number, first, last, act, open, toggle, move, remove, edited, running = false, up = false, start }: Props = $props();
  // Starting out of turn asks once, so a slip never starts the wrong question.
  let sure = $state(false);
  function go() {
    if (!sure) {
      sure = true;
      setTimeout(() => (sure = false), 5000);
      return;
    }
    sure = false;
    start?.();
  }

  const MOST = 6;
  // Always one empty line at the end, so there is never an "add" button to find.
  const lines = (list: string[]) => {
    const full = [...list];
    while (full.length < (p.kind === 'typed' ? 1 : 2) || (full.length < MOST && full.at(-1) !== '')) full.push('');
    return full;
  };

  let question = $state('');
  let options = $state<string[]>([]);
  let live = $state(false);
  let correct = $state(-1);
  let seconds = $state(30);
  let strict = $state(false);
  let points = $state(5);
  let low = $state('');
  let high = $state('');
  const own = $derived(p.kind === 'scale' || p.kind === 'cloud' || p.kind === 'text'); // no answers to write
  const board = $derived(p.kind === 'board' || p.kind === 'podium');
  const name = $derived(p.question || t(p.kind === 'podium' ? 'podium' : p.kind === 'board' ? 'leaderboard' : 'noQuestion'));
  let was = false;
  let before: Listed | undefined;

  // Take the saved words when opening; while open, what is typed here wins.
  // Closing tells the list what changed, once the last words are saved, so
  // one Undo puts the question back as it was opened.
  $effect.pre(() => {
    if (!open && was && before) {
      const opened = before;
      before = undefined;
      history.wait(untrack(() => save.flush()).then(() => edited(opened)));
    }
    if (open && !was) {
      before = $state.snapshot(p) as Listed;
      question = p.question;
      options = lines(p.options);
      live = p.live;
      correct = p.correct;
      seconds = p.seconds ?? 30;
      strict = p.strict ?? false;
      points = p.options.length || 5;
      low = p.low ?? '';
      high = p.high ?? '';
    }
    was = open;
  });

  const save = new Autosave(() => act({ do: 'edit', poll: p.id, question, options: [...options], live, kind: p.kind, correct, seconds, strict, points, low, high }));

  function typed() {
    leaving = false;
    options = lines(options);
    save.touch();
  }

  // Closes at once, or without a connection as soon as the words are safe.
  let leaving = $state(false);
  async function done() {
    leaving = true;
    await save.flush();
    if (leaving && save.status !== 'offline') close();
  }
  function close() {
    leaving = false;
    if (open) toggle();
  }
  $effect(() => {
    if (leaving && save.status === 'saved') untrack(close);
  });
</script>

<li id="poll-{p.id}" tabindex="-1" class={{ up }}>
  {#if open && !board}
    <div class="form" onfocusout={save.flush}>
      <label for="q{p.id}">{t('question')} {number}</label>
      <!-- svelte-ignore a11y_autofocus -->
      <input id="q{p.id}" bind:value={question} oninput={typed} maxlength="200" dir="auto" autofocus />
      {#if p.kind === 'scale'}
        <label for="q{p.id}points">{t('points')}</label>
        <select id="q{p.id}points" bind:value={points} onchange={typed}>
          {#each [3, 4, 5, 6, 7, 10] as n}<option value={n}>1 – {n}</option>{/each}
        </select>
        <label for="q{p.id}low">{t('lowEnd')}</label>
        <input id="q{p.id}low" bind:value={low} oninput={typed} maxlength="40" dir="auto" />
        <label for="q{p.id}high">{t('highEnd')}</label>
        <input id="q{p.id}high" bind:value={high} oninput={typed} maxlength="40" dir="auto" />
      {:else if p.kind === 'cloud'}
        <p class="quiet">{t('cloudHelp')}</p>
      {:else if p.kind === 'text'}
        <p class="quiet">{t('textHelp')}</p>
      {/if}
      {#each own ? [] : options as _, i}
        <label for="q{p.id}o{i}">{t(p.kind === 'typed' ? 'acceptedAnswer' : 'answer')} {i + 1}{i > (p.kind === 'typed' ? 0 : 1) ? ` (${t('optional')})` : ''}</label>
        <input id="q{p.id}o{i}" bind:value={options[i]} oninput={typed} maxlength="100" dir="auto" />
        {#if p.kind === 'quiz' && options[i]?.trim()}
          <label class="check"><input type="radio" name="right{p.id}" value={i} bind:group={correct} onchange={typed} /> {t('thisIsRight')}</label>
        {/if}
      {/each}
      {#if p.kind === 'cloud' || p.kind === 'text'}
        <!-- shown when the host decides -->
      {:else if p.kind && p.kind !== 'scale'}
        {#if p.kind === 'typed'}<p class="quiet">{t('typedHelp')}</p>{/if}
        <label for="q{p.id}time">{t('timeToAnswer')}</label>
        <select id="q{p.id}time" bind:value={seconds} onchange={typed}>
          {#each [...new Set([10, 20, 30, 60, 90, 120, 180, 300, seconds])].sort((a, b) => a - b) as n}<option value={n}>{n}</option>{/each}
        </select>
        <label class="check"><input type="checkbox" bind:checked={strict} onchange={typed} /> {t('strictHelp')}</label>
      {:else}
        <label class="check"><input type="checkbox" bind:checked={live} onchange={typed} /> {t('liveHelp')}</label>
      {/if}
      <SaveStatus {save} refused="questionRefused" />
      <button onclick={done}>{t('done')}</button>
    </div>
  {:else}
    <div class="what">
      <strong><span class="quiet">{number}.</span> <span dir="auto">{name}</span>{#if up}<span class="tag">{t('upNext')}</span>{/if}</strong>
      {#if !p.complete}
        <span class="problem">{t(p.kind === 'quiz' ? 'unfinishedQuiz' : p.kind === 'typed' ? 'unfinishedTyped' : own ? 'needsQuestion' : 'unfinished')}</span>
      {:else if p.kind === 'scale'}
        <span class="quiet" dir="auto">{t('scale')}: {[`1${p.low ? ` (${p.low})` : ''}`, `${p.options.length}${p.high ? ` (${p.high})` : ''}`].join(' – ')}</span>
      {:else if p.kind === 'cloud'}
        <span class="quiet">{t('wordCloud')}</span>
      {:else if p.kind === 'text'}
        <span class="quiet">{t('openText')}</span>
      {:else if !board}
        <span class="quiet" dir="auto">{p.options.map((o, i) => (i === p.correct && p.kind === 'quiz' ? `✓ ${o}` : o)).join(' · ')}</span>
      {/if}
      {#if (p.kind === 'quiz' || p.kind === 'typed')}<span class="quiet">{t('quiz')} · {t('timeToAnswer')}: {p.seconds}{p.strict ? ` · ${t('strict')}` : ''}</span>{/if}
      {#if p.live}<span class="quiet">{t('liveResults')}</span>{/if}
    </div>
    <div class="do">
      {#if start}<button class={['start', { sure }]} onclick={go} aria-label="{t(sure ? 'startSure' : 'startThis')}: {name}">{t(sure ? 'startSure' : 'startThis')}</button>{/if}
      {#if !board}<button onclick={toggle} aria-label="{t('edit')}: {name}">{t('edit')}</button>{/if}
      {#if p.kind === 'quiz' || p.kind === 'typed'}
        <label class="tick"><input type="checkbox" checked={!!p.strict} onchange={(e) => act({ do: 'timers', polls: [p.id], strictSet: e.currentTarget.checked })} aria-label="{t('strictTick')}: {name}" /> <span aria-hidden="true">{t('strictTick')}</span></label>
      {/if}
      {#if !running}
      <button onclick={() => move(-1)} aria-disabled={first ? 'true' : undefined} aria-label="{t('moveUp')}: {name}">↑</button>
      <button onclick={() => move(1)} aria-disabled={last ? 'true' : undefined} aria-label="{t('moveDown')}: {name}">↓</button>
      <button class="danger" onclick={remove} aria-label="{t('remove')}: {name}">{t('remove')}</button>
      {/if}
    </div>
  {/if}
</li>

<style>
  li {
    padding: 0.875rem 1rem;
  }
  .form {
    display: grid;
    gap: 0.5rem;
  }
  .what > * {
    display: block;
    overflow-wrap: anywhere;
  }
  .what .quiet,
  .what .problem {
    font-size: 0.875rem;
  }
  .what strong .quiet {
    font-size: inherit;
  }
  .do {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    margin-block-start: 0.625rem;
  }
  .up {
    box-shadow: inset 4px 0 0 var(--acc);
  }
  :global([dir='rtl']) .up {
    box-shadow: inset -4px 0 0 var(--acc);
  }
  .tag {
    display: inline-block;
    margin-inline-start: 0.5rem;
    padding: 0.125rem 0.5rem;
    border-radius: 999px;
    background: var(--acc);
    color: var(--on);
    font-size: 0.8125rem;
    vertical-align: middle;
  }
  .start {
    background: var(--acc);
    color: var(--on);
  }
  .start.sure {
    box-shadow: 0 0 0 3px var(--sun);
  }
  .tick {
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
    min-height: 2.75rem;
    padding-inline: 0.75rem;
    border-radius: 0.75rem;
    background: var(--soft);
    font-weight: 600;
    cursor: pointer;
  }
  .tick input {
    width: 1.25rem;
    height: 1.25rem;
    margin: 0;
    accent-color: var(--acc);
  }
  .danger {
    color: var(--no);
  }
  .check {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    min-height: 2.75rem;
  }
  select {
    min-height: 2.75rem;
    padding: 0.5rem 0.75rem;
    border: 1px solid var(--line);
    border-radius: 0.75rem;
    background: var(--card);
    font: inherit;
    color: inherit;
  }
  p {
    margin: 0;
  }
  .check input:not([type='checkbox']) {
    min-height: 0;
    padding: 0;
  }
  .check input,
  .check input:not([type='checkbox']) {
    flex: none;
    width: 1.5rem;
    height: 1.5rem;
    accent-color: var(--acc);
  }
</style>
