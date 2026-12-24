import {node, svgBar} from './dom.js';
import {accountName, cacheRate, effortBadge, elapsed, setMetric, statusPill} from './render.js';
import {accountStates, authTypes, duration, money, number, offsetLabel, percent, statuses, time} from './format.js';

export function renderDetail(box, d, accounts, hosts) {
  const m = d.metrics, cost = m?.cost_usd;
  const hero = node('div', null, 'detail-hero');
  const head = node('div', null, 'summary');
  head.append(statusPill(d, 'HTTP '));
  head.append(node('span', time(d.started_ms), 'detail-time mono'));
  const eff = m?.effort || d.effort;
  const modelWrap = node('div', null, 'detail-model');
  modelWrap.append(node('h2', d.requested_model || '—', 'mono'));
  const effTag = effortBadge(eff);
  if (effTag) modelWrap.append(effTag);
  hero.append(head, modelWrap);
  if (d.model && d.model !== d.requested_model) {
    hero.append(node('p', `→ ${d.model}`, 'detail-rewrite mono'));
  }

  // 3 格 KPI 摘要条
  const kpiStrip = node('div', null, 'kpi-strip');
  const totalCard = node('div', null, d.status === 'active' ? 'kpi-card is-live' : 'kpi-card');
  totalCard.append(node('span', '总耗时', 'kpi-label'));
  const totalVal = node('span', '—', 'kpi-value');
  elapsed(totalVal, d);
  totalCard.append(totalVal);

  const ttftCard = node('div', null, 'kpi-card');
  ttftCard.append(node('span', '首字延迟', 'kpi-label'));
  const ttftVal = node('span', '—', 'kpi-value');
  setMetric(ttftVal, duration(m?.ttft_ms));
  ttftCard.append(ttftVal);

  const costCard = node('div', null, 'kpi-card');
  costCard.append(node('span', '预估成本', 'kpi-label'));
  const costVal = node('span', '—', 'kpi-value');
  setMetric(costVal, money(cost?.total));
  costCard.append(costVal);
  kpiStrip.append(totalCard, ttftCard, costCard);
  hero.append(kpiStrip);

  // 延迟构成条（TTFT vs 生成耗时）
  if (d.duration_ms > 0 && m?.ttft_ms != null && m.ttft_ms >= 0) {
    const ttftClamped = Math.min(d.duration_ms, m.ttft_ms);
    const genMs = Math.max(0, d.duration_ms - ttftClamped);
    const ttftPct = Math.round((ttftClamped / d.duration_ms) * 100);
    const genPct = 100 - ttftPct;
    const ratioWrap = node('div', null, 'ratio-wrap');
    ratioWrap.append(svgBar([
      {value: ttftClamped, cls: 'seg-ttft'},
      {value: genMs, cls: 'seg-gen'}
    ], d.duration_ms));
    const legend = node('div', null, 'ratio-legend');
    const l1 = node('span', null, 'legend-item');
    l1.append(node('i', null, 'dot dot-ttft'), `首字等待 ${ttftPct}%`);
    const l2 = node('span', null, 'legend-item');
    l2.append(node('i', null, 'dot dot-gen'), `生成耗时 ${genPct}%`);
    legend.append(l1, l2);
    ratioWrap.append(legend);
    hero.append(ratioWrap);
  }

  function addRow(dl, label, value, mono = false, dotCls = '') {
    const row = node('div');
    const dt = node('dt');
    if (dotCls) dt.append(node('i', null, `dot ${dotCls}`));
    dt.append(label);
    const hasVal = value != null && value !== '' && value !== '—';
    const dd = node('dd', hasVal ? value : '—', hasVal ? (mono ? 'mono' : '') : 'empty-val');
    row.append(dt, dd);
    dl.append(row);
    return dd;
  }

  const routeSec = node('section', null, 'detail-section');
  routeSec.append(node('h3', '路由与上下文'));
  const routeGroup = node('div', null, 'detail-group');
  const route = node('dl', null, 'kv-list');
  addRow(route, '实际模型', d.model, true);
  addRow(route, '协议', d.protocol, true);
  const info = accounts.get(d.account);
  const name = accountName(info);
  const authType = authTypes[m?.auth_type || info?.auth_type];
  addRow(route, '供应商', d.provider || info?.provider);
  addRow(route, '账号', name || d.account, true);
  if (info?.note && info.note !== name) addRow(route, '备注', info.note);
  if (info?.label && info.label !== name && info.label !== info.note) addRow(route, '标签', info.label);
  if (name) addRow(route, '账号索引', d.account, true);
  if (authType) addRow(route, '认证方式', authType);
  if (info?.status) addRow(route, '当前状态', accountStates[info.status]);
  if (info?.priority != null) addRow(route, '当前优先级', info.priority, true);
  addRow(route, '访问 IP', d.client_ip, true);
  const hostName = d.client_ip ? hosts.get(d.client_ip) : '';
  if (hostName) addRow(route, '主机名', hostName, true);
  addRow(route, '思考强度', eff, true);
  addRow(route, '传输模式', d.stream ? '流式' : '非流式');
  routeGroup.append(route);
  routeSec.append(routeGroup);

  const metricSec = node('section', null, 'detail-section');
  metricSec.append(node('h3', '用量与缓存'));
  const tokensGroup = node('div', null, 'detail-group');
  const tokens = node('dl', null, 'metrics-grid');
  addRow(tokens, '输入 Token', number(m?.input), true);
  addRow(tokens, '输出 Token', number(m?.output), true);
  addRow(tokens, '缓存读取', number(m?.cache_read), true);
  addRow(tokens, '缓存写入', number(m?.cache_write), true);
  addRow(tokens, '推理 Token', number(m?.reasoning), true);
  cacheRate(addRow(tokens, '缓存命中率'), m?.cache_rate);
  tokensGroup.append(tokens);
  metricSec.append(tokensGroup);

  if (!m) metricSec.append(node('p', '尚无可唯一关联的用量，缺失字段以 — 表示。', 'notice'));
  if (m && m.inferred) metricSec.append(node('p', '已按请求追踪与账号唯一关联用量。', 'notice'));
  if (d.incomplete) metricSec.append(node('p', '部分事件缺失或无法唯一关联。', 'notice warn'));

  const costSec = node('section', null, 'detail-section');
  const costHead = node('h3', '预估成本', 'cost-head');
  costHead.append(node('span', money(cost?.total), cost ? 'mono' : 'empty-val'));
  costSec.append(costHead);
  if (cost) {
    const costGroup = node('div', null, 'detail-group');
    if (cost.total > 0) {
      const barBox = node('div', null, 'cost-bar-box');
      barBox.append(svgBar([
        {value: cost.input, cls: 'seg-input'},
        {value: cost.cache_read, cls: 'seg-read'},
        {value: cost.cache_write, cls: 'seg-write'},
        {value: cost.output, cls: 'seg-output'}
      ], cost.total));
      costGroup.append(barBox);
    }
    const costs = node('dl', null, 'cost-list');
    addRow(costs, '普通输入', money(cost.input), true, 'dot-input');
    addRow(costs, '缓存读取', money(cost.cache_read), true, 'dot-read');
    addRow(costs, '缓存写入', money(cost.cache_write), true, 'dot-write');
    addRow(costs, '输出', money(cost.output), true, 'dot-output');
    costGroup.append(costs);
    const source = cost.custom ? '自定义单价' : cost.cloud ? 'Models.dev 单价' : '内置标准 API 单价';
    const basis = cost.priced_as ? `${cost.priced_as} 的${/^[A-Za-z]/.test(source) ? ' ' : ''}${source}` : source;
    const lead = /^[A-Za-z]/.test(basis) ? ' ' : '';
    const scope = d.attempts?.length > 1 ? '仅计最后一次尝试。' : '';
    costSec.append(costGroup, node('p', `${scope}按${lead}${basis}估算文本 Token 费用（美元），非实际扣费。`, 'timeline-foot'));
  } else if (m) {
    costSec.append(node('p', '缺少适用的模型单价或可核算的文本用量。', 'timeline-foot'));
  }

  const timelineSec = node('section', null, 'detail-section');
  timelineSec.append(node('h3', '事件时间线'));
  const timelineGroup = node('div', null, 'detail-group timeline-box');
  const events = [[d.started_ms, '请求开始', new Date(d.started_ms).toLocaleDateString('zh-CN'), 'ev-start', null]];
  (d.attempts || []).forEach((a, i) => {
    const account = [accountName(accounts.get(a.account)), a.account].filter(Boolean).join(' · ');
    events.push([a.selected_ms, `选择 ${i + 1}`, `${a.model || '—'} · ${account || '—'}`, 'ev-select', null]);
    const u = a.usage;
    if (!u) return;
    const chips = [
      `尝试耗时 ${duration(u.latency_ms)}`,
      `TTFT ${duration(u.ttft_ms)}`,
      `输入 ${number(u.input)}`,
      `输出 ${number(u.output)}`,
      `缓存读取 ${number(u.cache_read)}`
    ];
    if (u.cache_rate != null) chips.push(`缓存率 ${percent(u.cache_rate)}`);
    if (u.cost_usd) chips.push(`预估成本 ${money(u.cost_usd.total)}`);
    if (u.effort) chips.push(`思考强度 ${u.effort}`);
    events.push([
      a.reported_ms,
      `用量 ${i + 1} · ${u.failed ? '尝试失败' : '已上报'}`,
      `${a.provider || '—'} · ${a.served_model || a.model || '—'}`,
      u.failed ? 'ev-fail' : 'ev-usage',
      chips
    ]);
  });
  if (d.completed_ms != null) {
    events.push([d.completed_ms, `请求结束 · ${statuses[d.status] || '未知'}`, null, `ev-end-${d.status || 'unknown'}`, null]);
  }
  const list = node('ol', null, 'timeline');
  for (const [at, title, note, cls, chips] of events.sort((a, b) => a[0] - b[0])) {
    const item = node('li', null, cls);
    const evHead = node('div', null, 'ev-head');
    evHead.append(node('time', time(at)), node('strong', title));
    if (cls !== 'ev-start' && at != null && d.started_ms != null && at >= d.started_ms) {
      evHead.append(node('span', offsetLabel(at - d.started_ms), 'ev-offset'));
    }
    item.append(evHead);
    if (note) item.append(node('p', note, 'ev-note'));
    if (chips) {
      const meta = node('div', null, 'ev-meta');
      for (const text of chips) meta.append(node('span', text, 'ev-chip'));
      item.append(meta);
    }
    list.append(item);
  }
  timelineGroup.append(list);
  timelineSec.append(timelineGroup, node('p', '选择记录不一定代表已发送上游请求。', 'timeline-foot'));
  box.replaceChildren(hero, routeSec, metricSec, costSec, timelineSec);
}
