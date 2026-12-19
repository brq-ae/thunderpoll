<script lang="ts">
  import { other, t } from './i18n';
</script>

<div class="page">
  <header><a href="/?lang={other}" lang={other} hreflang={other}>{t('otherLanguage')}</a></header>
  <main>
    <h1>Thunderpoll</h1>
    <p class="tagline">{t('tagline')}</p>
    <p>{t('running')} {t('soon')}</p>
  </main>
  <footer>{t('poweredBy')} <a href="https://brq.ae" rel="noopener">Brq.ae</a></footer>
</div>

<style>
  .page {
    min-height: 100dvh;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    gap: 2rem;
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
    text-align: center;
  }
  h1 {
    margin: 0;
    font-size: clamp(2.25rem, 10vw, 4rem);
    line-height: 1.1;
  }
  .tagline {
    font-size: 1.25rem;
  }
  footer {
    text-align: center;
    color: var(--dim);
  }
</style>
