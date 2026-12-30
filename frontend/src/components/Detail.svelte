<script>
  import {accountStateText, duration, language, statusText, t} from '../lib/i18n.svelte.js';
  import {accountName, authTypes, emptyMark, hitTone, lookup, money, number, offsetLabel, percent, speed, time, tokenSpeed} from '../lib/format.js';
  import StatusPill from './StatusPill.svelte';
  import EffortBadge from './EffortBadge.svelte';
  import FastBadge from './FastBadge.svelte';
  import SvgBar from './SvgBar.svelte';
  import Duration from './Duration.svelte';
  import KvRow from './KvRow.svelte';
  import ModelIcon from './ModelIcon.svelte';
  import SessionSection from './SessionSection.svelte';

  let {detail, accounts, hosts, loading} = $props();
  let d = $derived(detail);
  let m = $derived(d.metrics);
  let cost = $derived(m?.cost_usd);
  let eff = $derived(m?.effort || d.effort);
  let info = $derived(lookup(accounts, d.account));
  let name = $derived(accountName(info));
  let authType = $derived(authTypes[m?.auth_type || info?.auth_type]);
  let hostName = $derived(d.client_ip ? lookup(hosts, d.client_ip) : '');

  const tierName = tier => tier === 'priority' ? 'Fast (priority)' : tier;

  function jumpToSession() {
    const title = document.getElementById('session-title');
    title?.focus({preventScroll: true});
    title?.scrollIntoView({block: 'start'});
  }

  let routeRows = $derived.by(() => {
    const rows = [];
    const add = (label, value, mono = false) => rows.push({label, value, mono});
    add(t('actualModel'), d.model, true);
    if ([d.service_tier, m?.effective_service_tier, m?.response_service_tier].includes('priority')) {
      add(t('clientTier'), tierName(d.service_tier), true);
      add(t('forwardedTier'), tierName(m?.effective_service_tier), true);
      if (m?.response_service_tier) add(t('responseTier'), tierName(m.response_service_tier), true);
    }
    add(t('protocol'), d.protocol, true);
    add(t('provider'), d.provider || info?.provider);
    add(t('account'), name || d.account, true);
    if (info?.note && info.note !== name) add(t('note'), info.note);
    if (info?.label && info.label !== name && info.label !== info.note) add(t('label'), info.label);
    if (name) add(t('accountIndex'), d.account, true);
    if (authType) add(t('authType'), authType);
    if (info?.status) add(t('currentStatus'), accountStateText(info.status));
    if (info?.priority != null) add(t('priority'), info.priority, true);
    add(t('clientIP'), d.client_ip, true);
    if (hostName) add(t('hostname'), hostName, true);
    add(t('effort'), eff, true);
    add(t('transferMode'), t(d.stream ? 'streaming' : 'nonStreaming'));
    return rows;
  });

  let ratio = $derived.by(() => {
    // 请求总耗时可能包含重试等额外开销，使用同一次尝试的用量数据。
    if (!(m?.ttft_ms > 0 && m.latency_ms > m.ttft_ms)) return null;
    const share = m.ttft_ms / m.latency_ms;
    return {genMs: m.latency_ms - m.ttft_ms, ttftPct: percent(share), genPct: percent(1 - share)};
  });

  let speedText = $derived(speed(tokenSpeed(m?.output, m?.latency_ms, m?.ttft_ms)));

  let events = $derived.by(() => {
    const list = [{at: d.started_ms, title: t('requestStarted'), note: new Date(d.started_ms).toLocaleDateString(language.code), cls: 'ev-start', chips: null}];
    (d.attempts || []).forEach((a, i) => {
      const account = [accountName(lookup(accounts, a.account)), a.account].filter(Boolean).join(' / ');
      list.push({
        at: a.selected_ms,
        title: t('selection', i + 1),
        note: `${a.model || emptyMark} / ${account || emptyMark}`,
        cls: 'ev-select',
        chips: null
      });
      const u = a.usage;
      if (!u) return;
      const chips = [
        {label: t('attemptDuration'), val: duration(u.latency_ms)},
        {label: 'TTFT', val: duration(u.ttft_ms)},
        {label: t('input'), val: number(u.input)},
        {label: t('output'), val: number(u.output)},
        {label: t('cacheRead'), val: number(u.cache_read)}
      ];
      if (u.cache_rate != null) chips.push({label: t('cacheRate'), val: percent(u.cache_rate)});
      const rate = tokenSpeed(u.output, u.latency_ms, u.ttft_ms);
      if (rate != null) chips.push({label: t('speed'), val: speed(rate)});
      if (u.cost_usd) chips.push({label: t('estimatedCost'), val: money(u.cost_usd.total)});
      if (u.effort) chips.push({label: t('effort'), val: u.effort});
      if (d.attempts.length > 1 && u.effective_service_tier) chips.push({label: t('forwardedTier'), val: tierName(u.effective_service_tier)});
      list.push({
        at: a.reported_ms,
        title: t('usageEvent', i + 1, u.failed),
        note: `${a.provider || emptyMark} / ${a.served_model || a.model || emptyMark}`,
        cls: u.failed ? 'ev-fail' : 'ev-usage',
        chips
      });
    });
    if (d.completed_ms != null) {
      list.push({
        at: d.completed_ms,
        title: t('requestEnded', statusText(d.status)),
        note: null,
        cls: `ev-end-${d.status || 'unknown'}`,
        chips: null
      });
    }
    return list.sort((a, b) => a.at - b.at);
  });

  let ruler = $derived.by(() => {
    const timed = events.filter(ev => ev.at != null);
    if (timed.length < 2 || d.started_ms == null) return null;
    const start = d.started_ms;
    const end = Math.max(...timed.map(ev => ev.at));
    const span = end - start;
    if (!(span > 0)) return null;
    const ticks = timed.map((ev, idx) => ({
      x: (4 + ((ev.at - start) / span) * 292).toFixed(1),
      cls: ev.cls,
      tall: ev.cls === 'ev-start' || ev.cls.startsWith('ev-end-') || ev.cls === 'ev-fail' || ev.cls === 'ev-usage',
      key: `${ev.cls}-${ev.at}-${idx}`
    }));
    return {ticks, midLabel: offsetLabel(Math.round(span / 2)), spanLabel: offsetLabel(span)};
  });

  let cacheText = $derived(percent(m?.cache_rate));
  let ttftText = $derived(duration(m?.ttft_ms));
  let costText = $derived(money(cost?.total));
  let totalText = $derived(duration(d.duration_ms));
  let modelHeading = $derived(d.requested_model || emptyMark);
</script>

<div class="detail-hero">
  <div class="summary">
    <StatusPill item={d} codePrefix="HTTP " />
    <span class="detail-time mono">{time(d.started_ms)}</span>
    {#if d.session && !loading}
      <button type="button" class="btn-ghost session-jump" onclick={jumpToSession} aria-controls="session-title">
        {t('sessionJump')}<svg aria-hidden="true"><use href="#chevron-down" /></svg>
      </button>
    {/if}
  </div>
  <div class="detail-model">
    <div class="detail-model-title">
      {#if d.requested_model}<ModelIcon model={d.requested_model} provider={d.provider || info?.provider} />{/if}
      <h2 class="mono detail-model-name">{modelHeading}</h2>
    </div>
    {#if eff}<EffortBadge level={eff} />{/if}
    <FastBadge item={d} />
  </div>
  {#if d.model && d.model !== d.requested_model}
    <p class="detail-rewrite mono">{`→ ${d.model}`}</p>
  {/if}
  <div class="kpi-strip">
    <div class={['kpi-card', d.status === 'active' && 'is-live']}>
      <span class="kpi-label">{t('totalDuration')}</span>
      <span class={['kpi-value', d.status !== 'active' && totalText === emptyMark && 'empty-val']} data-started={d.status === 'active' ? d.started_ms : undefined}><Duration active={d.status === 'active'} startedMs={d.started_ms} durationMs={d.duration_ms} /></span>
    </div>
    <div class="kpi-card">
      <span class="kpi-label">{t('ttft')}</span>
      <span class={['kpi-value', ttftText === emptyMark && 'empty-val']}>{ttftText}</span>
    </div>
    <div class="kpi-card">
      <span class="kpi-label">{t('speed')}</span>
      <span class={['kpi-value', speedText === emptyMark && 'empty-val']} title={t('speedHint')}>{speedText}</span>
    </div>
    <div class="kpi-card">
      <span class="kpi-label">{t('estimatedCost')}</span>
      <span class={['kpi-value', costText === emptyMark && 'empty-val']}>{costText}</span>
    </div>
  </div>
  {#if ratio}
    <div class="ratio-wrap">
      <SvgBar segments={[{value: m.ttft_ms, cls: 'seg-ttft'}, {value: ratio.genMs, cls: 'seg-gen'}]} total={m.latency_ms} />
      <div class="ratio-legend">
        <span>{t('attemptDuration')} {duration(m.latency_ms)}</span>
        <span class="legend-item"><i class="dot dot-ttft"></i>{t('firstToken')} {ratio.ttftPct}</span>
        <span class="legend-item"><i class="dot dot-gen"></i>{t('generation')} {ratio.genPct}</span>
      </div>
    </div>
  {/if}
</div>

<section class="detail-section">
  <h3>{t('routing')}</h3>
  <div class="detail-group">
    <dl class="kv-list">
      {#each routeRows as row}
        <KvRow label={row.label} value={row.value} mono={row.mono} />
      {/each}
    </dl>
  </div>
</section>

<section class="detail-section">
  <h3>{t('usageCache')}</h3>
  {#if m}
    <div class="detail-group">
      <dl class="metrics-grid">
        <KvRow label={t('inputTokens')} value={number(m.input)} mono />
        <KvRow label={t('outputTokens')} value={number(m.output)} mono />
        <KvRow label={t('cacheRead')} value={number(m.cache_read)} mono />
        <KvRow label={t('cacheWrite')} value={number(m.cache_write)} mono />
        <KvRow label={t('reasoningTokens')} value={number(m.reasoning)} mono />
        <div>
          <dt>{t('hitRate')}</dt>
          <dd class={cacheText === emptyMark ? 'empty-val' : undefined} data-hit={m.cache_rate == null ? undefined : hitTone(m.cache_rate)}>{cacheText}</dd>
        </div>
      </dl>
    </div>
    {#if m.inferred}<p class="notice">{t('inferred')}</p>{/if}
  {:else}
    <p class="notice">{t('noUsage')}</p>
  {/if}
  {#if d.incomplete}<p class="notice warn">{t('incomplete')}</p>{/if}
</section>

{#if m}
  <section class="detail-section">
    <h3 class="cost-head">{t('estimatedCost')} <span class={cost ? 'mono' : 'empty-val'}>{costText}</span></h3>
    {#if cost}
      <div class="detail-group">
        {#if cost.total > 0}
          <div class="cost-bar-box">
            <SvgBar segments={[
              {value: cost.input, cls: 'seg-input'},
              {value: cost.cache_read, cls: 'seg-read'},
              {value: cost.cache_write, cls: 'seg-write'},
              {value: cost.output, cls: 'seg-output'}
            ]} total={cost.total} />
          </div>
        {/if}
        <dl class="cost-list">
          <KvRow label={t('uncachedInput')} value={money(cost.input)} mono dot="dot-input" />
          <KvRow label={t('cacheRead')} value={money(cost.cache_read)} mono dot="dot-read" />
          <KvRow label={t('cacheWrite')} value={money(cost.cache_write)} mono dot="dot-write" />
          <KvRow label={t('output')} value={money(cost.output)} mono dot="dot-output" />
        </dl>
      </div>
      {#if !loading}<p class="timeline-foot">{t('costNote', cost, d.attempts?.length > 1)}</p>{/if}
    {:else}
      <p class="timeline-foot">{t('noPrice')}</p>
    {/if}
  </section>
{/if}

{#if loading}
  <p class="notice" role="status">{t('loadingTimeline')}</p>
{:else}
  <section class="detail-section">
    <h3>{t('timeline')}</h3>
    {#if ruler}
      <div class="attempt-ruler">
        <svg class="attempt-ruler-svg" viewBox="0 0 300 24" preserveAspectRatio="none" aria-hidden="true">
          <line x1="4" y1="12" x2="296" y2="12" class="ruler-axis" />
          <line x1="4" y1="6" x2="4" y2="18" class="ruler-axis" />
          <line x1="150" y1="8" x2="150" y2="16" class="ruler-axis" />
          <line x1="296" y1="6" x2="296" y2="18" class="ruler-axis" />
          {#each ruler.ticks as tick (tick.key)}
            <line x1={tick.x} y1={tick.tall ? 3 : 6} x2={tick.x} y2={tick.tall ? 21 : 18} class={`ruler-tick ${tick.cls}`} />
          {/each}
        </svg>
        <div class="attempt-ruler-scale mono">
          <span>0 ms</span>
          <span>{ruler.midLabel}</span>
          <span>{ruler.spanLabel}</span>
        </div>
      </div>
    {/if}
    <div class="detail-group timeline-box">
      <ol class="timeline">
        {#each events as ev}
          <li class={ev.cls}>
            <div class="ev-head">
              <time>{time(ev.at)}</time>
              <strong>{ev.title}</strong>
              {#if ev.cls !== 'ev-start' && ev.at != null && d.started_ms != null && ev.at >= d.started_ms}
                <span class="ev-offset">{offsetLabel(ev.at - d.started_ms)}</span>
              {/if}
            </div>
            {#if ev.note}<p class="ev-note">{ev.note}</p>{/if}
            {#if ev.chips}
              <div class="ev-meta">
                {#each ev.chips as chip}<span class="ev-chip"><span class="ev-chip-label">{chip.label}</span> <span class="ev-chip-val">{chip.val}</span></span>{/each}
              </div>
            {/if}
          </li>
        {/each}
      </ol>
    </div>
    <p class="timeline-foot">{t('selectionNote')}</p>
  </section>
  <SessionSection session={d.session} currentId={d.id} {accounts} />
{/if}
