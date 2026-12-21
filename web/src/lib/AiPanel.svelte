<script lang="ts">
  import { t, type Text } from '../i18n';
  import { toast } from './toast.svelte';

  // Make an event, or add questions to one, from what an AI wrote. With an
  // event, its questions go to the AI as a starting point and only new ones
  // are added back.
  let { event = 0, done }: { event?: number; done?: () => void } = $props();

  type Question = { type: string; question?: string; answers?: string[]; correct?: string | number; accepted?: string[]; seconds?: number; strict?: boolean; points?: number; low?: string; high?: string; liveResults?: boolean };
  type Checked = { event: { title?: string; language?: string; questions: Question[] }; problems: { at: number; code: string }[]; known: number[]; id?: number };

  let text = $state('');
  let fallback = $state('');
  let checked = $state<Checked>();
  let busy = $state(false);
  let failed = $state('');
  const base = $derived(event ? `/host/events/${event}/ai` : '/host/ai');
  const ready = $derived(!!checked && !checked.problems.length && !!text.trim());

  async function copy() {
    failed = '';
    const r = await fetch(base).catch(() => undefined);
    if (!r?.ok) {
      failed = 'noConnection';
      return;
    }
    const words = await r.text();
    try {
      await navigator.clipboard.writeText(words);
      fallback = '';
      toast.show(t('aiCopied'));
    } catch {
      fallback = words; // shown for copying by hand
    }
  }

  let timer: ReturnType<typeof setTimeout> | undefined;
  function typed() {
    clearTimeout(timer);
    failed = '';
    if (!text.trim()) {
      checked = undefined;
      return;
    }
    timer = setTimeout(check, 300);
  }

  async function send(path: string): Promise<Checked | undefined> {
    const r = await fetch(path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ text }) }).catch(() => undefined);
    if (!r) {
      failed = 'noConnection';
      return;
    }
    if (r.headers.get('Content-Type')?.startsWith('application/json')) return r.json();
    failed = r.status === 409 ? 'aiNotDraft' : r.status === 400 ? 'aiTooLong' : 'noConnection';
  }

  async function check() {
    const sent = text;
    const got = await send(`${base}/check`);
    if (got && sent === text) checked = got;
  }

  async function make() {
    if (!ready || busy) return;
    busy = true;
    const got = await send(base);
    busy = false;
    if (!got) return;
    if (got.problems.length) {
      checked = got;
      return;
    }
    if (!event) {
      location.href = `/host/events/${got.id}`;
      return;
    }
    toast.show(t('aiAdded'));
    text = '';
    checked = undefined;
    done?.();
  }

  const kinds: Record<string, Text> = { poll: 'aiPoll', quiz: 'quiz', typed: 'aiTyped', scale: 'scale', wordcloud: 'wordCloud', opentext: 'openText', leaderboard: 'leaderboard', podium: 'podium' };
  const where = (at: number) => (at ? `${t('question')} ${at}: ` : '');
  const adding = $derived(checked ? checked.event.questions.length - checked.known.length : 0);
</script>

<section class="ai" aria-labelledby="ai-title">
  <div class="top">
    <h2 id="ai-title">{t(event ? 'aiAddTitle' : 'aiCreateTitle')}</h2>
    {#if done}<button class="x" onclick={done} aria-label={t('close')} title={t('close')}>✕</button>{/if}
  </div>
  <ol class="steps">
    <li>
      <p>{t(event ? 'aiStepCopyEvent' : 'aiStepCopy')}</p>
      <button onclick={copy}>{t(event ? 'aiCopyEvent' : 'aiCopy')}</button>
      {#if fallback}
        <label for="ai-words">{t('aiCopyByHand')}</label>
        <textarea id="ai-words" readonly rows="6" value={fallback} onfocus={(e) => e.currentTarget.select()}></textarea>
      {/if}
    </li>
    <li><p>{t('aiStepPlan')}</p></li>
    <li>
      <label for="ai-paste">{t('aiStepPaste')}</label>
      <textarea id="ai-paste" bind:value={text} oninput={typed} rows="6" dir="auto" spellcheck="false" placeholder={'```json\n{ "thunderpoll": 1, … }\n```'}></textarea>
    </li>
  </ol>

  <div aria-live="polite">
    {#if failed}
      <p class="problem">{t(failed as Text)}</p>
    {:else if checked?.problems.length}
      <div class="problems">
        <p><strong>{t('aiFix')}</strong></p>
        <ul>
          {#each checked.problems as p, i (i)}<li>{where(p.at)}{t(p.code as Text)}</li>{/each}
        </ul>
        <p class="quiet">{t('aiFixHelp')}</p>
      </div>
    {:else if checked}
      <div class="preview">
        {#if checked.event.title}
          <p><strong dir="auto">{checked.event.title}</strong> · {checked.event.language === 'ar' ? 'العربية' : 'English'}</p>
        {/if}
        <p class="quiet">{event ? `${t('aiNew')}: ${adding}` : `${t('aiQuestions')}: ${checked.event.questions.length}`}</p>
        <ol>
          {#each checked.event.questions as q, i (i)}
            <li class={{ known: checked.known.includes(i + 1) }}>
              <span class="kind">{t(kinds[q.type] ?? 'aiPoll')}{q.seconds ? ` · ${q.seconds}s` : ''}{checked.known.includes(i + 1) ? ` · ${t('aiKnown')}` : ''}</span>
              {#if q.question}<span dir="auto">{q.question}</span>{/if}
              {#if q.answers}<span class="quiet" dir="auto">{q.answers.map((a) => (a === q.correct ? `✓ ${a}` : a)).join(' · ')}</span>{/if}
              {#if q.accepted}<span class="quiet" dir="auto">✓ {q.accepted.join(' · ')}</span>{/if}
              {#if q.points}<span class="quiet" dir="auto">1{q.low ? ` (${q.low})` : ''} – {q.points}{q.high ? ` (${q.high})` : ''}</span>{/if}
            </li>
          {/each}
        </ol>
      </div>
    {/if}
  </div>
  {#if ready}
    <button class="main" onclick={make} aria-disabled={busy ? 'true' : undefined}>{t(event ? 'aiAddButton' : 'aiCreateButton')}</button>
  {/if}
</section>

<style>
  .top {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 0.75rem;
  }
  .x {
    flex: none;
    width: 2.75rem;
    min-height: 2.75rem;
    padding: 0;
    border-radius: 50%;
    font-size: 1.125rem;
    line-height: 1;
  }
  .ai {
    display: grid;
    gap: 0.75rem;
    padding: 1rem;
    border-radius: 1rem;
    box-shadow: inset 0 0 0 1px var(--hair);
  }
  h2,
  p {
    margin: 0;
  }
  .steps {
    display: grid;
    gap: 1rem;
    margin: 0;
    padding-inline-start: 1.25rem;
  }
  .steps li {
    display: grid;
    gap: 0.5rem;
  }
  .steps button {
    justify-self: start;
  }
  textarea {
    width: 100%;
    padding: 0.5rem 0.75rem;
    border: 1px solid var(--line);
    border-radius: 0.75rem;
    background: var(--card);
    color: inherit;
    font: 0.875rem/1.4 ui-monospace, monospace;
    resize: vertical;
  }
  .problems,
  .preview {
    display: grid;
    gap: 0.5rem;
  }
  .problems ul {
    margin: 0;
    padding-inline-start: 1.25rem;
    color: var(--no);
  }
  .preview ol {
    display: grid;
    gap: 0.5rem;
    margin: 0;
    padding-inline-start: 1.5rem;
  }
  .preview li {
    display: grid;
    gap: 0.125rem;
  }
  .kind {
    font-size: 0.8125rem;
    font-weight: 700;
    color: var(--link);
  }
  .known span {
    color: var(--dim);
  }
</style>
