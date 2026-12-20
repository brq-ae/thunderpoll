<script lang="ts">
  import type { HTMLInputAttributes } from 'svelte/elements';
  import { t } from '../i18n';

  type Props = { id: string; label: string; help?: string; autocomplete: HTMLInputAttributes['autocomplete']; value: string };
  let { id, label, help, autocomplete, value = $bindable() }: Props = $props();
  let visible = $state(false);
</script>

<label for={id}>{label}</label>
<div>
  <input {id} name={id} type={visible ? 'text' : 'password'} bind:value {autocomplete} autocapitalize="none" spellcheck="false" maxlength="200" dir="auto" required aria-describedby={help ? `${id}-help` : undefined} />
  <button type="button" aria-label={visible ? t('hidePassword') : t('showPassword')} onclick={() => (visible = !visible)}>{visible ? t('hide') : t('show')}</button>
</div>
{#if help}<p class="quiet" id="{id}-help">{help}</p>{/if}

<style>
  div {
    display: flex;
    gap: 0.5rem;
  }
  button {
    flex: none;
  }
  p {
    margin: 0;
  }
</style>
