<script lang="ts">
  import { other, t } from './i18n';
  import Credit from './lib/Credit.svelte';

  let { missing = false }: { missing?: boolean } = $props();
</script>

<div class="page">
  <header><a href="/?lang={other}" lang={other} hreflang={other}>{t('otherLanguage')}</a></header>
  <main>
    <h1>Thunderpoll</h1>
    <p class="tagline">{t('tagline')}</p>
    <form action="/" method="get">
      <label for="code">{t('joinCode')}</label>
      <input id="code" name="code" inputmode="numeric" autocomplete="off" maxlength="6" dir="ltr" required aria-describedby={missing ? 'missing' : undefined} />
      {#if missing}<p class="problem" id="missing" role="alert">{t('missing')}</p>{/if}
      <button class="main">{t('join')}</button>
    </form>
    <p><a href="/host">{t('runEvent')}</a></p>
  </main>
  <Credit />
</div>

<style>
  .page {
    min-height: 100dvh;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    gap: 1.5rem;
    padding: 1rem 1.5rem;
    border-block-start: 0.375rem solid;
    border-image: var(--grad) 1;
  }
  header {
    text-align: end;
  }
  a {
    display: inline-block;
    padding-block: 0.625rem;
  }
  main {
    width: 100%;
    max-width: 24rem;
    margin: 0 auto;
    text-align: center;
  }
  h1 {
    margin: 0;
    font-size: clamp(2.25rem, 10vw, 3.5rem);
    line-height: 1.1;
  }
  .tagline {
    font-size: 1.25rem;
  }
  form {
    display: grid;
    gap: 0.75rem;
    margin-block: 2rem 1rem;
  }
  form p {
    margin: 0;
  }
  input {
    text-align: center;
    font-size: 1.5rem;
    letter-spacing: 0.2em;
  }
</style>
