<script lang="ts">
  import { known, t, type Text } from '../i18n';
  import type { Me, State } from './live';

  let { me, code, got }: { me: Me; code: string; got: (s: State) => void } = $props();
  let open = $state(false);
  let name = $state('');
  let busy = $state(false);
  let problem = $state<Text>();

  async function save(to: string) {
    if (busy) return;
    busy = true;
    problem = undefined;
    try {
      const res = await fetch(`/p/${code}/name`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name: to }), signal: AbortSignal.timeout(8000) });
      if (res.ok) {
        got(await res.json());
        if (to) open = false;
      } else {
        const said = await res.text();
        problem = known(said) ? said : 'noConnection';
      }
    } catch {
      problem = 'noConnection';
    }
    busy = false;
  }
</script>

<div class="card">
  <p>{t('playingAs')} <strong><bdi>{me.name}</bdi></strong></p>
  {#if me.rename}
    <button onclick={() => (open = !open)} aria-expanded={open}>{t('changeName')}</button>
    {#if open}
      <form onsubmit={(e) => (e.preventDefault(), name.trim() && save(name.trim()))}>
        <label for="name">{t('yourName')}</label>
        <input id="name" bind:value={name} maxlength="20" dir="auto" autocomplete="off" aria-describedby="name-help" />
        <p class="quiet" id="name-help">{t('nameHelp')}</p>
        <button class="save">{t('save')}</button>
        <button type="button" onclick={() => save('')}>{t('anotherName')}</button>
      </form>
    {/if}
  {/if}
  <p class="problem" role="alert">{problem ? t(problem) : ''}</p>
</div>

<style>
  .card {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem 1rem;
    margin-block-end: 1rem;
    text-align: start;
  }
  p {
    margin: 0;
    overflow-wrap: anywhere;
  }
  form {
    display: grid;
    gap: 0.5rem;
    width: 100%;
  }
  .save {
    background: var(--acc);
    color: var(--on);
  }
  .problem {
    width: 100%;
  }
  .problem:empty {
    display: none;
  }
</style>
