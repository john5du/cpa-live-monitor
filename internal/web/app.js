import {$, $$, icon, node} from './js/dom.js';
import {number, statuses, time} from './js/format.js';
import {setupTheme} from './js/theme.js';
import {fillRow, tick as updateDurations} from './js/render.js';
import {renderDetail} from './js/detail.js';
import {createPricing} from './js/pricing.js';
import {createSettings} from './js/settings.js';

const disposeTheme = setupTheme();

const inspector = $('#inspector');
const backdrop = $('#inspector-backdrop');
const logSection = $('#log');
const statusMore = $('#status-more');
const statusMoreWrap = $('.status-more-wrap');
const statusTabs = $$('.status-tab');
const moreStatuses = new Set(['rejected', 'canceled', 'unknown']);
let currentStatus = 'all';
const limit = 50;
const columns = $('thead tr').cells.length;

let key = '', viewer = '', selected = '', offset = 0, paused = false;
const storageKey = 'cpa-live-monitor.managementKey';
let remembered = false;
let snapshot, received, timer, spinTimer, controller, generation = 0;
let orderedIds = [];
const rows = new Map();
// 账号目录与主机名只在本页内存中使用，重新加入监听时不复用旧映射。
let accounts = new Map(), accountsAt = 0, accountsOffset = 0;
let hosts = new Map();

function tick() {
  if (!snapshot || document.hidden) return;
  const now = snapshot.server_time_ms + Math.round(performance.now() - received);
  updateDurations(now);
}
setInterval(tick, 200);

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
  const btn = node('button', null, 'row-open');
  btn.type = 'button';
  btn.tabIndex = -1;
  btn.setAttribute('aria-label', '查看请求详情');
  btn.append($('#nextPage svg').cloneNode(true));
  tr.lastElementChild.append(btn);
  tr.onclick = () => openDetail(id);
  tr.onkeydown = event => {
    if (event.target !== tr) return;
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
    if (refreshAccounts || refreshHosts || tr.signature !== signature) {
      fillRow(tr, r, accounts, hosts);
      tr.signature = signature;
    }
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

// 价表更新与设置面板独立于列表轮询，只有锁定或离开页面才清理。
const pricing = createPricing({
  api,
  ready: () => !!(key && snapshot),
  onAuthError: () => {
    viewer = '';
    lock('认证失败或已失效，请重新输入管理密钥。');
  }
});
const settings = createSettings({
  api,
  ready: () => !!(key && snapshot),
  onAuthError: () => lock('认证失败或已失效，请重新输入管理密钥。'),
  onSaved: message => pricing.message(message, true)
});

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
      renderDetail($('#detail'), d, accounts, hosts);
      tick();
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
  pricing.reset();
  leave();
  key = '';
  remembered = false;
  snapshot = null;
  accounts.clear();
  hosts.clear();
  orderedIds = [];
  rows.clear(); $('tbody').replaceChildren();
  settings.reset();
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

document.addEventListener('keydown', event => {
  if (logSection.hidden || event.ctrlKey || event.metaKey || event.altKey) return;
  if (event.key === 'Escape' && settings.isOpen()) {
    event.preventDefault();
    settings.close();
    return;
  }
  if (settings.isOpen()) return;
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
  disposeTheme();
  clearPage();
});
window.addEventListener('pageshow', event => { if (event.persisted) restoreKey(); });
restoreKey();
