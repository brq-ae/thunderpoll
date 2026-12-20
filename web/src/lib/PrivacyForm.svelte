<script module lang="ts">
  export type PrivacyInfo = { name: string; contact: string; cloudflare: boolean };
</script>

<script lang="ts">
  import { t, type Text } from '../i18n';
  import { send } from './send';

  let { first }: { first: PrivacyInfo } = $props();
  // svelte-ignore state_referenced_locally
  let { name, contact, cloudflare } = $state(first);
  // svelte-ignore state_referenced_locally
  let missing = $state(!first.name || !first.contact);
  let problem = $state<Text>();
  let done = $state(false);

  async function save(e: SubmitEvent) {
    e.preventDefault();
    done = false;
    problem = await send('/host/privacy', { name, contact, cloudflare: String(cloudflare) });
    if (problem) return;
    done = true;
    missing = !name.trim() || !contact.trim();
  }
</script>

<details>
  <summary>{t('privacyNotice')}{#if missing}: <span class="problem">{t('notFilledIn')}</span>{/if}</summary>
  <form onsubmit={save}>
    <p class="quiet">{t('privacyHelp')} <a href="/privacy">{t('privacySee')}</a></p>
    <label for="runs">{t('whoRuns')}</label>
    <input id="runs" bind:value={name} maxlength="100" dir="auto" autocomplete="off" />
    <label for="contact">{t('contact')}</label>
    <input id="contact" bind:value={contact} maxlength="100" dir="auto" autocomplete="off" autocapitalize="none" spellcheck="false" />
    <label class="tick"><input type="checkbox" bind:checked={cloudflare} /> {t('usesCloudflare')}</label>
    <button>{t('save')}</button>
  </form>
  <p class="problem" role="alert">{problem ? t(problem) : ''}</p>
  <p role="status">{done ? `✓ ${t('savedNow')}` : ''}</p>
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
    margin-block: 0.5rem 0;
  }
  p {
    margin: 0;
  }
  .tick {
    display: flex;
    align-items: center;
    gap: 0.625rem;
    min-height: 2.75rem;
  }
  .tick input {
    width: 1.375rem;
    height: 1.375rem;
    accent-color: var(--acc);
  }
</style>
