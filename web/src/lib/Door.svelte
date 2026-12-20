<script lang="ts">
  import { onMount } from 'svelte';
  import { t, type Text } from '../i18n';
  import Password from './Password.svelte';
  import { send } from './send';

  let { setup, invite = $bindable('') }: { setup: boolean; invite?: string } = $props();

  // The link in the log carries the code after the #.
  // svelte-ignore state_referenced_locally
  const fromLink = setup ? decodeURIComponent(location.hash.slice(1)) : '';
  const creating = $derived(setup || !!invite);
  let code = $state(fromLink);
  let username = $state('');
  let password = $state('');
  let problem = $state<Text>();
  let busy = $state(false);

  // Say at once when an invitation is used up, and offer signing in instead.
  onMount(async () => {
    if (invite) notInvited(await send('/host/invited', { code: invite }));
  });
  function notInvited(got: Text | undefined) {
    if (got !== 'badInvite') return;
    problem = got;
    invite = '';
  }

  async function go(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    busy = true;
    problem = undefined;
    problem = await (setup
      ? send('/host/signup', { code, username, password })
      : invite
        ? send('/host/join', { code: invite, username, password })
        : send('/host/enter', { username, password }));
    notInvited(problem);
    // The account may have been made in another tab; then show the sign-in page.
    if (!problem || problem === 'setupDone') location.replace('/host');
    else busy = false;
  }
</script>

<form onsubmit={go}>
  <p class="quiet">{setup ? t('signUpHelp') : invite ? t('joinHostHelp') : t('signInHelp')}</p>
  {#if setup && !fromLink}
    <label for="code">{t('setupCode')}</label>
    <input id="code" bind:value={code} autocomplete="off" autocapitalize="characters" spellcheck="false" dir="ltr" required aria-describedby="code-help" />
    <p class="quiet" id="code-help">{t('setupCodeHelp')}</p>
  {/if}
  <label for="username">{t('username')}</label>
  <input id="username" name="username" bind:value={username} autocomplete="username" autocapitalize="none" spellcheck="false" maxlength="30" dir="auto" required aria-describedby={creating ? 'username-help' : undefined} />
  {#if creating}<p class="quiet" id="username-help">{t('usernameHelp')}</p>{/if}
  <Password id="password" label={t('password')} help={creating ? t('passwordHelp') : undefined} autocomplete={creating ? 'new-password' : 'current-password'} bind:value={password} />
  <p class="problem" role="alert">{problem ? t(problem) : ''}</p>
  <button class="main" aria-disabled={busy ? 'true' : undefined}>{creating ? t('createAccount') : t('signIn')}</button>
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
