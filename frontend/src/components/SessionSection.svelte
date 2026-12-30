<script>
  import {tick as nextTick} from 'svelte';
  import {t} from '../lib/i18n.svelte.js';
  import {emptyMark, looksInferredSessionLabel, money, number, percent, sessionPeerAccountLabel, time} from '../lib/format.js';
  import {copyText} from '../lib/clipboard.js';
  import {showToast} from '../lib/toast.svelte.js';
  import {app, clearSessionFilter, closeInspector, openDetail, setSessionFilter} from '../lib/app.svelte.js';
  import Duration from './Duration.svelte';
  import KvRow from './KvRow.svelte';
  import SessionId from './SessionId.svelte';
  import StatusPill from './StatusPill.svelte';

  let {session, currentId, accounts} = $props();

  // 汇总覆盖全部保留记录，items 可能只含最近的请求。只有账号确实相同时才合并显示。
  let sharedAccount = $derived.by(() => {
    const first = session?.items[0];
    if (session?.account_count !== 1 || !first?.account || !session.items.every(p => p.account === first.account)) return '';
    return sessionPeerAccountLabel(first, accounts);
  });

  async function copySession(value) {
    const ok = await copyText(value);
    showToast(ok ? 'sessionCopied' : 'sessionCopyFailed');
  }

  function toggleFilter(key, label, inferred) {
    if (app.sessionFilter?.key === key) clearSessionFilter();
    else setSessionFilter({key, label, inferred});
  }

  function openPeer(id) {
    if (!id || id === currentId) return;
    openDetail(id);
    // 切换后原按钮会被重建，焦点留在抽屉内。
    nextTick().then(() => document.getElementById('detail')?.focus({preventScroll: true}));
  }
</script>

{#snippet identity(id, key, inferred, parent)}
  {const filtered = $derived(key && app.sessionFilter?.key === key)}
  {const action = $derived(t(filtered ? 'clearSessionFilter' : parent ? 'filterParentSession' : 'filterSessionInList'))}
  <div class={['session-identity', parent && 'session-parent-line']}>
    <dt>{t(parent ? 'sessionParentLabel' : 'sessionId')}</dt>
    <dd>
      <button type="button" class={['session-copy', parent ? 'session-parent-copy' : 'session-id-copy']}
        aria-label={t(parent ? 'copyParentSessionLabel' : 'copySessionLabel', id)}
        onclick={() => copySession(id)}>
        <SessionId value={id} title={t('copySessionHint', id)} />
        <svg aria-hidden="true"><use href="#copy" /></svg>
      </button>
      {#if key}
        <button type="button" class={['btn-ghost session-filter-btn', !parent && 'session-toggle-btn']}
          title={action} aria-label={action} aria-pressed={filtered}
          onclick={() => toggleFilter(key, id, inferred)}>
          <svg aria-hidden="true"><use href={filtered ? '#close' : '#filter'} /></svg>
          {t(filtered ? 'clearFilterShort' : 'filterSessionShort')}
        </button>
      {/if}
    </dd>
  </div>
{/snippet}

{#if session}
  <section class="detail-section session-section" aria-labelledby="session-title">
    <div class="session-heading">
      <h3 id="session-title" tabindex="-1">{t('sessionSection')}</h3>
      {#if session.inferred}
        <span class="session-inferred-tag">{t('sessionInferred')}</span>
      {/if}
      <span class="session-count">{t('sessionWindowSummary', session.total, session.active)}</span>
    </div>

    <dl class="session-info">
      {@render identity(session.id, session.key, session.inferred, false)}
      {#if session.parent_id}
        {@render identity(session.parent_id, session.parent_key, looksInferredSessionLabel(session.parent_id), true)}
      {/if}
      {#if sharedAccount}
        <KvRow label={t('account')} value={sharedAccount} mono />
      {/if}
    </dl>
    {#if app.sessionFilter && [session.key, session.parent_key].includes(app.sessionFilter.key)}
      <div class="session-applied">
        <span role="status">{t(app.sessionFilter.key === session.key ? 'sessionApplied' : 'parentSessionApplied')}</span>
        <button type="button" class="btn-ghost" onclick={() => closeInspector()}>
          {t('viewList')}<svg aria-hidden="true"><use href="#next" /></svg>
        </button>
      </div>
    {/if}
    {#if session.inferred}
      <p class="timeline-foot">{t('sessionInferredNotice')}</p>
    {/if}

    <dl class="session-stats">
      <KvRow label={t('inputTokens')} value={number(session.input)} mono />
      <KvRow label={t('outputTokens')} value={number(session.output)} mono />
      <KvRow label={t('cacheRead')} value={number(session.cache_read)} mono />
      <KvRow label={t('estimatedCost')} value={money(session.cost)} mono />
    </dl>

    {#if session.account_count > 1}
      <p class="notice warn session-note">{t('sessionMultipleAccounts', session.account_count)}</p>
    {/if}

    <p class="timeline-foot">{session.truncated ? t('sessionTruncatedNote', session.items.length, session.total) : t('sessionWindowNote')}</p>
    <ul class="session-items">
      {#each session.items as p (p.id)}
        {const current = $derived(p.id === currentId)}
        {const model = $derived(p.model || p.requested_model || emptyMark)}
        {const account = $derived(sharedAccount ? '' : sessionPeerAccountLabel(p, accounts))}
        <li>
          <button type="button" class="session-peer" disabled={current}
            aria-current={current ? 'true' : undefined} onclick={() => openPeer(p.id)}>
            {#if !current}<span class="visually-hidden">{t('viewRequest')}</span>{/if}
            <span class="peer-seq mono">#{p.seq}</span>
            <span class="peer-body">
              <span class="peer-top">
                <span class="peer-model mono" title={model}>{model}</span>
                {#if current}<span class="peer-current-tag">{t('sessionCurrent')}</span>{/if}
                <StatusPill item={p} />
              </span>
              {#if account}<span class="peer-account" title={p.account}>{account}</span>{/if}
              <span class="peer-sub">
                <span class="mono">{time(p.started_ms)}</span>
                <span class="peer-duration mono">
                  <span class="visually-hidden">{t('totalDuration')}</span>
                  <Duration active={p.status === 'active'} startedMs={p.started_ms} durationMs={p.duration_ms} />
                </span>
                {#if p.cache_rate != null}<span>{t('hitRate')} <span class="mono">{percent(p.cache_rate)}</span></span>{/if}
                {#if p.cost != null}<span class="peer-cost mono"><span class="visually-hidden">{t('estimatedCost')}</span>{money(p.cost)}</span>{/if}
              </span>
            </span>
            <svg class="peer-open" aria-hidden="true"><use href="#next" /></svg>
          </button>
        </li>
      {/each}
    </ul>
  </section>
{/if}
