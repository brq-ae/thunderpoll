<script module lang="ts">
  export type HostList = { people: { id: number; username: string; admin: boolean; joined: number }[]; invites: { id: number; until: number }[]; link?: string };
</script>

<script lang="ts">
  import { day, t, type Text } from '../i18n';
  import { toast } from './toast.svelte';

  let { first }: { first: HostList } = $props();

  // svelte-ignore state_referenced_locally
  let list = $state.raw(first);
  let link = $state('');
  let sure = $state(0);
  let busy = $state(false);
  let problem = $state<Text | ''>('');

  async function call(path: string) {
    if (busy) return false;
    busy = true;
    problem = '';
    try {
      const res = await fetch(`/host/hosts/${path}`, { method: 'POST', signal: AbortSignal.timeout(12_000) });
      if (res.status === 401) location.reload();
      if (!res.ok) throw new Error();
      list = await res.json();
      return true;
    } catch {
      problem = 'noConnection';
      return false;
    } finally {
      busy = false;
    }
  }

  let resetFor = $state('');
  async function invite() {
    if (await call('invite')) ((link = list.link ?? ''), (resetFor = ''));
  }

  async function reset(p: { id: number; username: string }) {
    if (await call(`${p.id}/reset`)) ((link = list.link ?? ''), (resetFor = p.username));
  }

  async function cancel(id: number) {
    // The link on screen may be the one that just stopped working.
    if (await call(`invites/${id}/cancel`)) link = '';
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(link);
      toast.show(t('copied'));
    } catch {
      document.querySelector<HTMLInputElement>('#invite')?.select();
    }
  }

  async function remove(id: number) {
    if (sure !== id) {
      sure = id;
      return;
    }
    sure = 0;
    if (await call(`${id}/remove`)) toast.show(t('hostRemoved'));
  }
</script>

<details>
  <summary>{t('hosts')}: {list.people.length}</summary>
  <p class="quiet">{t('hostsHelp')}</p>
  <ul>
    {#each list.people as p (p.id)}
      <li>
        <div class="what"><strong dir="auto">{p.username}</strong><span class="quiet">{p.admin ? t('you') : `${t('joined')}: ${day(p.joined)}`}</span></div>
        {#if !p.admin}
          <button onclick={() => reset(p)} aria-label="{t('resetLink')}: {p.username}">{t('resetLink')}</button>
          <button class="danger" onclick={() => remove(p.id)} aria-label="{t(sure === p.id ? 'removeSure' : 'removeHost')}: {p.username}">{t(sure === p.id ? 'removeSure' : 'removeHost')}</button>
          {#if sure === p.id}<p class="problem" role="alert">{t('removeHelp')}</p>{/if}
        {/if}
      </li>
    {/each}
    {#each list.invites as i (i.id)}
      <li>
        <div class="what"><strong>{t('invitation')}</strong><span class="quiet">{t('worksUntil')}: {day(i.until)}</span></div>
        <button onclick={() => cancel(i.id)}>{t('cancelInvite')}</button>
      </li>
    {/each}
  </ul>
  {#if link}
    <div class="link">
      <label for="invite">{resetFor ? `${t('resetFor')}: ${resetFor}` : t('sendThis')}</label>
      <input id="invite" value={link} readonly dir="ltr" onfocus={(e) => e.currentTarget.select()} aria-describedby="invite-help" />
      <button class="copy" onclick={copy}>{t('copyInvite')}</button>
      <p class="quiet" id="invite-help">{t(resetFor ? 'resetLinkHelp' : 'inviteHelp')}</p>
    </div>
  {/if}
  <button class="invite" onclick={invite}>+ {t(link ? 'inviteAnother' : 'inviteHost')}</button>
  <p class="problem" role="alert">{problem ? t(problem) : ''}</p>
</details>

<style>
  summary {
    padding-block: 0.625rem;
    font-weight: 600;
    cursor: pointer;
  }
  p {
    margin: 0;
  }
  ul {
    margin: 0.75rem 0;
    padding: 0;
    list-style: none;
    border-radius: 1.25rem;
    background: var(--card);
    box-shadow: inset 0 0 0 1px var(--hair);
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem 0.75rem;
    padding: 0.875rem 1rem;
  }
  li + li {
    border-block-start: 1px solid var(--hair);
  }
  li .problem {
    flex-basis: 100%;
  }
  .what {
    flex: 1 1 10rem;
    min-width: 0;
  }
  .what > * {
    display: block;
    overflow-wrap: anywhere;
  }
  .what span {
    font-size: 0.875rem;
  }
  .danger {
    color: var(--no);
  }
  .link {
    display: grid;
    gap: 0.5rem;
    margin-block-end: 0.75rem;
  }
  .copy {
    background: var(--acc);
    color: var(--on);
  }
  .invite {
    width: 100%;
  }
</style>
