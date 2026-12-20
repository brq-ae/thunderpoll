<script lang="ts">
  import { t, type Text } from '../i18n';
  import Password from './Password.svelte';
  import { send } from './send';

  let { username }: { username: string } = $props();
  let old = $state('');
  let password = $state('');
  let problem = $state<Text>();
  let done = $state(false);

  async function change(e: SubmitEvent) {
    e.preventDefault();
    done = false;
    problem = await send('/host/password', { old, password });
    if (problem) return;
    done = true;
    old = password = '';
  }

  async function leave() {
    problem = await send('/host/leave', {});
    if (!problem) location.replace('/host');
  }
</script>

<details>
  <summary>{t('account')}: <span dir="auto">{username}</span></summary>
  <form onsubmit={change}>
    <input type="text" autocomplete="username" value={username} hidden />
    <Password id="old" label={t('currentPassword')} autocomplete="current-password" bind:value={old} />
    <Password id="new-password" label={t('newPassword')} help={t('passwordHelp')} autocomplete="new-password" bind:value={password} />
    <button>{t('changePassword')}</button>
  </form>
  <p class="problem" role="alert">{problem ? t(problem) : ''}</p>
  <p role="status">{done ? `✓ ${t('passwordChanged')}` : ''}</p>
  <button onclick={leave}>{t('signOut')}</button>
</details>

<style>
  summary {
    padding-block: 0.625rem;
    font-weight: 600;
    cursor: pointer;
  }
  form {
    display: grid;
    gap: 0.5rem;
    margin-block: 0.5rem 1rem;
  }
  p {
    margin: 0;
  }
  details > button {
    width: 100%;
    margin-block-start: 0.75rem;
  }
</style>
