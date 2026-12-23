<script lang="ts">
  import { other, t } from './i18n';
  import Brand from './lib/Brand.svelte';
  import Credit from './lib/Credit.svelte';

  let { missing = false, stopped = false, busy = false }: { missing?: boolean; stopped?: boolean; busy?: boolean } = $props();
</script>

<div class="page">
  <header>
    <Brand />
    <a href="/?lang={other}" lang={other} hreflang={other}>{t('otherLanguage')}</a>
  </header>
  <main>
    <h1>{t('joinTitle')}</h1>
    <form action="/" method="get">
      <label for="code">{t('joinCode')}</label>
      <input id="code" name="code" inputmode="numeric" autocomplete="off" maxlength="6" dir="ltr" required aria-describedby={missing || stopped || busy ? 'missing' : undefined} />
      {#if missing || stopped || busy}<p class="problem" id="missing" role="alert">{t(busy ? 'tooBusy' : stopped ? 'joiningStopped' : 'missing')}</p>{/if}
      <button class="main">{t('join')}</button>
    </form>
    <a href="/host">{t('runEvent')}</a>
  </main>
  <Credit />
</div>

<style>
  .page {
    min-height: 100dvh;
    display: flex;
    flex-direction: column;
    border-block-start: 0.375rem solid;
    border-image: var(--grad) 1;
  }
  header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0.75rem 1.25rem;
  }
  a {
    display: inline-block;
    padding-block: 0.625rem;
    font-weight: 600;
  }
  main {
    flex: 1;
    display: grid;
    place-content: center;
    justify-items: center;
    gap: 0.75rem;
    padding: 1.5rem 1.25rem;
    text-align: center;
  }
  h1 {
    margin: 0;
    font-size: clamp(2rem, 9vw, 3.5rem);
    line-height: 1.1;
  }
  form {
    display: grid;
    gap: 0.75rem;
    width: min(22rem, 100vw - 2.5rem);
    margin-block: 1rem 0.5rem;
  }
  label {
    font-weight: 600;
  }
  p {
    margin: 0;
  }
  form input:not([type='checkbox']) {
    min-height: 4.25rem;
    border-width: 2px;
    border-radius: 1rem;
    text-align: center;
    font-size: 2rem;
    font-weight: 700;
    letter-spacing: 0.2em;
  }
</style>
