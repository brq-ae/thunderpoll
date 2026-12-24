<script lang="ts">
  import { tick } from 'svelte';
  import { t } from '../i18n';
  import { history, moved, now, type Result } from './history.svelte';
  import type { Act, Kind, Listed, Reply } from './live';
  import QuestionCard from './QuestionCard.svelte';

  type Props = { polls: Listed[]; act: Act; live?: boolean; running?: boolean; current?: number; next?: number; start?: (poll: number) => void };
  let { polls, act, live = false, running = false, current, next, start }: Props = $props();
  // During an event the add buttons wait behind one button, to keep the page short.
  let adding = $state(false);
  const showAdds = $derived(!live || adding);
  let open = $state(0);
  let busy = $state(false);

  // Setting many timers at once, only on questions that have not started.
  const timed = $derived(polls.filter((p) => p.phase === 'ready' && (p.kind === 'quiz' || p.kind === 'typed')));
  let timing = $state(false);
  let picked = $state<number[]>([]);
  let seconds = $state(30);
  let strict = $state(false);
  let unpicked = $state(false);
  const all = $derived(timed.length > 0 && timed.every((p) => picked.includes(p.id)));
  function startTiming() {
    timing = !timing;
    picked = timed.map((p) => p.id);
    seconds = timed[0]?.seconds ?? 30;
    strict = timed[0]?.strict ?? false;
    unpicked = false;
  }
  const applyTimers = () => history.wait(timers());
  async function timers() {
    const ids = picked.filter((id) => timed.some((p) => p.id === id));
    unpicked = !ids.length;
    if (unpicked) return;
    const was = timed.filter((p) => ids.includes(p.id)).map((p) => ({ id: p.id, seconds: p.seconds ?? 30, strict: !!p.strict }));
    const redo = () => call({ do: 'timers', polls: was.map((p) => now(p.id)), seconds, strictSet: strict });
    if ((await redo()).r !== 'ok') return;
    timing = false;
    history.did({
      done: () => t('timersChanged'),
      undone: () => t('timersUndone'),
      // Each question gets back its own time, a group at a time.
      async undo() {
        const groups = new Map<string, typeof was>();
        for (const p of was) groups.set(`${p.seconds} ${p.strict}`, [...(groups.get(`${p.seconds} ${p.strict}`) ?? []), p]);
        let worst: Result = 'ok';
        for (const list of groups.values()) {
          const { r } = await call({ do: 'timers', polls: list.map((p) => now(p.id)), seconds: list[0]!.seconds, strictSet: list[0]!.strict });
          if (r !== 'ok') worst = r;
        }
        return worst;
      },
      redo: async () => (await redo()).r,
    });
  }

  // Only questions that were not asked yet can change places.
  const firstReady = $derived(polls.findIndex((p) => p.phase === 'ready'));

  const hasQuiz = $derived(polls.some((p) => p.kind));
  const label = (p: Listed) => p.question || t(p.kind === 'podium' ? 'podium' : p.kind === 'board' ? 'leaderboard' : 'noQuestion');

  // A quiz ends with its podium, so new quiz steps go in front of it.
  async function addQuiz(kind: Kind) {
    const last = polls.map((p) => p.kind === 'podium' && p.phase === 'ready').lastIndexOf(true);
    const like = polls.filter((p) => p.kind === 'quiz' || p.kind === 'typed').at(-1);
    const first = !hasQuiz;
    await add({ kind, seconds: like?.seconds ?? 30, strict: like?.strict ?? false, ...(kind !== 'podium' && last >= 0 && { at: last }) });
    if (first) await act({ do: 'add', kind: 'podium' });
  }

  // Asks the server, and says what came of it in the words Undo needs.
  async function call(order: object): Promise<{ r: Result; id: number }> {
    let reply: Reply = {};
    const got = await act(order, (x) => (reply = x));
    const r: Result = got === 'ok' ? 'ok' : got === 'offline' ? 'offline' : reply.problem === 'changedElsewhere' ? 'changed' : 'refused';
    return { r, id: reply.id ?? 0 };
  }
  const find = (id: number) => polls.find((p) => p.id === now(id));
  const place = (id: number) => polls.findIndex((p) => p.id === now(id)) + 1;
  // Everything the host wrote, to put a question back as it was.
  const words = (p: Listed) => ({ question: p.question, options: p.options, live: p.live, kind: p.kind, correct: p.correct, seconds: p.seconds, strict: p.strict, points: p.options.length, low: p.low, high: p.high });

  // Keyboard and screen reader users stay where they were.
  async function focus(id: number) {
    await tick();
    document.getElementById(`poll-${now(id)}`)?.focus();
  }
  async function focusNear(at: number) {
    await tick();
    const p = polls[Math.min(at, polls.length - 1)];
    (p ? document.getElementById(`poll-${p.id}`) : document.querySelector<HTMLElement>('.adds button'))?.focus();
  }

  // Deleting, restoring and deleting again, as often as Undo and Redo ask.
  async function binned(id: number) {
    const { r, id: kept } = await call({ do: 'remove', poll: now(id) });
    return { r, kept };
  }
  async function unbinned(id: number, kept: number) {
    const { r, id: back } = await call({ do: 'restore', bin: kept });
    if (r === 'ok') {
      moved(id, back);
      focus(back);
    }
    return r;
  }

  const add = (more: object = {}) => history.wait(addNew(more));
  async function addNew(more: object) {
    if (busy) return;
    busy = true;
    const { r, id } = await call({ do: 'add', question: '', options: [], ...more });
    busy = false;
    if (r !== 'ok' || !id) return;
    open = id;
    let kept = 0;
    // Undo takes away a new question only while it is still as new.
    let ver = find(id)?.ver ?? '';
    history.did(
      {
        done: () => t('redone'),
        undone: () => t('addUndone'),
        async undo() {
          const at = place(id) - 1;
          const { r, id: got } = await call({ do: 'remove', poll: now(id), expect: ver });
          if (r === 'ok') ((kept = got), focusNear(at));
          return r;
        },
        async redo() {
          const r = await unbinned(id, kept);
          ver = find(id)?.ver ?? ver;
          return r;
        },
      },
      true,
    );
  }

  const remove = (p: Listed, at: number) => history.wait(removing(p, at));
  async function removing(p: Listed, at: number) {
    const first = await binned(p.id);
    if (first.r !== 'ok') return;
    let kept = first.kept;
    focusNear(at);
    const n = at + 1;
    history.did({
      done: () => t('questionDeleted', n),
      undone: () => t('questionBack', place(p.id)),
      undo: () => unbinned(p.id, kept),
      async redo() {
        const at = place(p.id) - 1;
        const got = await binned(p.id);
        if (got.r === 'ok') ((kept = got.kept), focusNear(at));
        return got.r;
      },
    });
  }

  // A question was closed after editing: one step back to how it was opened.
  function edited(before: Listed) {
    const after = find(before.id);
    if (!after || after.ver === before.ver) return;
    const n = place(before.id);
    let ver = after.ver;
    const put = (p: Listed) => async () => {
      const { r } = await call({ do: 'edit', poll: now(p.id), ...words(p), expect: ver });
      if (r === 'ok') {
        ver = find(p.id)?.ver ?? '';
        focus(p.id);
      }
      return r;
    };
    history.did({ done: () => t('questionChanged', place(before.id) || n), undone: () => t('changeUndone', place(before.id) || n), undo: put(before), redo: put(after) });
  }

  function move(p: Listed, at: number) {
    const from = polls.indexOf(p);
    if (at < firstReady || at >= polls.length) return;
    const to = (where: number) => async () => {
      const { r } = await call({ do: 'place', poll: now(p.id), at: where });
      if (r === 'ok') focus(p.id);
      return r;
    };
    history.wait(
      act({ do: 'place', poll: p.id, at }).then((got) => {
        if (got === 'ok') history.did({ done: () => t('redone'), undone: () => t('moveUndone'), undo: to(from), redo: to(at) }, true);
      }),
    );
  }
</script>

<svelte:window onkeydown={history.keys} />

<section aria-label={t('questions')}>
  <h2>{t('questions')}</h2>
  {#if polls.length}
    <ol>
      {#each polls as p, i (p.id)}
        {#if p.phase === 'ready'}
          <QuestionCard {p} {act} number={i + 1} first={i === firstReady} last={i === polls.length - 1} open={open === p.id} toggle={() => (open = open === p.id ? 0 : p.id)} move={(by) => move(p, i + by)} remove={() => remove(p, i)} {edited} {running} up={p.id === next} start={live && !running && start && p.complete && p.id !== next ? () => start(p.id) : undefined} />
        {:else}
          <li id="poll-{p.id}" tabindex="-1" class={{ onair: p.id === current }}><strong><span class="quiet">{i + 1}.</span> <span dir="auto">{label(p)}</span></strong> {#if p.id === current}<span class="tag">{t('now')}</span>{:else}<span class="quiet small">{p.phase === 'open' ? t('openNow') : t('asked')}</span>{/if}</li>
        {/if}
      {/each}
    </ol>
  {:else}
    <p class="quiet">{t('noQuestions')}</p>
  {/if}
  {#if live}<button class="add-menu" aria-expanded={adding} onclick={() => (adding = !adding)}>{t('addMenu')}</button>{/if}
  {#if showAdds}
  <div class="adds">
    <button onclick={() => add()}>+ {t('addQuestion')}</button>
    <button onclick={() => add({ kind: 'scale', points: 5 })}>+ {t('addScale')}</button>
    <button onclick={() => add({ kind: 'cloud' })}>+ {t('addCloud')}</button>
    <button onclick={() => add({ kind: 'text' })}>+ {t('addText')}</button>
  </div>
  <div class="adds">
    <button onclick={() => addQuiz('quiz')}>+ {t('addQuiz')}</button>
    <button onclick={() => addQuiz('typed')}>+ {t('addTyped')}</button>
    {#if hasQuiz}
      <button onclick={() => addQuiz('board')}>+ {t('leaderboard')}</button>
      {#if !polls.some((p) => p.kind === 'podium' && p.phase === 'ready')}<button onclick={() => addQuiz('podium')}>+ {t('podium')}</button>{/if}
    {/if}
  </div>
  {#if hasQuiz}<p class="quiet">{t('quizHelp')}</p>{/if}
  {/if}
  {#if timed.length && showAdds}
    <button class="timers" aria-expanded={timing} onclick={startTiming}>{t('setTimers')}</button>
    {#if timing}
      <div class="timing" role="group" aria-labelledby="timers-title">
        <h3 id="timers-title">{t('setTimers')}</h3>
        <p class="quiet">{t('timersHelp')}</p>
        <label class="check"><input type="checkbox" checked={all} onchange={(e) => (picked = e.currentTarget.checked ? timed.map((p) => p.id) : [])} /> <strong>{t('selectAll')}</strong></label>
        {#each timed as p (p.id)}
          <label class="check"><input type="checkbox" value={p.id} bind:group={picked} /> <span><span class="quiet">{polls.indexOf(p) + 1}.</span> <span dir="auto">{label(p)}</span> <span class="quiet small">{p.seconds} {t('secondsShort')}{p.strict ? ` · ${t('strict')}` : ''}</span></span></label>
        {/each}
        <label for="timers-seconds">{t('timeToAnswer')}</label>
        <select id="timers-seconds" bind:value={seconds}>
          {#each [...new Set([10, 15, 20, 30, 45, 60, 90, 120, 180, 300, seconds])].sort((a, b) => a - b) as n}<option value={n}>{n}</option>{/each}
        </select>
        <fieldset>
          <legend>{t('strictChoice')}</legend>
          <label class="check"><input type="radio" name="timers-strict" value={true} bind:group={strict} /> {t('strictOn')}</label>
          <label class="check"><input type="radio" name="timers-strict" value={false} bind:group={strict} /> {t('strictOff')}</label>
        </fieldset>
        <p class="problem" role="alert">{unpicked ? t('pickSome') : ''}</p>
        <button class="apply" onclick={applyTimers}>{t('applyTimers')}</button>
      </div>
    {/if}
  {/if}
</section>

<style>
  section {
    display: grid;
    gap: 0.75rem;
  }
  .adds {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(11rem, 1fr));
    gap: 0.5rem;
  }
  h2,
  p {
    margin: 0;
  }
  h2 {
    font-size: 1.25rem;
  }
  ol {
    margin: 0;
    padding: 0;
    list-style: none;
    border-radius: 1.25rem;
    background: var(--card);
    box-shadow: inset 0 0 0 1px var(--hair);
  }
  ol > :global(li + li) {
    border-block-start: 1px solid var(--hair);
  }
  li {
    padding: 0.875rem 1rem;
    overflow-wrap: anywhere;
  }
  .timing {
    display: grid;
    gap: 0.5rem;
    padding: 1rem;
    border-radius: 1rem;
    box-shadow: inset 0 0 0 1px var(--hair);
  }
  h3 {
    margin: 0;
    font-size: 1.125rem;
  }
  fieldset {
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend {
    padding: 0;
  }
  .check {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    min-height: 2.75rem;
    overflow-wrap: anywhere;
  }
  .check input {
    flex: none;
    width: 1.375rem;
    height: 1.375rem;
    min-height: 0;
    margin: 0;
    padding: 0;
    accent-color: var(--acc);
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
  .problem:empty {
    display: none;
  }
  .apply {
    background: var(--acc);
    color: var(--on);
  }
  .onair {
    box-shadow: inset 4px 0 0 var(--acc);
  }
  :global([dir='rtl']) .onair {
    box-shadow: inset -4px 0 0 var(--acc);
  }
  .tag {
    display: inline-block;
    margin-inline-start: 0.25rem;
    padding: 0.125rem 0.5rem;
    border-radius: 999px;
    background: var(--acc);
    color: var(--on);
    font-size: 0.8125rem;
    font-weight: 600;
  }
  .add-menu {
    justify-self: start;
    min-width: 8rem;
  }
  .small {
    display: block;
    font-size: 0.875rem;
  }
</style>
