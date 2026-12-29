<script>
  import {accountName, accountStates, authTypes, duration, emptyMark, hitTone, lookup, money, number, offsetLabel, percent, speed, statuses, time, tokenSpeed} from '../lib/format.js';
  import StatusPill from './StatusPill.svelte';
  import EffortBadge from './EffortBadge.svelte';
  import FastBadge from './FastBadge.svelte';
  import SvgBar from './SvgBar.svelte';
  import Duration from './Duration.svelte';
  import KvRow from './KvRow.svelte';
  import ModelIcon from './ModelIcon.svelte';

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

  let routeRows = $derived.by(() => {
    const rows = [];
    const add = (label, value, mono = false) => rows.push({label, value, mono});
    add('实际模型', d.model, true);
    if ([d.service_tier, m?.effective_service_tier, m?.response_service_tier].includes('priority')) {
      add('客户端档位', tierName(d.service_tier), true);
      add('转发档位', tierName(m?.effective_service_tier), true);
      if (m?.response_service_tier) add('响应档位', tierName(m.response_service_tier), true);
    }
    add('协议', d.protocol, true);
    add('供应商', d.provider || info?.provider);
    add('账号', name || d.account, true);
    if (info?.note && info.note !== name) add('备注', info.note);
    if (info?.label && info.label !== name && info.label !== info.note) add('标签', info.label);
    if (name) add('账号索引', d.account, true);
    if (authType) add('认证方式', authType);
    if (info?.status) add('当前状态', accountStates[info.status]);
    if (info?.priority != null) add('当前优先级', info.priority, true);
    add('访问 IP', d.client_ip, true);
    if (hostName) add('主机名', hostName, true);
    add('思考强度', eff, true);
    add('传输模式', d.stream ? '流式' : '非流式');
    return rows;
  });

  let ratio = $derived.by(() => {
    // 请求总耗时可能包含重试等额外开销，使用同一次尝试的用量数据。
    if (!(m?.ttft_ms > 0 && m.latency_ms > m.ttft_ms)) return null;
    const share = m.ttft_ms / m.latency_ms;
    return {genMs: m.latency_ms - m.ttft_ms, ttftPct: percent(share), genPct: percent(1 - share)};
  });

  let costCopy = $derived.by(() => {
    if (!cost) return '';
    const source = cost.custom ? '自定义单价' : cost.cloud ? 'Models.dev 单价' : '内置标准 API 单价';
    const basis = cost.priced_as ? `${cost.priced_as} 的${/^[A-Za-z]/.test(source) ? ' ' : ''}${source}` : source;
    const lead = /^[A-Za-z]/.test(basis) ? ' ' : '';
    const scope = d.attempts?.length > 1 ? '仅计最后一次尝试。' : '';
    return `${scope}按${lead}${basis}估算文本 Token 费用（美元），非实际扣费。`;
  });

  let speedText = $derived(speed(tokenSpeed(m?.output, m?.latency_ms, m?.ttft_ms)));

  let events = $derived.by(() => {
    const list = [{at: d.started_ms, title: '请求开始', note: new Date(d.started_ms).toLocaleDateString('zh-CN'), cls: 'ev-start', chips: null}];
    (d.attempts || []).forEach((a, i) => {
      const account = [accountName(lookup(accounts, a.account)), a.account].filter(Boolean).join(' / ');
      list.push({
        at: a.selected_ms,
        title: `选择 ${i + 1}`,
        note: `${a.model || emptyMark} / ${account || emptyMark}`,
        cls: 'ev-select',
        chips: null
      });
      const u = a.usage;
      if (!u) return;
      const chips = [
        {label: '尝试耗时', val: duration(u.latency_ms)},
        {label: 'TTFT', val: duration(u.ttft_ms)},
        {label: '输入', val: number(u.input)},
        {label: '输出', val: number(u.output)},
        {label: '缓存读取', val: number(u.cache_read)}
      ];
      if (u.cache_rate != null) chips.push({label: '缓存率', val: percent(u.cache_rate)});
      const rate = tokenSpeed(u.output, u.latency_ms, u.ttft_ms);
      if (rate != null) chips.push({label: '生成速度', val: speed(rate)});
      if (u.cost_usd) chips.push({label: '预估成本', val: money(u.cost_usd.total)});
      if (u.effort) chips.push({label: '思考强度', val: u.effort});
      if (d.attempts.length > 1 && u.effective_service_tier) chips.push({label: '转发档位', val: tierName(u.effective_service_tier)});
      list.push({
        at: a.reported_ms,
        title: `用量 ${i + 1} (${u.failed ? '尝试失败' : '已上报'})`,
        note: `${a.provider || emptyMark} / ${a.served_model || a.model || emptyMark}`,
        cls: u.failed ? 'ev-fail' : 'ev-usage',
        chips
      });
    });
    if (d.completed_ms != null) {
      list.push({
        at: d.completed_ms,
        title: `请求结束 (${statuses[d.status] || '未知'})`,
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
      <span class="kpi-label">总耗时</span>
      <span class={['kpi-value', d.status !== 'active' && totalText === emptyMark && 'empty-val']} data-started={d.status === 'active' ? d.started_ms : undefined}><Duration active={d.status === 'active'} startedMs={d.started_ms} durationMs={d.duration_ms} /></span>
    </div>
    <div class="kpi-card">
      <span class="kpi-label">首字延迟</span>
      <span class={['kpi-value', ttftText === emptyMark && 'empty-val']}>{ttftText}</span>
    </div>
    <div class="kpi-card">
      <span class="kpi-label">生成速度</span>
      <span class={['kpi-value', speedText === emptyMark && 'empty-val']} title="输出 Token ÷ (耗时 - TTFT)">{speedText}</span>
    </div>
    <div class="kpi-card">
      <span class="kpi-label">预估成本</span>
      <span class={['kpi-value', costText === emptyMark && 'empty-val']}>{costText}</span>
    </div>
  </div>
  {#if ratio}
    <div class="ratio-wrap">
      <SvgBar segments={[{value: m.ttft_ms, cls: 'seg-ttft'}, {value: ratio.genMs, cls: 'seg-gen'}]} total={m.latency_ms} />
      <div class="ratio-legend">
        <span>尝试耗时 {duration(m.latency_ms)}</span>
        <span class="legend-item"><i class="dot dot-ttft"></i>首字 {ratio.ttftPct}</span>
        <span class="legend-item"><i class="dot dot-gen"></i>生成 {ratio.genPct}</span>
      </div>
    </div>
  {/if}
</div>

<section class="detail-section">
  <h3>路由与上下文</h3>
  <div class="detail-group">
    <dl class="kv-list">
      {#each routeRows as row}
        <KvRow label={row.label} value={row.value} mono={row.mono} />
      {/each}
    </dl>
  </div>
</section>

<section class="detail-section">
  <h3>用量与缓存</h3>
  {#if m}
    <div class="detail-group">
      <dl class="metrics-grid">
        <KvRow label="输入 Token" value={number(m.input)} mono />
        <KvRow label="输出 Token" value={number(m.output)} mono />
        <KvRow label="缓存读取" value={number(m.cache_read)} mono />
        <KvRow label="缓存写入" value={number(m.cache_write)} mono />
        <KvRow label="推理 Token" value={number(m.reasoning)} mono />
        <div>
          <dt>缓存命中率</dt>
          <dd class={cacheText === emptyMark ? 'empty-val' : undefined} data-hit={m.cache_rate == null ? undefined : hitTone(m.cache_rate)}>{cacheText}</dd>
        </div>
      </dl>
    </div>
    {#if m.inferred}<p class="notice">已按请求追踪与账号唯一关联用量。</p>{/if}
  {:else}
    <p class="notice">尚无可唯一关联的用量，暂时无法估算成本。</p>
  {/if}
  {#if d.incomplete}<p class="notice warn">部分事件缺失或无法唯一关联。</p>{/if}
</section>

{#if m}
  <section class="detail-section">
    <h3 class="cost-head">预估成本 <span class={cost ? 'mono' : 'empty-val'}>{costText}</span></h3>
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
          <KvRow label="普通输入" value={money(cost.input)} mono dot="dot-input" />
          <KvRow label="缓存读取" value={money(cost.cache_read)} mono dot="dot-read" />
          <KvRow label="缓存写入" value={money(cost.cache_write)} mono dot="dot-write" />
          <KvRow label="输出" value={money(cost.output)} mono dot="dot-output" />
        </dl>
      </div>
      {#if !loading}<p class="timeline-foot">{costCopy}</p>{/if}
    {:else}
      <p class="timeline-foot">缺少适用的模型单价或可核算的文本用量。</p>
    {/if}
  </section>
{/if}

{#if loading}
  <p class="notice" role="status">正在读取事件时间线…</p>
{:else}
  <section class="detail-section">
    <h3>事件时间线</h3>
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
    <p class="timeline-foot">选择记录不一定代表已发送上游请求。</p>
  </section>
{/if}
