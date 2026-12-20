<script lang="ts">
  import { untrack } from 'svelte';
  import { t } from '../i18n';
  import { Autosave } from './autosave.svelte';
  import type { Act, Listed } from './live';
  import SaveStatus from './SaveStatus.svelte';

  type Props = { p: Listed; number: number; first: boolean; last: boolean; act: Act; open: boolean; toggle: () => void; move: (by: number) => void; remove: () => void };
  let { p, number, first, last, act, open, toggle, move, remove }: Props = $props();

  const MOST = 6;
  // Always one empty line at the end, so there is never an "add" button to find.
  const lines = (list: string[]) => {
    const full = [...list];
    while (full.length < 2 || (full.length < MOST && full.at(-1) !== '')) full.push('');
    return full;
  };

  let question = $state('');
  let options = $state<string[]>([]);
  let live = $state(false);
  let was = false;

  // Take the saved words when opening; while open, what is typed here wins.
  $effect.pre(() => {
    if (open && !was) {
      question = p.question;
      options = lines(p.options);
      live = p.live;
    }
    was = open;
  });

  const save = new Autosave(() => act({ do: 'edit', poll: p.id, question, options: [...options], live }));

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

<li>
  {#if open}
    <div class="form" onfocusout={save.flush}>
      <label for="q{p.id}">{t('question')} {number}</label>
      <!-- svelte-ignore a11y_autofocus -->
      <input id="q{p.id}" bind:value={question} oninput={typed} maxlength="200" dir="auto" autofocus />
      {#each options as _, i}
        <label for="q{p.id}o{i}">{t('answer')} {i + 1}{i > 1 ? ` (${t('optional')})` : ''}</label>
        <input id="q{p.id}o{i}" bind:value={options[i]} oninput={typed} maxlength="100" dir="auto" />
      {/each}
      <label class="check"><input type="checkbox" bind:checked={live} onchange={typed} /> {t('liveHelp')}</label>
      <SaveStatus {save} refused="questionRefused" />
      <button onclick={done}>{t('done')}</button>
    </div>
  {:else}
    <div class="what">
      <strong><span class="quiet">{number}.</span> <span dir="auto">{p.question || t('noQuestion')}</span></strong>
      {#if p.complete}
        <span class="quiet" dir="auto">{p.options.join(' · ')}</span>
      {:else}
        <span class="problem">{t('unfinished')}</span>
      {/if}
      {#if p.live}<span class="quiet">{t('liveResults')}</span>{/if}
    </div>
    <div class="do">
      <button onclick={toggle} aria-label="{t('edit')}: {p.question}">{t('edit')}</button>
      <button onclick={() => move(-1)} aria-disabled={first ? 'true' : undefined} aria-label="{t('moveUp')}: {p.question}">↑</button>
      <button onclick={() => move(1)} aria-disabled={last ? 'true' : undefined} aria-label="{t('moveDown')}: {p.question}">↓</button>
      <button class="danger" onclick={remove} aria-label="{t('remove')}: {p.question}">{t('remove')}</button>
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
  .danger {
    color: var(--no);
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
