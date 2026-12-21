<script lang="ts">
  import { known, t, type Text } from '../i18n';
  import type { State } from './live';

  // The audience's side of questions: ask one, and like the ones others asked.
  let { s, code }: { s: State; code: string } = $props();
  let text = $state('');
  let name = $state('');
  let named = $state(false);
  let busy = $state(false);
  let said = $state<Text | ''>('');
  let mine = $state.raw<number[] | null>(null); // after this phone's own presses
  const liked = $derived(new Set(mine ?? s.liked ?? []));

  async function post(path: string, body: object) {
    const res = await fetch(`/p/${code}/${path}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body), signal: AbortSignal.timeout(8000) });
    if (!res.ok) {
      const why = await res.text();
      throw new Error(known(why) ? why : 'noConnection');
    }
    return res.json();
  }

  async function ask(e: SubmitEvent) {
    e.preventDefault();
    if (busy || !text.trim()) return;
    busy = true;
    said = '';
    try {
      const { waiting } = await post('ask', { text, name: named ? name : '' });
      text = '';
      said = waiting ? 'questionWaits' : 'questionSent';
    } catch (err) {
      said = (err as Error).message as Text;
    }
    busy = false;
  }

  async function like(id: number) {
    const on = !liked.has(id);
    mine = on ? [...liked, id] : [...liked].filter((x) => x !== id);
    try {
      mine = (await post('like', { question: id, like: on })).liked;
    } catch {
      mine = null; // the server's list again
    }
  }
</script>

<section class="ask" aria-labelledby="ask-title">
  <h2 id="ask-title">{t('audienceQuestions')}</h2>
  <form onsubmit={ask}>
    <label for="ask-text">{t('yourQuestion')}</label>
    <textarea id="ask-text" bind:value={text} maxlength="160" rows="3" dir="auto"></textarea>
    <label class="check"><input type="checkbox" bind:checked={named} /> {t('addMyName')}</label>
    {#if named}
      <label for="ask-name">{t('yourNameHere')}</label>
      <input id="ask-name" bind:value={name} maxlength="30" dir="auto" autocomplete="name" />
    {/if}
    <button class="main" aria-disabled={busy || !text.trim() ? 'true' : undefined}>{t('send')}</button>
    <p class="said" role="status">{said ? t(said) : s.qa === 'approve' ? t('afterApproval') : ''}</p>
  </form>
  {#if s.questions?.length}
    <ol>
      {#each s.questions as q (q.id)}
        <li>
          <p dir="auto">{q.text}</p>
          <span class="quiet"><bdi>{q.name || t('anonymous')}</bdi></span>
          <button class="like" aria-pressed={liked.has(q.id)} onclick={() => like(q.id)} aria-label="{q.likes} · {t('like')}: {q.text}"><span aria-hidden="true">▲</span> {q.likes}</button>
        </li>
      {/each}
    </ol>
  {:else}
    <p class="quiet">{t('noQuestionsYet')}</p>
  {/if}
</section>

<style>
  .ask {
    display: grid;
    gap: 1rem;
    text-align: start;
  }
  h2,
  p {
    margin: 0;
  }
  h2 {
    font-size: 1.25rem;
  }
  form {
    display: grid;
    gap: 0.5rem;
  }
  textarea {
    font: inherit;
    padding: 0.75rem;
    border: 1px solid var(--line);
    border-radius: 0.75rem;
    background: var(--card);
    color: inherit;
    resize: vertical;
  }
  .check {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: 2.75rem;
  }
  .check input {
    width: 1.25rem;
    height: 1.25rem;
  }
  .said:empty {
    display: none;
  }
  ol {
    display: grid;
    gap: 0.5rem;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: grid;
    grid-template-columns: 1fr auto;
    gap: 0.25rem 0.75rem;
    align-items: center;
    padding: 0.75rem;
    border-radius: 0.75rem;
    background: var(--soft);
  }
  li p {
    overflow-wrap: anywhere;
  }
  li span {
    grid-row: 2;
    font-size: 0.875rem;
  }
  .like {
    grid-row: 1 / 3;
    grid-column: 2;
    min-width: 3.5rem;
    font-variant-numeric: tabular-nums;
  }
  .like[aria-pressed='true'] {
    background: var(--acc);
    color: var(--on);
  }
</style>
