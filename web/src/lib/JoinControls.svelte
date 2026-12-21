<script lang="ts">
  import { t } from '../i18n';
  import type { Act } from './live';

  // Who can still join: stop it, or give the event a new code.
  let { act, closed }: { act: Act; closed: boolean } = $props();
  let open = $state(false);
  let sure = $state(false);

  async function clear() {
    if (!sure) {
      sure = true;
      return;
    }
    sure = false;
    if ((await act({ do: 'newCode', mode: 'clear' })) === 'ok') open = false;
  }
</script>

{#if closed}<p><strong>{t('joiningStoppedHost')}</strong></p>{/if}
<button aria-expanded={open} onclick={() => ((open = !open), (sure = false))}>{t('joinControls')}</button>
{#if open}
  <div class="sheet">
    <button onclick={() => act({ do: 'joining', mode: closed ? 'open' : 'stop' })}>{t(closed ? 'allowJoining' : 'stopJoining')}</button>
    <p class="quiet">{t('stopJoiningHelp')}</p>
    <button onclick={() => act({ do: 'newCode' })}>{t('newCode')}</button>
    <p class="quiet">{t('newCodeHelp')}</p>
    <button class="danger" onclick={clear}>{t(sure ? 'clearRoomSure' : 'clearRoom')}</button>
    <p class="quiet">{t('clearRoomHelp')}</p>
  </div>
{/if}

<style>
  .sheet {
    display: grid;
    gap: 0.5rem;
    padding: 1rem;
    border-radius: 1rem;
    box-shadow: inset 0 0 0 1px var(--hair);
  }
  p {
    margin: 0;
  }
  .danger {
    color: var(--no);
  }
</style>
