<script lang="ts">
  import { t, type Text } from '../i18n';
  import Password from './Password.svelte';
  import { send } from './send';

  let { setup }: { setup: boolean } = $props();

  // The link in the log carries the code after the #.
  const fromLink = decodeURIComponent(location.hash.slice(1));
  let code = $state(fromLink);
  let username = $state('');
  let password = $state('');
  let problem = $state<Text>();
  let busy = $state(false);

  async function go(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    busy = true;
    problem = undefined;
    problem = await send(setup ? '/host/signup' : '/host/enter', setup ? { code, username, password } : { username, password });
    // The account may have been made in another tab; then show the sign-in page.
    if (!problem || problem === 'setupDone') location.replace('/host');
    else busy = false;
  }
</script>

<form onsubmit={go}>
  <p class="quiet">{setup ? t('signUpHelp') : t('signInHelp')}</p>
  {#if setup && !fromLink}
    <label for="code">{t('setupCode')}</label>
    <input id="code" bind:value={code} autocomplete="off" autocapitalize="characters" spellcheck="false" dir="ltr" required aria-describedby="code-help" />
    <p class="quiet" id="code-help">{t('setupCodeHelp')}</p>
  {/if}
  <label for="username">{t('username')}</label>
  <input id="username" name="username" bind:value={username} autocomplete="username" autocapitalize="none" spellcheck="false" maxlength="30" dir="auto" required aria-describedby={setup ? 'username-help' : undefined} />
  {#if setup}<p class="quiet" id="username-help">{t('usernameHelp')}</p>{/if}
  <Password id="password" label={t('password')} help={setup ? t('passwordHelp') : undefined} autocomplete={setup ? 'new-password' : 'current-password'} bind:value={password} />
  <p class="problem" role="alert">{problem ? t(problem) : ''}</p>
  <button class="main" aria-disabled={busy ? 'true' : undefined}>{setup ? t('createAccount') : t('signIn')}</button>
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
