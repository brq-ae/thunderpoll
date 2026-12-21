<script lang="ts">
  import { onMount } from 'svelte';
  import { t, known, type Text } from '../i18n';
  import Password from './Password.svelte';
  import { send } from './send';

  // A host choosing a new password with the link the admin gave them.
  let { code }: { code: string } = $props();
  let username = $state('');
  let password = $state('');
  let problem = $state<Text>();
  let busy = $state(false);

  onMount(async () => {
    try {
      const res = await fetch('/host/resetting', { method: 'POST', body: new URLSearchParams({ code }), signal: AbortSignal.timeout(15_000) });
      if (res.ok) username = (await res.json()).username;
      else {
        const said = await res.text();
        problem = known(said) ? said : 'noConnection';
      }
    } catch {
      problem = 'noConnection';
    }
  });

  async function go(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    busy = true;
    problem = await send('/host/reset', { code, password });
    if (!problem) location.replace('/host');
    else busy = false;
  }
</script>

<form onsubmit={go}>
  <p class="quiet">{t('resetHelp')}</p>
  {#if username}<p>{t('username')}: <strong dir="auto">{username}</strong></p>{/if}
  <input type="text" name="username" value={username} autocomplete="username" hidden />
  <Password id="password" label={t('newPassword')} help={t('passwordHelp')} autocomplete="new-password" bind:value={password} />
  <p class="problem" role="alert">{problem ? t(problem) : ''}</p>
  <button class="main" aria-disabled={busy || !username ? 'true' : undefined}>{t('saveNewPassword')}</button>
</form>

<style>
  form {
    display: grid;
    gap: 0.5rem;
    margin-block: 1rem;
  }
  p {
    margin: 0 0 0.5rem;
  }
</style>
