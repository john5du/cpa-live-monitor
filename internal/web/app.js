'use strict';
(() => {
  const embedded = window.self !== window.top;
  document.documentElement.classList.toggle('embedded', embedded);
  const $ = selector => document.querySelector(selector);
  const $$ = selector => Array.from(document.querySelectorAll(selector));
  const inspector = $('#inspector');
  const backdrop = $('#inspector-backdrop');
  const logSection = $('#log');
  const statusMore = $('#status-more');
  const statusMoreWrap = $('.status-more-wrap');
  const statusTabs = $$('.status-tab');
  const moreStatuses = new Set(['rejected', 'canceled', 'unknown']);
  const statuses = {
    all: '全部状态',
    active: '进行中',
    succeeded: '成功',
    failed: '失败',
    rejected: '被拒绝',
    canceled: '已取消',
    unknown: '未知'
  };
  let currentStatus = 'all';
  const limit = 50;
  const columns = $('thead tr').cells.length;
  const fmt = new Intl.NumberFormat('zh-CN');
  const clock = new Intl.DateTimeFormat('zh-CN', {hour12:false, hour:'2-digit', minute:'2-digit', second:'2-digit'});
  const time = ms => ms == null ? '—' : clock.format(ms);
  const number = value => value == null ? '—' : fmt.format(value);
  const usd = new Intl.NumberFormat('en-US', {style:'currency', currency:'USD', minimumFractionDigits:4, maximumFractionDigits:6});
  const money = value => value == null ? '—' : value > 0 && value < 0.000001 ? '<$0.000001' : usd.format(value);
  function percent(rate) {
    if (rate == null) return '—';
    if (rate > 0 && rate < 0.0005) return '<0.1%';
    if (rate < 1 && rate >= 0.9995) return '>99.9%';
    return `${(rate * 100).toFixed(1)}%`;
  }
  const duration = ms => ms == null ? '—' : ms < 1000 ? `${ms} ms` : ms < 60000 ? `${(ms/1000).toFixed(2)} s` : `${Math.floor(ms/60000)} 分 ${Math.floor(ms/1000)%60} 秒`;
  const offsetLabel = ms => ms < 0 ? '' : ms < 1000 ? `+${ms} ms` : `+${(ms/1000).toFixed(2)} s`;

  const svgNS = 'http://www.w3.org/2000/svg';
  function node(tag, text, css) {
    const el = document.createElement(tag);
    if (text != null) el.textContent = text;
    if (css) el.className = css;
    return el;
  }
  function svgEl(tag, attrs) {
    const el = document.createElementNS(svgNS, tag);
    for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, String(v));
    return el;
  }
  // 使用纯 SVG 几何属性绘制比例条，严格兼容 style-src 'self' CSP。
  function svgBar(segments, total, css = 'ratio-bar', viewWidth = 100, viewHeight = 6) {
    const svg = svgEl('svg', {
      viewBox: `0 0 ${viewWidth} ${viewHeight}`,
      preserveAspectRatio: 'none',
      class: css,
      'aria-hidden': 'true'
    });
    svg.append(svgEl('rect', {x: 0, y: 0, width: viewWidth, height: viewHeight, rx: viewHeight / 2, class: 'bar-track'}));
    if (total > 0) {
      let x = 0;
      for (const seg of segments) {
        if (!seg || !(seg.value > 0)) continue;
        const w = Math.min(viewWidth - x, (seg.value / total) * viewWidth);
        if (w <= 0) continue;
        svg.append(svgEl('rect', {x: x.toFixed(2), y: 0, width: w.toFixed(2), height: viewHeight, class: seg.cls}));
        x += w;
      }
    }
    return svg;
  }
  function icon(button, name) {
    button.querySelector('use').setAttribute('href', '#' + name);
  }

  // 主题不读写存储：同源嵌入时跟随 CPA 宿主 data-theme，独立打开时跟随系统深浅色。
  const rootEl = document.documentElement;
  const colorScheme = matchMedia('(prefers-color-scheme: dark)');
  let manualTheme = false;
  let lastLightVariant = 'light';
  let parentThemeObserver = null;

  function applyTheme(mode) {
    const normalized = mode === 'dark' ? 'dark' : mode === 'white' ? 'white' : 'light';
    if (normalized !== 'dark') lastLightVariant = normalized;
    if (normalized === 'light') {
      rootEl.removeAttribute('data-theme');
    } else {
      rootEl.setAttribute('data-theme', normalized);
    }
    rootEl.classList.toggle('dark', normalized === 'dark');
    const isDark = normalized === 'dark';
    icon($('#theme'), isDark ? 'sun' : 'moon');
    $('#theme').setAttribute('aria-label', isDark ? '切换为浅色主题' : '切换为深色主题');
    $('#theme').title = isDark ? '切换为浅色主题' : '切换为深色主题';
  }

  function readParentTheme() {
    if (!embedded) return null;
    try {
      const parentDoc = window.parent.document.documentElement;
      if (!parentDoc) return null;
      const attr = parentDoc.getAttribute('data-theme');
      if (attr === 'dark') return 'dark';
      if (attr === 'white') return 'white';
      if (attr === null || attr === '') return 'light';
      return 'light';
    } catch {
      return null;
    }
  }

  function syncAutoTheme() {
    if (manualTheme) return;
    const parentMode = readParentTheme();
    if (parentMode != null) {
      applyTheme(parentMode);
      return;
    }
    applyTheme(colorScheme.matches ? 'dark' : 'light');
  }

  if (embedded) {
    try {
      const parentDoc = window.parent.document.documentElement;
      if (parentDoc) {
        parentThemeObserver = new MutationObserver(() => {
          manualTheme = false;
          syncAutoTheme();
        });
        parentThemeObserver.observe(parentDoc, {attributes:true, attributeFilter:['data-theme']});
      }
    } catch {
      parentThemeObserver = null;
    }
  }

  function onSchemeChange() {
    if (!manualTheme && readParentTheme() == null) {
      applyTheme(colorScheme.matches ? 'dark' : 'light');
    }
  }
  colorScheme.addEventListener?.('change', onSchemeChange);

  syncAutoTheme();
  $('#theme').onclick = () => {
    manualTheme = true;
    const isDark = rootEl.classList.contains('dark');
    applyTheme(isDark ? lastLightVariant : 'dark');
  };

  let key = '', viewer = '', selected = '', offset = 0, paused = false;
  const storageKey = 'cpa-live-monitor.managementKey';
  let remembered = false;
  let snapshot, received, timer, spinTimer, controller, generation = 0;
  let orderedIds = [];
  const rows = new Map();
  // 账号目录与主机名只在本页内存中使用，重新加入监听时不复用旧映射。
  let accounts = new Map(), accountsAt = 0, accountsOffset = 0;
  let hosts = new Map();
  const authTypes = {oauth:'OAuth', api_key:'API Key'};
  const accountStates = {active:'正常', pending:'待处理', refreshing:'刷新中', error:'异常', disabled:'已禁用', unavailable:'不可用'};

  function setMetric(el, formatted) {
    el.textContent = formatted;
    el.classList.toggle('empty-val', formatted === '—');
  }
  function hitTone(rate) {
    return rate >= 0.8 ? 'high' : rate >= 0.5 ? 'mid' : 'low';
  }
  function cacheRate(el, rate) {
    setMetric(el, percent(rate));
    if (rate == null) delete el.dataset.hit;
    else el.dataset.hit = hitTone(rate);
  }
  function elapsed(el, item) {
    if (item.status === 'active') {
      el.dataset.started = item.started_ms;
      el.classList.remove('empty-val');
      el.textContent = duration(item.duration_ms);
    } else {
      delete el.dataset.started;
      setMetric(el, duration(item.duration_ms));
    }
  }
  function tick() {
    if (!snapshot || document.hidden) return;
    const now = snapshot.server_time_ms + Math.round(performance.now() - received);
    for (const el of document.querySelectorAll('[data-started]')) {
      el.textContent = duration(Math.max(0, now - Number(el.dataset.started)));
      el.classList.remove('empty-val');
    }
  }
  setInterval(tick, 200);

  function statusPill(item, codePrefix = '') {
    const status = item.status || 'unknown';
    const wrap = node('span', null, `status-pill ${status}`);
    const main = node('span', statuses[status] || '未知', 'status-main');
    if (item.stream) main.append(' · 流式');
    wrap.append(main);
    if (item.code != null) {
      wrap.append(node('span', codePrefix + item.code, 'status-code'));
    }
    return wrap;
  }
  function effortBadge(level) {
    if (!level) return null;
    const tone = level === 'xhigh' || level === 'max' ? ' effort-max' : level === 'high' || level === 'medium' ? ' effort-high' : '';
    const el = node('span', level, 'effort' + tone);
    el.title = `思考强度: ${level}`;
    return el;
  }
  function modelCell(cell, requested, actual, eff) {
    const head = node('div', null, 'model-head');
    head.append(requested ? node('strong', requested, 'mono') : node('span', '—', 'empty-val'));
    const tag = effortBadge(eff);
    if (tag) head.append(tag);
    cell.replaceChildren(head);
    const rewritten = actual && actual !== requested ? '→ ' + actual : '';
    if (rewritten) {
      cell.append(node('span', rewritten, 'sub mono'));
    }
    cell.title = [requested, eff ? `思考强度: ${eff}` : '', rewritten].filter(Boolean).join(' ');
  }
  function accountName(info) {
    return info?.email || info?.note || info?.label;
  }
  function accountCell(cell, r) {
    const info = accounts.get(r.account);
    const provider = r.provider || info?.provider;
    const type = authTypes[r.metrics?.auth_type || info?.auth_type];
    const main = [provider, type].filter(Boolean).join(' · ');
    const name = accountName(info) || r.account;
    cell.replaceChildren(main ? node('strong', main) : node('span', '—', 'empty-val'));
    if (name) cell.append(node('span', name, 'sub mono account-sub'));
    cell.title = [...new Set([main, name, info?.note, info?.label, r.account].filter(Boolean))].join('\n');
  }
  function ipCell(cell, r) {
    const ip = r.client_ip;
    if (!ip) {
      cell.replaceChildren(node('span', '—', 'empty-val'));
      cell.title = '';
      return;
    }
    const host = hosts.get(ip);
    cell.replaceChildren(node('span', ip, 'mono ip-val'));
    if (host) cell.append(node('span', host, 'sub mono ip-host'));
    cell.title = [ip, host].filter(Boolean).join('\n');
  }
  function latencyCell(cell, r) {
    const wrap = node('div', null, 'cell-latency');
    const dur = node('span', '—', 'dur-val');
    elapsed(dur, r);
    wrap.append(dur);
    const ttft = r.metrics?.ttft_ms;
    if (ttft != null) {
      wrap.append(node('span', `TTFT ${duration(ttft)}`, 'ttft-sub'));
    }
    cell.replaceChildren(wrap);
    cell.title = ttft != null ? `总耗时 ${duration(r.duration_ms)} / TTFT ${duration(ttft)}` : `总耗时 ${duration(r.duration_ms)}`;
  }
  function usageCell(cell, r) {
    const m = r.metrics;
    if (!m) {
      const empty = node('span', '—', 'empty-val');
      cell.replaceChildren(empty);
      cell.title = '';
      return;
    }
    const wrap = node('div', null, 'cell-tokens');
    const io = node('div', null, 'tok-io');
    const inVal = node('span', null, 'tok-in mono');
    setMetric(inVal, number(m.input));
    const outVal = node('span', null, 'tok-out mono');
    setMetric(outVal, number(m.output));
    io.append(node('span', '入', 'tok-tag'), inVal, node('span', '/', 'tok-sep'), node('span', '出', 'tok-tag'), outVal);
    wrap.append(io);

    const cacheRow = node('div', null, 'tok-cache');
    const cacheRead = node('span', null, 'tok-cache-read mono');
    cacheRead.textContent = m.cache_read != null ? `缓存 ${number(m.cache_read)}` : (m.cache_rate == null ? '缓存' : '缓存 —');
    const rateEl = node('span', null, 'cache-rate mono');
    cacheRate(rateEl, m.cache_rate);
    cacheRow.append(cacheRead, rateEl);
    if (m.cache_rate != null) {
      cacheRow.append(svgBar([{value: m.cache_rate, cls: `seg-cache-${hitTone(m.cache_rate)}`}], 1, 'mini-bar', 28, 4));
    }
    wrap.append(cacheRow);
    cell.replaceChildren(wrap);
    cell.title = `输入 ${number(m.input)} · 输出 ${number(m.output)} · 缓存读取 ${number(m.cache_read)} · 缓存率 ${percent(m.cache_rate)}`;
  }
  function hasActiveFilters() {
    return currentStatus !== 'all' || $('#query').value.trim().length > 0;
  }
  function syncFilterControls() {
    const hasValue = $('#query').value.length > 0;
    $('#clear-query').hidden = !hasValue;
    $('.search').classList.toggle('has-value', hasValue);
    $('#reset-filters').hidden = !hasActiveFilters();
  }
  function setStatus(value, triggerPoll = true) {
    currentStatus = statuses[value] ? value : 'all';
    for (const tab of statusTabs) {
      tab.setAttribute('aria-pressed', String(tab.dataset.status === currentStatus));
    }
    const isMore = moreStatuses.has(currentStatus);
    statusMore.value = isMore ? currentStatus : '';
    statusMoreWrap.classList.toggle('is-active', isMore);
    const activeEl = $('#active');
    const filteringActive = currentStatus === 'active';
    activeEl.classList.toggle('is-filtering', filteringActive);
    activeEl.setAttribute('aria-pressed', String(filteringActive));
    offset = 0;
    syncFilterControls();
    if (triggerPoll) schedule(true);
  }
  function resetFilters() {
    $('#query').value = '';
    setStatus('all', false);
    schedule(true);
  }
  function syncDetailNav() {
    const idx = selected ? orderedIds.indexOf(selected) : -1;
    const posEl = $('#detail-position');
    if (idx >= 0 && orderedIds.length > 0) {
      posEl.textContent = `${idx + 1} / ${orderedIds.length}`;
      posEl.hidden = false;
      $('#detail-prev').disabled = idx <= 0;
      $('#detail-next').disabled = idx >= orderedIds.length - 1;
    } else {
      posEl.textContent = '';
      posEl.hidden = true;
      $('#detail-prev').disabled = true;
      $('#detail-next').disabled = true;
    }
  }
  function isInspectorOpen() {
    return !inspector.hidden;
  }
  function openInspector() {
    inspector.hidden = false;
    backdrop.hidden = false;
    $('#detail').scrollTop = 0;
  }
  function closeInspector(keepPoll = true) {
    const wasOpen = isInspectorOpen();
    inspector.hidden = true;
    backdrop.hidden = true;
    selected = '';
    $('#detail').replaceChildren();
    $('#detail-warning').textContent = '';
    highlight();
    syncDetailNav();
    if (wasOpen && keepPoll) schedule();
  }
  function openDetail(id) {
    selected = id;
    accountsAt = -Infinity; // 新打开的详情可能包含列表里看不到的重试账号。
    highlight();
    syncDetailNav();
    $('#detail').replaceChildren(node('p', '正在读取详情…', 'detail-loading'));
    $('#detail-warning').textContent = '';
    openInspector();
    schedule(true);
  }
  function stepDetail(delta) {
    if (!orderedIds.length) return;
    const idx = selected ? orderedIds.indexOf(selected) : -1;
    const nextIdx = idx < 0 ? 0 : idx + delta;
    if (nextIdx < 0 || nextIdx >= orderedIds.length) return;
    const nextId = orderedIds[nextIdx];
    const tr = rows.get(nextId);
    if (tr) tr.scrollIntoView({block:'nearest'});
    openDetail(nextId);
  }
  function makeRow(id) {
    const tr = node('tr');
    tr.tabIndex = 0;
    for (let i = 0; i < columns; i++) tr.insertCell();
    const btn = node('button');
    btn.type = 'button';
    btn.tabIndex = -1;
    btn.setAttribute('aria-label', '查看请求详情');
    btn.append($('#nextPage svg').cloneNode(true));
    tr.lastElementChild.append(btn);
    tr.onclick = () => openDetail(id);
    tr.onkeydown = event => {
      if (event.key === 'Enter' || event.key === ' ') {
        event.preventDefault();
        openDetail(id);
      }
    };
    rows.set(id, tr);
    return tr;
  }
  function highlight() {
    for (const [id, tr] of rows) tr.setAttribute('aria-selected', String(id === selected));
  }
  function fill(tr, r) {
    const cells = tr.cells, m = r.metrics;
    tr.className = r.status === 'active' ? 'live' : r.status === 'failed' ? 'is-failed' : r.status === 'rejected' ? 'is-rejected' : '';
    cells[0].textContent = time(r.started_ms);
    cells[0].title = new Date(r.started_ms).toLocaleString('zh-CN');
    modelCell(cells[1], r.requested_model, r.model, m?.effort || r.effort);
    accountCell(cells[2], r);
    ipCell(cells[3], r);
    cells[4].replaceChildren(statusPill(r));
    latencyCell(cells[5], r);
    usageCell(cells[6], r);
    const costEl = node('span', null, 'cost-val mono');
    setMetric(costEl, money(m?.cost_usd?.total));
    cells[7].replaceChildren(costEl);
  }
  function render(data) {
    const refreshAccounts = !!data.accounts;
    if (refreshAccounts) {
      accounts = new Map(Object.entries(data.accounts));
      accountsAt = performance.now();
      accountsOffset = offset;
      delete data.accounts;
    }
    let refreshHosts = false;
    if (data.hosts && typeof data.hosts === 'object') {
      for (const [ip, host] of Object.entries(data.hosts)) {
        if (hosts.get(ip) !== host) {
          hosts.set(ip, host);
          refreshHosts = true;
        }
      }
      delete data.hosts;
    }
    snapshot = data;
    received = performance.now();
    $('#auth').hidden = true;
    logSection.hidden = $('#active').hidden = $('#logout').hidden = $('#fresh').hidden = false;
    const activeEl = $('#active');
    activeEl.textContent = `${data.active_count} 进行中`;
    activeEl.classList.toggle('has-live', data.active_count > 0);
    const filteringActive = currentStatus === 'active';
    activeEl.classList.toggle('is-filtering', filteringActive);
    activeEl.setAttribute('aria-pressed', String(filteringActive));
    $('#count').textContent = `共 ${number(data.total)} 条记录`;
    $('#page').textContent = `${1 + offset / limit} / ${Math.max(1, Math.ceil(data.total / limit))}`;
    $('#prev').disabled = offset === 0;
    $('#nextPage').disabled = offset + limit >= data.total;
    orderedIds = data.items.map(r => r.id);
    const ids = new Set(orderedIds);
    for (const [id, tr] of rows) {
      if (!ids.has(id)) { tr.remove(); rows.delete(id); }
    }
    const body = $('tbody');
    data.items.forEach((r, i) => {
      const tr = rows.get(r.id) || makeRow(r.id);
      if (body.children[i] !== tr) body.insertBefore(tr, body.children[i] || null);
      const signature = JSON.stringify(r);
      if (refreshAccounts || refreshHosts || tr.signature !== signature) { fill(tr, r); tr.signature = signature; }
    });
    highlight();
    syncDetailNav();
    syncFilterControls();
    const filtered = hasActiveFilters();
    $('#empty').hidden = data.total !== 0;
    $('#empty strong').textContent = filtered ? '没有匹配的请求' : '暂无请求记录';
    $('#empty .empty-copy span').textContent = filtered ? '请尝试其他关键词或状态筛选。' : '新的模型请求会自动出现在这里。';
    $('#empty-reset').hidden = !filtered;
    warning(data.dropped ? `观测容量已达上限，累计丢弃 ${number(data.dropped)} 次事件。` : '');
    fresh();
    tick();
  }
  function fresh() {
    const el = $('#fresh');
    if (!snapshot) {
      el.hidden = true;
      el.textContent = '';
      delete el.dataset.state;
      return;
    }
    el.hidden = false;
    el.dataset.state = paused ? 'paused' : 'live';
    el.textContent = `${paused ? '已暂停' : '最近刷新'} · ${time(snapshot.server_time_ms)}`;
  }
  function warning(text) {
    $('#warning').hidden = !text;
    $('#warning span').textContent = text;
  }
  function detail(d) {
    const box = $('#detail'), m = d.metrics, cost = m?.cost_usd;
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
    tick();
  }

  async function api(resource, params, options = {}) {
    const {headers, ...rest} = options;
    const res = await fetch('/v0/management/plugins/live-monitor/' + resource + '?' + new URLSearchParams(params), {
      ...rest, redirect:'error', cache:'no-store', credentials:'omit', mode:'same-origin',
      headers: {...headers, Authorization:'Bearer ' + key}
    });
    if (!res.ok) throw res.status;
    if (resource !== 'watch') return res.json();
  }
  function leave() {
    if (!viewer) return;
    api('watch', {viewer}, {method:'DELETE', keepalive:true}).catch(() => {});
    viewer = '';
  }

  // 价表更新与列表轮询、暂停和筛选独立，只有锁定或离开页面才清理。
  const priceButton = $('#update-prices'), priceStatus = $('#price-status');
  let priceController, priceTimer;
  function priceBusy(busy) {
    priceButton.disabled = busy;
    icon(priceButton, busy ? 'refresh' : 'price-tag');
    priceButton.querySelector('span').textContent = busy ? '更新中…' : '更新价格';
  }
  function priceMessage(message, success = false) {
    clearTimeout(priceTimer);
    priceStatus.textContent = message;
    priceStatus.hidden = !message;
    priceStatus.classList.toggle('success', success);
    if (message) priceTimer = setTimeout(() => priceMessage(''), 6000);
  }
  priceButton.onclick = async () => {
    if (!key || !snapshot || priceController) return;
    const current = new AbortController();
    priceController = current;
    priceMessage('');
    priceBusy(true);
    const timeout = setTimeout(() => current.abort(), 20000);
    try {
      const {models} = await api('prices', {}, {method:'POST', signal:current.signal});
      if (priceController !== current) return;
      if (!Number.isSafeInteger(models) || models <= 0) throw new Error('无效价表');
      priceMessage(`已从 Models.dev 更新 ${number(models)} 个模型的价格，仅用于后续用量。`, true);
    } catch (error) {
      if (priceController !== current) return;
      if (error === 401 || error === 403) {
        viewer = '';
        lock('认证失败或已失效，请重新输入管理密钥。');
      } else if (error === 409) {
        priceMessage('其他页面正在更新价格，请稍后再试。');
      } else {
        priceMessage(error === 502 ? '更新失败，仍使用原价表。请检查 CPA 能否访问 Models.dev。' : '未能确认更新结果，请稍后重试。');
      }
    } finally {
      clearTimeout(timeout);
      if (priceController === current) {
        priceController = null;
        priceBusy(false);
      }
    }
  };

  // 设置面板：读取并保存持久化的计费别名，后续设置项可继续放在同一面板。
  const settingsButton = $('#open-settings'), settingsPanel = $('#settings'), settingsBackdrop = $('#settings-backdrop');
  const aliasList = $('#alias-list'), aliasHint = $('#alias-hint'), cloudModels = $('#cloud-models');
  const settingsStatus = $('#settings-status'), settingsSave = $('#settings-save');
  let settingsController, settingsSaving = false;
  function isSettingsOpen() {
    return !settingsPanel.hidden;
  }
  function settingsMessage(text, tone = '') {
    settingsStatus.textContent = text;
    settingsStatus.classList.toggle('error', tone === 'error');
    settingsStatus.classList.toggle('success', tone === 'success');
  }
  function closeSettings(restoreFocus = true) {
    settingsController?.abort();
    settingsController = null;
    settingsSaving = false;
    settingsPanel.hidden = true;
    settingsBackdrop.hidden = true;
    settingsSave.disabled = false;
    settingsSave.textContent = '保存';
    if (restoreFocus && !logSection.hidden) settingsButton.focus();
  }
  function aliasRow(source = '', target = '') {
    const row = node('div', null, 'alias-row');
    const src = node('input');
    src.type = 'text';
    src.maxLength = 96;
    src.placeholder = '原模型，如 deepseek-v4.1-flash';
    src.autocomplete = 'off';
    src.spellcheck = false;
    src.setAttribute('aria-label', '原模型');
    src.value = source;
    const arrow = node('span', '→', 'alias-arrow');
    const dst = node('input');
    dst.type = 'text';
    dst.maxLength = 96;
    dst.placeholder = '计价模型，如 deepseek-chat';
    dst.autocomplete = 'off';
    dst.spellcheck = false;
    dst.setAttribute('aria-label', '计价模型');
    dst.setAttribute('list', 'cloud-models');
    dst.value = target;
    const remove = node('button', null, 'icon-btn');
    remove.type = 'button';
    remove.title = '删除别名';
    remove.setAttribute('aria-label', '删除别名');
    const svg = svgEl('svg', {});
    svg.append(svgEl('use', {href: '#close'}));
    remove.append(svg);
    remove.onclick = () => {
      row.remove();
      if (!aliasList.querySelector('.alias-row')) aliasRow().querySelector('input').focus();
      settingsMessage('');
    };
    row.append(src, arrow, dst, remove);
    aliasList.append(row);
    return row;
  }
  function renderAliases(aliases) {
    aliasList.replaceChildren();
    const rows = Object.entries(aliases && typeof aliases === 'object' ? aliases : {});
    if (!rows.length) aliasRow();
    else for (const [source, target] of rows) aliasRow(String(source), String(target));
  }
  async function openSettings() {
    if (!key || !snapshot) return;
    settingsController?.abort();
    settingsSaving = false;
    settingsSave.disabled = true;
    settingsSave.textContent = '保存';
    settingsMessage('');
    settingsBackdrop.hidden = false;
    settingsPanel.hidden = false;
    aliasList.replaceChildren(node('p', '正在读取设置…', 'settings-loading'));
    aliasHint.textContent = '';
    cloudModels.replaceChildren();
    const current = new AbortController();
    settingsController = current;
    try {
      const data = await api('settings', {}, {signal: current.signal});
      if (settingsController !== current) return;
      const models = Array.isArray(data?.cloud_models) ? data.cloud_models.filter(m => typeof m === 'string') : [];
      cloudModels.replaceChildren(...models.map(model => {
        const option = document.createElement('option');
        option.value = model;
        return option;
      }));
      aliasHint.textContent = models.length
        ? '计价模型可使用已更新的 Models.dev 云端模型，也可以手动填写。'
        : '尚未更新云端价格；可先点「更新价格」，或直接手动填写模型名。';
      renderAliases(data?.price_aliases);
      settingsSave.disabled = false;
      aliasList.querySelector('input')?.focus();
    } catch (error) {
      if (settingsController !== current) return;
      settingsController = null;
      if (error === 401 || error === 403) {
        closeSettings(false);
        lock('认证失败或已失效，请重新输入管理密钥。');
        return;
      }
      aliasList.replaceChildren(node('p', '读取设置失败，请关闭后重试。', 'settings-error'));
      settingsMessage('读取设置失败。', 'error');
    }
  }
  function collectAliases() {
    const aliases = Object.create(null);
    for (const row of aliasList.querySelectorAll('.alias-row')) {
      const [src, dst] = row.querySelectorAll('input');
      const source = src.value.trim(), target = dst.value.trim();
      if (!source && !target) continue;
      if (!source || !target) return {error: '请完整填写原模型和计价模型。'};
      if (Object.hasOwn(aliases, source)) return {error: `原模型 ${source} 重复配置。`};
      aliases[source] = target;
    }
    if (Object.keys(aliases).length > 256) return {error: '计费别名最多 256 条。'};
    return {aliases};
  }
  async function saveSettings() {
    if (settingsSaving || !isSettingsOpen()) return;
    const {aliases, error: invalid} = collectAliases();
    if (invalid) {
      settingsMessage(invalid, 'error');
      return;
    }
    settingsSaving = true;
    settingsSave.disabled = true;
    settingsSave.textContent = '保存中…';
    settingsMessage('');
    const current = new AbortController();
    settingsController?.abort();
    settingsController = current;
    try {
      await api('settings', {}, {
        method: 'PUT',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({price_aliases: aliases}),
        signal: current.signal
      });
      if (settingsController !== current) return;
      settingsSaving = false;
      closeSettings();
      priceMessage('计费别名已保存，仅用于之后收到的用量。', true);
    } catch (error) {
      if (settingsController !== current) return;
      settingsSaving = false;
      settingsSave.disabled = false;
      settingsSave.textContent = '保存';
      if (error === 401 || error === 403) {
        closeSettings(false);
        lock('认证失败或已失效，请重新输入管理密钥。');
      } else if (error === 400) {
        settingsMessage('设置无效：请检查模型名、重复项或循环别名。', 'error');
      } else if (error === 500) {
        settingsMessage('保存失败：请检查 CPA 是否有权限写入设置文件。', 'error');
      } else {
        settingsMessage('保存失败，请稍后重试。', 'error');
      }
    }
  }

  const heartbeatInterval = 15000;

  // 整轮串行读取。切换筛选、暂停及隐藏时，既取消网络请求也使旧响应失效。
  function invalidate() {
    generation++;
    clearTimeout(timer);
    controller?.abort();
  }
  function schedule(manual = false, delay = 0) {
    invalidate();
    if (!key) return;
    const heartbeat = !!snapshot && (document.hidden || (paused && !manual));
    timer = setTimeout(poll, heartbeat ? heartbeatInterval : delay, heartbeat);
  }
  async function poll(heartbeat) {
    const version = generation;
    const firstRead = !snapshot;
    const joining = !viewer;
    if (remembered && firstRead) {
      $('#restore-status').textContent = '正在自动连接…';
      $('#retry').hidden = true;
    }
    let readingDetail = false;
    const current = new AbortController();
    controller = current;
    const timeout = setTimeout(() => current.abort(), 10000);
    const {signal} = current;
    const search = $('#query').value.trim();
    const unsafeSearch = search && (search === key || /@|:\/\/|sk-|bearer|secret|github_pat_|[a-z0-9]{32,}/i.test(search));
    try {
      if (unsafeSearch) warning('请使用模型、供应商、账号索引或 IP 搜索，不要输入邮箱或密钥。');
      if (joining || heartbeat || unsafeSearch) {
        if (joining) viewer = crypto.randomUUID().replaceAll('-', '');
        await api('watch', {viewer}, {method:joining ? 'POST' : 'PUT', signal});
        if (version !== generation || heartbeat || unsafeSearch) return;
      }
      const params = {viewer, status: currentStatus, q: search, offset, limit};
      if (selected) params.detail = selected;
      const age = performance.now() - accountsAt;
      const missing = snapshot?.items.some(r => r.account && !accounts.has(r.account));
      if (joining || !accounts.size || offset !== accountsOffset || age >= 30000 || (missing && age >= 5000)) {
        params.accounts = 1;
      }
      const data = await api('requests', params, {signal});
      if (version !== generation) return;
      if (!Array.isArray(data?.items)) throw new Error('列表响应无效');
      if (offset && offset >= data.total) { offset = 0; schedule(true); return; }
      render(data);
      if (firstRead && !remembered && $('#remember').checked) rememberKey();
      if (selected) {
        readingDetail = true;
        const d = await api('detail', {id:selected}, {signal});
        if (version !== generation) return;
        $('#detail-warning').textContent = '';
        detail(d);
      }
    } catch (error) {
      if (version !== generation) return;
      if (error === 401 || error === 403) {
        viewer = '';
        lock('认证失败或已失效，请重新输入管理密钥。');
        return;
      }
      if (error === 410 && !joining && !readingDetail && snapshot) {
        accounts.clear();
        hosts.clear();
        viewer = '';
        timer = setTimeout(poll, 0, heartbeat);
        return;
      }
      if (!snapshot) {
        leave();
        if (remembered) {
          $('#restore-status').textContent = '自动连接失败，请检查网络或管理接口后重试。';
          $('#retry').hidden = false;
        } else {
          clearPage('读取失败，请检查管理接口后重试。');
        }
        return;
      }
      if (readingDetail && error === 404) {
        $('#detail').replaceChildren(node('p', '记录已过期。', 'notice'));
        $('#detail-warning').textContent = '';
        selected = ''; highlight(); syncDetailNav();
      } else {
        if (!readingDetail) warning('读取失败，当前显示的快照可能已过期。');
        if (selected) $('#detail-warning').textContent = '读取失败，详情可能已过期。';
      }
    } finally {
      clearTimeout(timeout);
      if (version === generation && snapshot && viewer) schedule(false, unsafeSearch ? heartbeatInterval : 1000);
    }
  }
  function setPaused(value) {
    paused = value;
    icon($('#toggle'), paused ? 'play' : 'pause');
    $('#toggle span').textContent = paused ? '恢复' : '暂停';
    $('#toggle').classList.toggle('paused', paused);
    $('#toggle').setAttribute('aria-pressed', String(paused));
    fresh();
    schedule();
  }
  function triggerReload() {
    const btn = $('#reload');
    btn.classList.remove('spinning');
    void btn.offsetWidth;
    btn.classList.add('spinning');
    clearTimeout(spinTimer);
    spinTimer = setTimeout(() => btn.classList.remove('spinning'), 600);
    schedule(true);
  }
  function toggleActiveFilter() {
    setStatus(currentStatus === 'active' ? 'all' : 'active', true);
  }
  // 离开页面时退订并清空页面。主动锁定或鉴权失败才删除本插件保存的同一把密钥。
  function clearPage(message = '') {
    invalidate();
    priceController?.abort();
    priceController = null;
    priceBusy(false);
    priceMessage('');
    leave();
    key = '';
    remembered = false;
    snapshot = null;
    accounts.clear();
    hosts.clear();
    orderedIds = [];
    rows.clear(); $('tbody').replaceChildren();
    closeSettings(false);
    aliasList.replaceChildren();
    settingsMessage('');
    closeInspector(false);
    for (const id of ['active', 'count', 'page', 'detail-position']) $('#' + id).textContent = '';
    $('#detail-position').hidden = true;
    warning('');
    $('#active').classList.remove('has-live', 'is-filtering');
    logSection.hidden = $('#active').hidden = $('#logout').hidden = $('#fresh').hidden = true;
    $('#restore').hidden = $('#storage-warning').hidden = true;
    $('#auth').hidden = $('form').hidden = false;
    $('form button').disabled = $('#key').disabled = $('#remember').disabled = false;
    $('#remember').checked = false;
    $('#hint').classList.remove('connecting');
    $('#hint').textContent = message;
    $('#key').value = $('#query').value = '';
    setStatus('all', false);
    setPaused(false);
  }

  function rememberKey() {
    try {
      localStorage.setItem(storageKey, key);
      remembered = true;
    } catch {
      $('#storage-warning').hidden = false;
    }
  }

  function lock(message = '') {
    if (remembered) {
      try {
        if (localStorage.getItem(storageKey) === key) localStorage.removeItem(storageKey);
      } catch {
        message += '无法清除已保存的密钥，请在浏览器中清除此网站的数据。';
      }
    }
    clearPage(message);
  }

  function restoreKey() {
    if (!window.isSecureContext) return;
    try {
      key = localStorage.getItem(storageKey) || '';
    } catch {
      $('.remember').hidden = true;
      return;
    }
    if (!key) return;
    remembered = true;
    $('form').hidden = true;
    $('#restore').hidden = false;
    schedule(true);
  }

  $('form').onsubmit = event => {
    event.preventDefault();
    if (!window.isSecureContext) { clearPage('请通过 HTTPS 或本机回环地址访问。'); return; }
    key = $('#key').value.trim(); $('#key').value = '';
    if (!key) return;
    $('form button').disabled = $('#key').disabled = $('#remember').disabled = true;
    $('#hint').classList.add('connecting');
    $('#hint').textContent = '正在连接…';
    schedule(true);
  };
  $('#logout').onclick = $('#forget').onclick = () => lock();
  $('#retry').onclick = () => schedule(true);
  $('#toggle').onclick = () => setPaused(!paused);
  $('#reload').onclick = triggerReload;
  $('#active').onclick = toggleActiveFilter;
  $('#active').onkeydown = event => {
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      toggleActiveFilter();
    }
  };
  $('#query').oninput = () => {
    syncFilterControls();
    offset = 0;
    schedule(true, 250);
  };
  $('#query').onkeydown = event => {
    if (event.key === 'Escape') {
      if ($('#query').value) {
        event.preventDefault();
        $('#query').value = '';
        syncFilterControls();
        offset = 0;
        schedule(true);
      } else {
        $('#query').blur();
      }
    }
  };
  $('#clear-query').onclick = () => {
    $('#query').value = '';
    syncFilterControls();
    offset = 0;
    $('#query').focus();
    schedule(true);
  };
  for (const tab of statusTabs) {
    tab.onclick = () => setStatus(tab.dataset.status, true);
  }
  statusMore.onchange = () => {
    setStatus(statusMore.value || 'all', true);
  };
  $('#reset-filters').onclick = resetFilters;
  $('#empty-reset').onclick = resetFilters;
  $('#prev').onclick = () => { offset = Math.max(0, offset - limit); schedule(true); };
  $('#nextPage').onclick = () => { offset += limit; schedule(true); };
  $('#detail-prev').onclick = () => stepDetail(-1);
  $('#detail-next').onclick = () => stepDetail(1);
  $('#dismiss').onclick = () => closeInspector();
  backdrop.onclick = () => closeInspector();
  settingsButton.onclick = openSettings;
  $('#settings-close').onclick = $('#settings-cancel').onclick = () => closeSettings();
  settingsBackdrop.onclick = () => closeSettings();
  settingsSave.onclick = saveSettings;
  $('#alias-add').onclick = () => aliasRow().querySelector('input').focus();
  settingsPanel.addEventListener('keydown', event => {
    if (event.key === 'Enter' && event.target instanceof HTMLInputElement) {
      event.preventDefault();
      saveSettings();
    }
  });

  document.addEventListener('keydown', event => {
    if (logSection.hidden || event.ctrlKey || event.metaKey || event.altKey) return;
    if (event.key === 'Escape' && isSettingsOpen()) {
      event.preventDefault();
      closeSettings();
      return;
    }
    if (isSettingsOpen()) return;
    const activeTag = document.activeElement?.tagName;
    const inField = activeTag === 'INPUT' || activeTag === 'TEXTAREA' || activeTag === 'SELECT';

    if (event.key === 'Escape' && isInspectorOpen() && !inField) {
      event.preventDefault();
      closeInspector();
      return;
    }

    if (inField) return;
    if (event.key === '/') {
      event.preventDefault();
      setTimeout(() => $('#query').focus(), 0);
    } else if (event.key === 'r' || event.key === 'R') {
      event.preventDefault();
      triggerReload();
    } else if (event.key === 'p' || event.key === 'P') {
      event.preventDefault();
      setPaused(!paused);
    } else if (event.key === 'ArrowDown' || event.key === 'j' || event.key === 'ArrowUp' || event.key === 'k') {
      const delta = (event.key === 'ArrowDown' || event.key === 'j') ? 1 : -1;
      if (isInspectorOpen()) {
        event.preventDefault();
        stepDetail(delta);
        return;
      }
      const trs = Array.from(document.querySelectorAll('tbody tr'));
      if (!trs.length) return;
      event.preventDefault();
      const currentIdx = trs.indexOf(document.activeElement);
      const nextIdx = currentIdx < 0 ? (delta > 0 ? 0 : trs.length - 1) : Math.max(0, Math.min(trs.length - 1, currentIdx + delta));
      trs[nextIdx].focus();
    }
  });

  document.addEventListener('visibilitychange', () => { if (snapshot) schedule(); });
  window.addEventListener('storage', event => {
    if (remembered && event.storageArea === localStorage &&
        (event.key === null || (event.key === storageKey && event.newValue !== key))) {
      clearPage('已保存的密钥已在其他页面更改或清除，请重新连接。');
    }
  });
  window.addEventListener('pagehide', () => {
    parentThemeObserver?.disconnect();
    parentThemeObserver = null;
    colorScheme.removeEventListener?.('change', onSchemeChange);
    clearPage();
  });
  window.addEventListener('pageshow', event => { if (event.persisted) restoreKey(); });
  restoreKey();
})();
