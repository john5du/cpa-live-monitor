import {number, statuses} from './format.js';
import {setClockNow} from './clock.svelte.js';
import {showToast} from './toast.svelte.js';
import {tick as nextTick} from 'svelte';

export const pageLimit = 50;
export const moreStatuses = new Set(['rejected', 'canceled', 'unknown']);

const storageKey = 'cpa-live-monitor.managementKey';
const heartbeatInterval = 15000;

export const app = $state({
  key: '',
  keyInput: '',
  rememberChecked: false,
  rememberVisible: true,
  remembered: false,
  formBusy: false,
  restoreVisible: false,
  restoreStatus: '正在自动连接…',
  retryVisible: false,
  hint: '',
  storageWarning: false,
  snapshot: null,
  accounts: {},
  hosts: {},
  query: '',
  currentStatus: 'all',
  offset: 0,
  paused: false,
  clearing: false,
  clearError: '',
  warning: '',
  detailWarning: '',
  selected: '',
  inspectorOpen: false,
  detail: null,
  price: {message: '', success: false, busy: false},
  settings: {
    open: false,
    loading: false,
    loadError: false,
    rows: [],
    hint: '',
    cloudModels: [],
    status: '',
    saving: false,
    invalidField: ''
  }
});

let viewer = '';
let timer;
let spinTimer;
let controller;
let generation = 0;
// 账号目录与主机名只在本页内存中使用，重新加入监听时不复用旧映射。
let accountsAt = 0;
let accountsOffset = 0;
let received = 0;
let priceController;
let priceTimer;
let settingsController;
let resetListScroll = false;
let detailOpener = null;

function tick() {
  if (!app.snapshot || document.hidden) return;
  setClockNow(app.snapshot.server_time_ms + Math.round(performance.now() - received));
}
setInterval(tick, 200);

export function setStatus(value, triggerPoll = true) {
  app.currentStatus = statuses[value] ? value : 'all';
  app.offset = 0;
  resetListScroll = true;
  if (triggerPoll) schedule(true);
}

export function resetFilters() {
  app.query = '';
  setStatus('all', false);
  schedule(true);
}

export function onQueryInput(value) {
  app.query = value;
  app.offset = 0;
  resetListScroll = true;
  schedule(true, 250);
}

export function clearQuery() {
  app.query = '';
  app.offset = 0;
  resetListScroll = true;
  schedule(true);
}

export function toggleActiveFilter() {
  setStatus(app.currentStatus === 'active' ? 'all' : 'active', true);
}

function focusAfterRender(selector) {
  nextTick().then(() => document.querySelector(selector)?.focus({preventScroll: true}));
}

export function openDetail(id, opener) {
  if (opener) detailOpener = opener;
  const moveFocus = !app.inspectorOpen || app.detail?.kind === 'error';
  app.selected = id;
  app.inspectorOpen = true;
  if (moveFocus) focusAfterRender('#dismiss');
  accountsAt = -Infinity; // 新打开的详情可能包含列表里看不到的重试账号。
  app.detailWarning = '';
  // 列表行包含同一请求的摘要，先用它切换内容，避免快速翻看时闪过整页骨架。
  app.detail = {kind: 'loading', data: app.snapshot?.items.find(row => row.id === id)};
  const el = document.getElementById('detail');
  if (el) el.scrollTop = 0;
  schedule(true);
}

export async function closeInspector(keepPoll = true) {
  const wasOpen = app.inspectorOpen;
  const row = detailOpener;
  detailOpener = null;
  app.inspectorOpen = false;
  app.selected = '';
  app.detailWarning = '';
  if (!wasOpen || !keepPoll) {
    app.detail = null;
    return;
  }
  schedule();
  // 先归还焦点，再等退场结束清空内容。快速重开时保留新的详情。
  const closingDetail = app.detail;
  await nextTick();
  if (app.inspectorOpen || !app.snapshot) return;
  const target = row?.isConnected ? row : document.getElementById('query');
  target?.focus({preventScroll: true});
  const panel = document.getElementById('inspector');
  await Promise.allSettled(panel.getAnimations().map(animation => animation.finished));
  if (app.detail === closingDetail) app.detail = null;
}

export function stepDetail(delta) {
  const ids = app.snapshot?.items.map(r => r.id) ?? [];
  const idx = ids.indexOf(app.selected);
  if (idx < 0) return;
  const nextIdx = idx + delta;
  if (nextIdx < 0 || nextIdx >= ids.length) return;
  openDetail(ids[nextIdx]);
}

export function changeOffset(delta) {
  app.offset = Math.max(0, app.offset + delta);
  resetListScroll = true;
  schedule(true);
}

function render(data) {
  if (data.accounts) {
    app.accounts = {...data.accounts};
    accountsAt = performance.now();
    accountsOffset = app.offset;
    delete data.accounts;
  }
  const hostUpdates = {};
  let refreshHosts = false;
  if (data.hosts && typeof data.hosts === 'object') {
    for (const [ip, host] of Object.entries(data.hosts)) {
      if (!Object.hasOwn(app.hosts, ip) || app.hosts[ip] !== host) {
        hostUpdates[ip] = host;
        refreshHosts = true;
      }
    }
    delete data.hosts;
  }
  if (refreshHosts) app.hosts = {...app.hosts, ...hostUpdates};
  // 只比较同一筛选下的首页。置顶请求结束时可能换位，不能靠 DOM 插入判断新请求。
  if (app.snapshot && !resetListScroll && app.offset === 0) {
    const previous = new Map(app.snapshot.items.map(row => [row.id, row.status]));
    for (const row of data.items) {
      if (!previous.has(row.id)) row.arriving = true;
      else if (previous.get(row.id) === 'active' && row.status !== 'active') row.justEnded = true;
    }
  }
  app.snapshot = data;
  if (resetListScroll) {
    resetListScroll = false;
    document.querySelector('.scroll')?.scrollTo(0, 0);
  }
  received = performance.now();
  app.warning = data.dropped ? `观测容量已达上限，累计丢弃 ${number(data.dropped)} 次事件。` : '';
  tick();
}

async function api(resource, params, options = {}) {
  const {headers, ...rest} = options;
  const res = await fetch('/v0/management/plugins/live-monitor/' + resource + '?' + new URLSearchParams(params), {
    ...rest,
    redirect: 'error',
    cache: 'no-store',
    credentials: 'omit',
    mode: 'same-origin',
    headers: {...headers, Authorization: 'Bearer ' + app.key}
  });
  if (!res.ok) throw res.status;
  if (resource === 'watch') return;
  if (rest.method !== 'DELETE') return res.json();
  if (res.status !== 204) throw res.status;
}

function resetDirectory() {
  app.accounts = {};
  app.hosts = {};
}

export async function clearRecords() {
  if (!app.snapshot || !viewer || app.clearing) return;
  // 清空期间暂停轮询，避免旧列表响应覆盖清空结果。
  invalidate();
  const version = generation;
  const current = new AbortController();
  controller = current;
  app.clearing = true;
  app.clearError = '';
  const timeout = setTimeout(() => current.abort(), 10000);
  try {
    await api('requests', {viewer}, {method: 'DELETE', signal: current.signal});
    if (version !== generation) return;
    app.offset = 0;
    resetListScroll = true;
    resetDirectory();
    app.warning = '';
    app.snapshot = {server_time_ms: app.snapshot.server_time_ms, active_count: 0, total: 0, dropped: 0, items: []};
    document.getElementById('clear-dialog').close();
    showToast('已清空全部记录');
  } catch (error) {
    if (version !== generation) return;
    if (error === 401 || error === 403) {
      viewer = '';
      lock('认证失败或已失效，请重新输入管理密钥。');
    } else if (error === 410) {
      viewer = '';
      resetDirectory();
      app.clearError = '监听已过期，未清空记录。请重新查看列表后再试。';
    } else {
      app.clearError = '未能确认清空结果，请刷新列表后再试。';
    }
  } finally {
    clearTimeout(timeout);
    if (version === generation) {
      app.clearing = false;
      schedule(!viewer);
    }
  }
}

function leave() {
  if (!viewer) return;
  api('watch', {viewer}, {method: 'DELETE', keepalive: true}).catch(() => {});
  viewer = '';
}

function priceBusy(busy) {
  app.price.busy = busy;
}

function priceMessage(message, success = false) {
  clearTimeout(priceTimer);
  app.price.message = message;
  app.price.success = success;
  if (message) priceTimer = setTimeout(() => priceMessage(''), 6000);
}

export async function updatePrices() {
  if (!app.key || !app.snapshot || priceController) return;
  const current = new AbortController();
  priceController = current;
  priceMessage('');
  priceBusy(true);
  const timeout = setTimeout(() => current.abort(), 20000);
  try {
    const {models} = await api('prices', {}, {method: 'POST', signal: current.signal});
    if (priceController !== current) return;
    if (!Number.isSafeInteger(models) || models <= 0) throw new Error('无效价表');
    priceMessage(`已更新并保存 ${number(models)} 个模型的价格，仅用于后续用量。`, true);
  } catch (error) {
    if (priceController !== current) return;
    if (error === 401 || error === 403) {
      viewer = '';
      lock('认证失败或已失效，请重新输入管理密钥。');
    } else if (error === 409) {
      priceMessage('价格正在更新或设置已更改，请稍后重试。');
    } else if (error === 500) {
      priceMessage('价表保存失败，仍使用原价表。请检查 CPA 设置目录的写入权限和可用空间。');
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
}

function resetPricing() {
  priceController?.abort();
  priceController = null;
  priceBusy(false);
  priceMessage('');
}

function onSettingsAuthError() {
  lock('认证失败或已失效，请重新输入管理密钥。');
}

export function closeSettings(restoreFocus = true) {
  settingsController?.abort();
  settingsController = null;
  app.settings.open = false;
  app.settings.saving = false;
  if (restoreFocus && app.snapshot) focusAfterRender('#open-settings');
}

export async function openSettings() {
  if (!app.key || !app.snapshot) return;
  settingsController?.abort();
  app.settings.saving = false;
  clearSettingsError();
  app.settings.open = true;
  focusAfterRender('#settings-close');
  app.settings.loading = true;
  app.settings.loadError = false;
  app.settings.rows = [];
  app.settings.hint = '';
  app.settings.cloudModels = [];
  const current = new AbortController();
  settingsController = current;
  try {
    const data = await api('settings', {}, {signal: current.signal});
    if (settingsController !== current) return;
    const models = Array.isArray(data?.cloud_models) ? data.cloud_models.filter(m => typeof m === 'string') : [];
    app.settings.cloudModels = models;
    app.settings.hint = models.length
      ? '计价模型可从 Models.dev 列表选择，也可以手动输入。'
      : '可手动输入计价模型，或先在工具栏点击「更新价格」获取列表。';
    if (data?.migration_pending) {
      app.settings.hint = '旧版别名尚未迁移。请检查设置目录的写入权限并重新保存。';
    }
    const aliases = data?.price_aliases && typeof data.price_aliases === 'object' ? data.price_aliases : {};
    const entries = Object.entries(aliases);
    app.settings.rows = entries.length
      ? entries.map(([source, target]) => ({source: String(source), target: String(target)}))
      : [{source: '', target: ''}];
    app.settings.loading = false;
    await nextTick();
    if (app.settings.open && !matchMedia('(pointer: coarse)').matches) {
      document.querySelector('#alias-list input')?.focus();
    }
  } catch (error) {
    if (settingsController !== current) return;
    settingsController = null;
    if (error === 401 || error === 403) {
      closeSettings(false);
      onSettingsAuthError();
      return;
    }
    app.settings.loading = false;
    app.settings.loadError = true;
  }
}

export async function addAlias() {
  app.settings.rows.push({source: '', target: ''});
  await nextTick();
  const inputs = document.querySelectorAll('#alias-list .alias-row input');
  inputs[inputs.length - 2]?.focus();
}

export function clearSettingsError() {
  app.settings.status = '';
  app.settings.invalidField = '';
}

export async function removeAlias(index) {
  app.settings.rows.splice(index, 1);
  if (!app.settings.rows.length) {
    app.settings.rows.push({source: '', target: ''});
  }
  clearSettingsError();
  await nextTick();
  const next = Math.min(index, app.settings.rows.length - 1);
  document.getElementById(`source-${next}`)?.focus();
}

function collectAliases() {
  const aliases = Object.create(null);
  for (const [i, row] of app.settings.rows.entries()) {
    const source = row.source.trim();
    const target = row.target.trim();
    if (!source && !target) continue;
    if (!source) return {error: '请填写原模型。', field: `source-${i}`};
    if (!target) return {error: '请填写计价模型。', field: `target-${i}`};
    if (source === target) return {error: '计价模型不能与原模型相同。', field: `target-${i}`};
    if (Object.hasOwn(aliases, source)) return {error: '该原模型已配置，请勿重复添加。', field: `source-${i}`};
    aliases[source] = target;
  }
  if (Object.keys(aliases).length > 256) return {error: '计费别名最多 256 条。'};
  return {aliases};
}

export async function saveSettings() {
  if (!app.settings.open || app.settings.loading || app.settings.loadError || app.settings.saving) return;
  const {aliases, error: invalid, field} = collectAliases();
  if (invalid) {
    app.settings.status = invalid;
    app.settings.invalidField = field || '';
    if (field) document.getElementById(field)?.focus();
    return;
  }
  app.settings.saving = true;
  clearSettingsError();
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
    closeSettings();
    priceMessage('计费别名已保存，仅用于之后收到的用量。', true);
  } catch (error) {
    if (settingsController !== current) return;
    app.settings.saving = false;
    if (error === 401 || error === 403) {
      closeSettings(false);
      onSettingsAuthError();
    } else if (error === 400) {
      app.settings.status = '设置无效：请检查模型名、重复项或循环别名。';
    } else if (error === 500) {
      app.settings.status = '保存失败：请检查 CPA 是否有权限写入设置文件。';
    } else {
      app.settings.status = '保存失败，请稍后重试。';
    }
  }
}

function resetSettings() {
  closeSettings(false);
  app.settings.rows = [];
  app.settings.status = '';
  app.settings.loading = false;
  app.settings.loadError = false;
  app.settings.hint = '';
  app.settings.cloudModels = [];
}

function rememberKey() {
  try {
    localStorage.setItem(storageKey, app.key);
    app.remembered = true;
  } catch {
    app.storageWarning = true;
  }
}

function clearPage(message = '') {
  invalidate();
  app.clearing = false;
  app.clearError = '';
  resetPricing();
  leave();
  app.key = '';
  app.remembered = false;
  app.snapshot = null;
  resetDirectory();
  resetSettings();
  closeInspector(false);
  app.warning = '';
  app.formBusy = false;
  app.restoreVisible = false;
  app.retryVisible = false;
  app.restoreStatus = '正在自动连接…';
  app.storageWarning = false;
  app.rememberChecked = false;
  app.hint = message;
  app.keyInput = '';
  app.query = '';
  setStatus('all', false);
  setPaused(false);
}

export function lock(message = '') {
  if (app.remembered) {
    try {
      if (localStorage.getItem(storageKey) === app.key) localStorage.removeItem(storageKey);
    } catch {
      message += '无法清除已保存的密钥，请在浏览器中清除此网站的数据。';
    }
  }
  clearPage(message);
}

export function restoreKey() {
  if (!window.isSecureContext) return;
  let stored;
  try {
    stored = localStorage.getItem(storageKey) || '';
  } catch {
    app.rememberVisible = false;
    return;
  }
  if (!stored) return;
  app.key = stored;
  app.remembered = true;
  app.formVisible = false;
  app.restoreVisible = true;
  app.restoreStatus = '正在自动连接…';
  app.retryVisible = false;
  schedule(true);
}

export function submitAuth() {
  if (!window.isSecureContext) {
    clearPage('请通过 HTTPS 或本机回环地址访问。');
    return;
  }
  app.key = app.keyInput.trim();
  app.keyInput = '';
  if (!app.key) {
    app.hint = '请输入管理密钥。';
    return;
  }
  app.formBusy = true;
  app.hint = '';
  schedule(true);
}

export function retryConnect() {
  schedule(true);
}

export function setPaused(value) {
  app.paused = value;
  schedule(app.detail?.kind === 'loading');
}

export function triggerReload() {
  const btn = document.getElementById('reload');
  if (btn) {
    btn.classList.remove('spinning');
    void btn.offsetWidth;
    btn.classList.add('spinning');
  }
  clearTimeout(spinTimer);
  spinTimer = setTimeout(() => document.getElementById('reload')?.classList.remove('spinning'), 600);
  schedule(true);
}

function invalidate() {
  generation++;
  clearTimeout(timer);
  controller?.abort();
}

function schedule(manual = false, delay = 0) {
  if (app.clearing) return;
  invalidate();
  if (!app.key) return;
  const heartbeat = !!app.snapshot && (document.hidden || (app.paused && !manual));
  timer = setTimeout(poll, heartbeat ? heartbeatInterval : delay, heartbeat);
}

async function poll(heartbeat) {
  const version = generation;
  const firstRead = !app.snapshot;
  const joining = !viewer;
  if (app.remembered && firstRead) {
    app.restoreStatus = '正在自动连接…';
    app.retryVisible = false;
  }
  let readingDetail = false;
  const current = new AbortController();
  controller = current;
  const timeout = setTimeout(() => current.abort(), 10000);
  const {signal} = current;
  const search = app.query.trim();
  const unsafeSearch = search && (search === app.key || /@|:\/\/|sk-|bearer|secret|github_pat_|[a-z0-9]{32,}/i.test(search));
  try {
    if (unsafeSearch) {
      app.warning = '请使用模型、供应商、账号索引或 IP 搜索，不要输入邮箱或密钥。';
      if (app.selected) app.detail = {kind: 'error', message: '请先清除无效的搜索词，再查看详情。', retry: false};
    }
    if (joining || heartbeat || unsafeSearch) {
      if (joining) viewer = crypto.randomUUID().replaceAll('-', '');
      await api('watch', {viewer}, {method: joining ? 'POST' : 'PUT', signal});
      if (version !== generation || heartbeat || unsafeSearch) return;
    }
    const params = {viewer, status: app.currentStatus, q: search, offset: app.offset, limit: pageLimit};
    if (app.selected) params.detail = app.selected;
    const age = performance.now() - accountsAt;
    const missing = app.snapshot?.items.some(r => r.account && !Object.hasOwn(app.accounts, r.account));
    if (joining || !Object.keys(app.accounts).length || app.offset !== accountsOffset || age >= 30000 || (missing && age >= 5000)) {
      params.accounts = 1;
    }
    const data = await api('requests', params, {signal});
    if (version !== generation) return;
    if (!Array.isArray(data?.items)) throw new Error('列表响应无效');
    if (app.offset && app.offset >= data.total) {
      app.offset = 0;
      resetListScroll = true;
      schedule(true);
      return;
    }
    render(data);
    if (firstRead && !app.remembered && app.rememberChecked) rememberKey();
    if (app.selected) {
      readingDetail = true;
      const d = await api('detail', {id: app.selected}, {signal});
      if (version !== generation) return;
      app.detailWarning = '';
      app.detail = {kind: 'ready', data: d};
      tick();
    }
  } catch (error) {
    if (version !== generation) return;
    if (error === 401 || error === 403) {
      viewer = '';
      lock('认证失败或已失效，请重新输入管理密钥。');
      return;
    }
    if (error === 410 && !joining && !readingDetail && app.snapshot) {
      resetDirectory();
      viewer = '';
      timer = setTimeout(poll, 0, heartbeat);
      return;
    }
    if (!app.snapshot) {
      leave();
      if (app.remembered) {
        app.restoreStatus = '自动连接失败，请检查网络或管理接口后重试。';
        app.retryVisible = true;
      } else {
        clearPage('读取失败，请检查管理接口后重试。');
      }
      return;
    }
    if (readingDetail && error === 404) {
      app.detail = {kind: 'error', message: '这条请求记录已过期。', retry: false};
      app.detailWarning = '';
      app.selected = '';
    } else {
      if (!readingDetail) app.warning = '读取失败，当前显示的快照可能已过期。';
      if (app.selected && app.detail?.kind === 'ready') {
        app.detailWarning = '刷新失败，当前显示上一次读取的详情。';
      } else if (app.selected && !unsafeSearch) {
        app.detail = {kind: 'error', message: '未能读取请求详情，请检查连接后重试。', retry: true};
      }
    }
  } finally {
    clearTimeout(timeout);
    if (version === generation && app.snapshot && viewer) schedule(false, unsafeSearch ? heartbeatInterval : 1000);
  }
}

export function handleVisibilityChange() {
  if (app.snapshot) schedule(app.detail?.kind === 'loading');
}

export function handleStorage(event) {
  if (app.remembered && event.storageArea === localStorage &&
      (event.key === null || (event.key === storageKey && event.newValue !== app.key))) {
    clearPage('已保存的密钥已在其他页面更改或清除，请重新连接。');
  }
}

export function handlePageHide() {
  clearPage();
}

export function handlePageShow(event) {
  if (event.persisted) restoreKey();
}

export function handleKeydown(event) {
  if (!app.snapshot || event.isComposing || event.ctrlKey || event.metaKey || event.altKey) return;
  if (document.getElementById('clear-dialog')?.open) return;
  if (event.key === 'Tab' && (app.settings.open || app.inspectorOpen)) {
    const dialog = document.getElementById(app.settings.open ? 'settings' : 'inspector');
    const controls = dialog.querySelectorAll('button:enabled, input:enabled, [tabindex="0"]');
    const first = controls[0], last = controls[controls.length - 1];
    if (document.activeElement === (event.shiftKey ? first : last) || !dialog.contains(document.activeElement)) {
      event.preventDefault();
      (event.shiftKey ? last : first)?.focus();
    }
    return;
  }
  if (event.key === 'Escape' && app.settings.open) {
    event.preventDefault();
    closeSettings();
    return;
  }
  if (app.settings.open) return;
  const activeTag = document.activeElement?.tagName;
  const inField = activeTag === 'INPUT' || activeTag === 'TEXTAREA' || activeTag === 'SELECT';

  if (event.key === 'Escape' && app.inspectorOpen && !inField) {
    event.preventDefault();
    closeInspector();
    return;
  }

  if (inField) return;
  if (event.key === '/' && !app.inspectorOpen) {
    event.preventDefault();
    setTimeout(() => document.getElementById('query')?.focus(), 0);
  } else if (event.key === 'r' || event.key === 'R') {
    event.preventDefault();
    triggerReload();
  } else if (event.key === 'p' || event.key === 'P') {
    event.preventDefault();
    setPaused(!app.paused);
  } else if (event.key === 'ArrowDown' || event.key === 'j' || event.key === 'ArrowUp' || event.key === 'k') {
    const delta = (event.key === 'ArrowDown' || event.key === 'j') ? 1 : -1;
    if (app.inspectorOpen) {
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
}
