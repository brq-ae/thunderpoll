<script lang="ts">
  import { t } from '../i18n';

  let { here = false }: { here?: boolean } = $props();
</script>

<footer class="quiet">{t('poweredBy')} <a href="https://brq.ae" rel="noopener">Brq.ae</a>{#if !here}<br /><a href="/privacy">{t('privacy')}</a>{/if}</footer>

<style>
  footer {
    padding: 1rem;
    text-align: center;
    font-size: 0.875rem;
  }
  a {
    display: inline-block;
    padding-block: 0.5rem;
  }
</style>
