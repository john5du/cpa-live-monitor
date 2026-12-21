'use strict';
(() => {
  const embedded = window.self !== window.top;
  document.documentElement.classList.toggle('embedded', embedded);
  const $ = selector => document.querySelector(selector);
  const dialog = $('dialog');
  const statuses = Object.fromEntries(Array.from($('#status').options, o => [o.value, o.text]));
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

  function node(tag, text, css) {
    const el = document.createElement(tag);
    if (text != null) el.textContent = text;
    if (css) el.className = css;
    return el;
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
      // CPA 宿主浅色（骨白羊皮纸）为移除 data-theme 属性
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
  function cacheRate(el, rate) {
    setMetric(el, percent(rate));
    if (rate == null) delete el.dataset.hit;
    else el.dataset.hit = rate >= 0.8 ? 'high' : rate >= 0.5 ? 'mid' : 'low';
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

  function badge(item) {
    const el = node('span', statuses[item.status] || '未知', `badge ${item.status}`);
    if (item.stream) el.append(' · 流式');
    return el;
  }
  function codeBadge(code, prefix = '') {
    const tone = code >= 200 && code < 300 ? 'code-ok' : code >= 400 && code < 500 ? 'code-warn' : code >= 500 ? 'code-err' : '';
    return node('span', prefix + code, tone ? `code ${tone}` : 'code');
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
  function hasActiveFilters() {
    return $('#status').value !== 'all' || $('#query').value.trim().length > 0;
  }
  function syncFilterControls() {
    const hasValue = $('#query').value.length > 0;
    $('#clear-query').hidden = !hasValue;
    $('.search').classList.toggle('has-value', hasValue);
    $('#reset-filters').hidden = !hasActiveFilters();
  }
  function resetFilters() {
    $('#query').value = '';
    $('#status').value = 'all';
    offset = 0;
    syncFilterControls();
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
  function openDetail(id) {
    selected = id;
    accountsAt = -Infinity; // 新打开的详情可能包含列表里看不到的重试账号。
    highlight();
    syncDetailNav();
    $('#detail').replaceChildren(node('p', '正在读取详情…', 'detail-loading'));
    $('#detail-warning').textContent = '';
    if (!dialog.open) dialog.showModal();
    dialog.scrollTop = 0;
    $('#detail').scrollTop = 0;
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
    tr.className = r.status === 'active' ? 'live' : '';
    cells[0].textContent = time(r.started_ms);
    cells[0].title = new Date(r.started_ms).toLocaleString('zh-CN');
    modelCell(cells[1], r.requested_model, r.model, m?.effort || r.effort);
    accountCell(cells[2], r);
    ipCell(cells[3], r);
    cells[4].replaceChildren(badge(r));
    if (r.code != null) cells[4].append(codeBadge(r.code));
    elapsed(cells[5], r);
    setMetric(cells[6], duration(m?.ttft_ms));
    setMetric(cells[7], number(m?.input));
    setMetric(cells[8], number(m?.output));
    setMetric(cells[9], number(m?.cache_read));
    cacheRate(cells[10], m?.cache_rate);
    setMetric(cells[11], money(m?.cost_usd?.total));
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
    $('#log').hidden = $('#active').hidden = $('#logout').hidden = $('#fresh').hidden = false;
    const activeEl = $('#active');
    activeEl.textContent = `${data.active_count} 进行中`;
    activeEl.classList.toggle('has-live', data.active_count > 0);
    const filteringActive = $('#status').value === 'active';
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
    const box = $('#detail'), m = d.metrics;
    const hero = node('div', null, 'detail-hero');
    const head = node('div', null, 'summary');
    head.append(badge(d));
    if (d.code != null) head.append(codeBadge(d.code, 'HTTP '));
    const eff = m?.effort || d.effort;
    const modelWrap = node('div', null, 'detail-model');
    modelWrap.append(node('h2', d.requested_model || '—', 'mono'));
    const effTag = effortBadge(eff);
    if (effTag) modelWrap.append(effTag);
    hero.append(head, modelWrap);
    if (d.model && d.model !== d.requested_model) {
      hero.append(node('p', `→ ${d.model}`, 'detail-rewrite mono'));
    }

    function addRow(dl, label, value, mono = false) {
      const row = node('div');
      const hasVal = value != null && value !== '' && value !== '—';
      const dd = node('dd', hasVal ? value : '—', hasVal ? (mono ? 'mono' : '') : 'empty-val');
      row.append(node('dt', label), dd);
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
    metricSec.append(node('h3', '延迟与用量'));
    const pairGrid = node('div', null, 'metric-pair');
    const totalCard = node('div', null, d.status === 'active' ? 'metric-card is-live' : 'metric-card');
    totalCard.append(node('span', '总耗时', 'metric-label'));
    const totalVal = node('span', '—', 'metric-value');
    elapsed(totalVal, d);
    totalCard.append(totalVal);

    const ttftCard = node('div', null, 'metric-card');
    ttftCard.append(node('span', '首 Token 延迟', 'metric-label'));
    const ttftVal = node('span', '—', 'metric-value');
    setMetric(ttftVal, duration(m?.ttft_ms));
    ttftCard.append(ttftVal);
    pairGrid.append(totalCard, ttftCard);

    const tokensGroup = node('div', null, 'detail-group');
    const tokens = node('dl', null, 'metrics-grid');
    addRow(tokens, '输入 Token', number(m?.input), true);
    addRow(tokens, '输出 Token', number(m?.output), true);
    addRow(tokens, '缓存读取', number(m?.cache_read), true);
    addRow(tokens, '缓存写入', number(m?.cache_write), true);
    addRow(tokens, '推理 Token', number(m?.reasoning), true);
    cacheRate(addRow(tokens, '缓存命中率'), m?.cache_rate);
    tokensGroup.append(tokens);
    metricSec.append(pairGrid, tokensGroup);

    if (!m) metricSec.append(node('p', '尚无可唯一关联的用量，缺失字段以 — 表示。', 'notice'));
    if (m && m.inferred) metricSec.append(node('p', '已按请求追踪与账号唯一关联用量。', 'notice'));
    if (d.incomplete) metricSec.append(node('p', '部分事件缺失或无法唯一关联。', 'notice warn'));

    const cost = m?.cost_usd;
    const costSec = node('section', null, 'detail-section');
    const costHead = node('h3', '预估成本', 'cost-head');
    costHead.append(node('span', money(cost?.total), cost ? 'mono' : 'empty-val'));
    costSec.append(costHead);
    if (cost) {
      const costs = node('dl', null, 'detail-group cost-list');
      addRow(costs, '普通输入', money(cost.input), true);
      addRow(costs, '缓存读取', money(cost.cache_read), true);
      addRow(costs, '缓存写入', money(cost.cache_write), true);
      addRow(costs, '输出', money(cost.output), true);
      const source = cost.custom ? '自定义单价' : cost.cloud ? ' Models.dev 单价' : '内置标准 API 单价';
      const scope = d.attempts?.length > 1 ? '仅计最后一次尝试。' : '';
      costSec.append(costs, node('p', `${scope}按${source}估算文本 Token 费用（美元），非实际扣费。`, 'timeline-foot'));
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

  async function api(resource, params, options) {
    const res = await fetch('/v0/management/plugins/live-monitor/' + resource + '?' + new URLSearchParams(params), {
      ...options, redirect:'error', cache:'no-store', credentials:'omit', mode:'same-origin',
      headers:{Authorization:'Bearer ' + key}
    });
    if (!res.ok) throw res.status;
    if (resource !== 'watch') return res.json();
  }
  function leave() {
    if (!viewer) return;
    // 独立于列表的取消信号；浏览器未送达时由服务端超时清理。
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
    // 正常轮询顺带续期；暂停或切到后台时只发轻量心跳，不读取列表或详情。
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
    // 搜索词会进入管理接口 URL，阻止意外粘贴凭据、邮箱或网址，但仍保持续期。
    const unsafeSearch = search && (search === key || /@|:\/\/|sk-|bearer|secret|github_pat_|[a-z0-9]{32,}/i.test(search));
    try {
      if (unsafeSearch) warning('请使用模型、供应商、账号索引或 IP 搜索，不要输入邮箱或密钥。');
      if (joining || heartbeat || unsafeSearch) {
        if (joining) viewer = crypto.randomUUID().replaceAll('-', '');
        await api('watch', {viewer}, {method:joining ? 'POST' : 'PUT', signal});
        if (version !== generation || heartbeat || unsafeSearch) return;
      }
      const params = {viewer, status:$('#status').value, q:search, offset, limit};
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
        viewer = ''; // 不再用已被拒绝的凭据发送离开通知。
        lock('认证失败或已失效，请重新输入管理密钥。');
        return;
      }
      if (error === 410 && !joining && !readingDetail && snapshot) {
        // 休眠、断网或插件重载后重新加入；过期的心跳本身不能开启新一轮。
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
    const status = $('#status');
    status.value = status.value === 'active' ? 'all' : 'active';
    offset = 0;
    syncFilterControls();
    schedule(true);
  }
  // 离开页面时退订并清空页面。主动锁定或鉴权失败才删除本插件保存的同一把密钥。
  function clearPage(message = '') {
    invalidate();
    priceController?.abort();
    priceController = null;
    priceBusy(false);
    priceMessage('');
    leave();
    key = selected = '';
    remembered = false;
    snapshot = null;
    accounts.clear();
    hosts.clear();
    orderedIds = [];
    rows.clear(); $('tbody').replaceChildren(); $('#detail').replaceChildren();
    dialog.close();
    for (const id of ['active', 'count', 'page', 'detail-warning', 'detail-position']) $('#' + id).textContent = '';
    $('#detail-position').hidden = true;
    warning('');
    $('#active').classList.remove('has-live', 'is-filtering');
    $('#log').hidden = $('#active').hidden = $('#logout').hidden = $('#fresh').hidden = true;
    $('#restore').hidden = $('#storage-warning').hidden = true;
    $('#auth').hidden = $('form').hidden = false;
    $('form button').disabled = $('#key').disabled = $('#remember').disabled = false;
    $('#remember').checked = false;
    $('#hint').classList.remove('connecting');
    $('#hint').textContent = message;
    $('#key').value = $('#query').value = '';
    $('#status').value = 'all'; offset = 0;
    syncFilterControls();
    syncDetailNav();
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
  $('#reset-filters').onclick = resetFilters;
  $('#empty-reset').onclick = resetFilters;
  $('#status').onchange = () => {
    offset = 0;
    syncFilterControls();
    schedule(true);
  };
  $('#prev').onclick = () => { offset = Math.max(0, offset - limit); schedule(true); };
  $('#nextPage').onclick = () => { offset += limit; schedule(true); };
  $('#detail-prev').onclick = () => stepDetail(-1);
  $('#detail-next').onclick = () => stepDetail(1);
  $('#dismiss').onclick = () => dialog.close();
  dialog.onclose = () => { selected = ''; $('#detail').replaceChildren(); highlight(); syncDetailNav(); schedule(); };
  dialog.onclick = event => { if (event.target === dialog && event.detail > 0 && event.clientX < dialog.getBoundingClientRect().left) dialog.close(); };

  document.addEventListener('keydown', event => {
    if ($('#log').hidden || event.ctrlKey || event.metaKey || event.altKey) return;
    const activeTag = document.activeElement?.tagName;
    const inField = activeTag === 'INPUT' || activeTag === 'TEXTAREA' || activeTag === 'SELECT';

    if (dialog.open) {
      if (event.key === 'ArrowDown' || event.key === 'j') {
        event.preventDefault();
        stepDetail(1);
      } else if (event.key === 'ArrowUp' || event.key === 'k') {
        event.preventDefault();
        stepDetail(-1);
      }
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
      const trs = Array.from(document.querySelectorAll('tbody tr'));
      if (!trs.length) return;
      event.preventDefault();
      const delta = (event.key === 'ArrowDown' || event.key === 'j') ? 1 : -1;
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
