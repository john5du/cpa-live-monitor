<script>
  import {duration, language, statusText, t} from '../lib/i18n.svelte.js';
  import {authTypes, emptyMark, money, number, percent, speed, time, tokenSpeed, accountName, hitTone, lookup} from '../lib/format.js';
  import StatusPill from './StatusPill.svelte';
  import EffortBadge from './EffortBadge.svelte';
  import FastBadge from './FastBadge.svelte';
  import ModelIcon from './ModelIcon.svelte';
  import ModelCopy from './ModelCopy.svelte';
  import SvgBar from './SvgBar.svelte';
  import Duration from './Duration.svelte';

  let {item, accounts, hosts, selected, onopen} = $props();

  let m = $derived(item.metrics);
  let eff = $derived(m?.effort || item.effort);
  let isActive = $derived(item.status === 'active');
  let rowClass = $derived([
    isActive && 'live',
    item.status === 'failed' && 'is-failed',
    item.status === 'rejected' && 'is-rejected',
    item.arriving && 'arriving',
    item.justEnded && 'just-ended'
  ]);
  let rewritten = $derived(item.model && item.model !== item.requested_model ? `→ ${item.model}` : '');
  let modelTitle = $derived([item.requested_model, eff ? t('effortHint', eff) : '', rewritten].filter(Boolean).join(' '));

  let accountInfo = $derived(lookup(accounts, item.account));
  let provider = $derived(item.provider || accountInfo?.provider);
  let authType = $derived(authTypes[m?.auth_type || accountInfo?.auth_type]);
  let accountMain = $derived([provider, authType].filter(Boolean).join(' · '));
  let accountLabel = $derived(accountName(accountInfo) || item.account);
  let accountTitle = $derived([...new Set([accountMain, accountLabel, accountInfo?.note, accountInfo?.label, item.account].filter(Boolean))].join('\n'));

  let ip = $derived(item.client_ip);
  let host = $derived(ip ? lookup(hosts, ip) : undefined);
  let ipTitle = $derived(ip ? [ip, host].filter(Boolean).join('\n') : '');

  let ttft = $derived(m?.ttft_ms);
  let latencyTitle = $derived(ttft != null
    ? `${t('totalDuration')} ${duration(item.duration_ms)} / TTFT ${duration(ttft)}`
    : `${t('totalDuration')} ${duration(item.duration_ms)}`);

  let speedText = $derived(speed(tokenSpeed(m?.output, m?.latency_ms, m?.ttft_ms)));
  let speedTitle = $derived(speedText === emptyMark ? '' : t('speedTitle', speedText));
  let usageTitle = $derived(m ? t('usageTitle', m) : '');
  let costText = $derived(money(m?.cost_usd?.total));

  function rowKeydown(event) {
    if (event.target !== event.currentTarget) return;
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      onopen(item.id, event.currentTarget);
    }
  }
</script>

<tr class={rowClass} tabindex="0" aria-selected={selected ? 'true' : 'false'} onclick={event => onopen(item.id, event.currentTarget)} onkeydown={rowKeydown}>
  <td title={new Date(item.started_ms).toLocaleString(language.code)}>{time(item.started_ms)}</td>
  <td title={modelTitle}>
    <div class="model-head">
      {#if item.requested_model}
        <span class="model-name"><ModelIcon model={item.requested_model} {provider} /><ModelCopy model={item.requested_model} /></span>
      {:else}<span class="empty-val">{emptyMark}</span>{/if}
      {#if eff}<EffortBadge level={eff} />{/if}
      <FastBadge {item} />
    </div>
    {#if rewritten}<span class="sub mono">{rewritten}</span>{/if}
  </td>
  <td title={accountTitle}>
    {#if accountMain}<strong>{accountMain}</strong>{:else}<span class="empty-val">{emptyMark}</span>{/if}
    {#if accountLabel}<span class="sub mono account-sub">{accountLabel}</span>{/if}
  </td>
  <td title={ip ? ipTitle : ''}>
    {#if !ip}<span class="empty-val">{emptyMark}</span>{:else}<span class="mono ip-val">{ip}</span>{#if host}<span class="sub mono ip-host">{host}</span>{/if}{/if}
  </td>
  <td><StatusPill item={item} /></td>
  <td title={isActive ? statusText('active') : latencyTitle}>
    <div class="cell-latency">
      <span class={['dur-val', !isActive && duration(item.duration_ms) === emptyMark && 'empty-val']} data-started={isActive ? item.started_ms : undefined}><Duration active={isActive} startedMs={item.started_ms} durationMs={item.duration_ms} /></span>
      {#if ttft != null}<span class="ttft-sub">TTFT {duration(ttft)}</span>{/if}
    </div>
  </td>
  <td title={usageTitle}>
    {#if !m}
      <span class="empty-val no-usage" data-label={t('tokensCache')}>{emptyMark}</span>
    {:else}
      <div class="cell-tokens">
        <div class="tok-io"><span class="tok-tag">{t('inputShort')}</span><span class={['tok-in mono', number(m.input) === emptyMark && 'empty-val']}>{number(m.input)}</span><span class="tok-sep">/</span><span class="tok-tag">{t('outputShort')}</span><span class={['tok-out mono', number(m.output) === emptyMark && 'empty-val']}>{number(m.output)}</span></div>
        <div class="tok-cache">
          <span class="tok-cache-read mono">{m.cache_read != null ? `${t('cache')} ${number(m.cache_read)}` : (m.cache_rate == null ? t('cache') : `${t('cache')} ${emptyMark}`)}</span>
          <span class={['cache-rate mono', percent(m.cache_rate) === emptyMark && 'empty-val']} data-hit={m.cache_rate == null ? undefined : hitTone(m.cache_rate)}>{percent(m.cache_rate)}</span>
          {#if m.cache_rate != null}
            <SvgBar segments={[{value: m.cache_rate, cls: `seg-cache-${hitTone(m.cache_rate)}`}]} total={1} css="mini-bar" viewWidth={28} viewHeight={4} />
          {/if}
        </div>
      </div>
    {/if}
  </td>
  <td data-label={t('speed')} title={speedTitle}><span class={['tok-speed mono', speedText === emptyMark && 'empty-val']}>{speedText}</span></td>
  <td data-label={t('estimatedCost')}><span class={['cost-val mono', costText === emptyMark && 'empty-val']}>{costText}</span></td>
  <td><button class="row-open" type="button" tabindex="-1" aria-label={t('viewRequest')}><svg aria-hidden="true"><use href="#next"/></svg></button></td>
</tr>
