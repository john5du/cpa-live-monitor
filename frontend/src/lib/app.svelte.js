import {setClockNow} from './clock.svelte.js';
import {showToast} from './toast.svelte.js';
import {tick as nextTick} from 'svelte';

export const pageLimit = 50;
export const statusTabs = ['all', 'active', 'succeeded', 'failed'];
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
  retryVisible: false,
  hint: '',
  storageWarning: false,
  forgetFailed: false,
  snapshot: null,
  accounts: {},
  hosts: {},
  query: '',
  currentStatus: 'all',
  sessionFilter: null,
  offset: 0,
  paused: false,
  clearing: false,
  clearError: '',
  warning: '',
  detailWarning: '',
  selected: '',
  inspectorOpen: false,
  detail: null,
  price: {message: '', models: 0, success: false, busy: false},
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
  app.currentStatus = statusTabs.includes(value) || moreStatuses.has(value) ? value : 'all';
  app.offset = 0;
  resetListScroll = true;
  if (triggerPoll) schedule(true);
}

export function resetFilters() {
  app.query = '';
  app.sessionFilter = null;
  setStatus('all', false);
  schedule(true);
}

// 会话筛选只传本轮 Store 生成的 24 位十六进制内部键，不把原始会话 ID 放进 URL。
export function setSessionFilter(filter) {
  if (!filter || typeof filter.key !== 'string' || !/^[0-9a-f]{24}$/.test(filter.key)) return;
  app.sessionFilter = {key: filter.key, label: String(filter.label || ''), inferred: !!filter.inferred};
  app.offset = 0;
  resetListScroll = true;
  schedule(true);
}

export function clearSessionFilter() {
  if (!app.sessionFilter) return;
  app.sessionFilter = null;
  app.offset = 0;
  resetListScroll = true;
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
  // 刚应用或清除筛选就关闭抽屉时，暂停状态下也要完成这次列表刷新。
  schedule(resetListScroll);
  // 先归还焦点，再等退场结束清空内容。快速重开时保留新的详情。
  const closingDetail = app.detail;
  await nextTick();
  if (app.inspectorOpen || !app.snapshot) return;
  const target = row?.isConnected ? row : document.getElementById('clear-session-filter') || document.getElementById('query');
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
  app.warning = data.dropped ? 'dropped' : '';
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
    showToast('cleared');
  } catch (error) {
    if (version !== generation) return;
    if (error === 401 || error === 403) {
      viewer = '';
      lock('authFailed');
    } else if (error === 410) {
      viewer = '';
      resetDirectory();
      app.clearError = 'clearExpired';
    } else {
      app.clearError = 'clearFailed';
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

function priceMessage(message, success = false, models = 0) {
  clearTimeout(priceTimer);
  app.price.message = message;
  app.price.models = models;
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
    if (!Number.isSafeInteger(models) || models <= 0) throw new Error('Invalid price list');
    priceMessage('pricesUpdated', true, models);
  } catch (error) {
    if (priceController !== current) return;
    if (error === 401 || error === 403) {
      viewer = '';
      lock('authFailed');
    } else if (error === 409) {
      priceMessage('priceConflict');
    } else if (error === 500) {
      priceMessage('priceSaveFailed');
    } else {
      priceMessage(error === 502 ? 'priceFetchFailed' : 'priceUnknown');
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
  lock('authFailed');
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
      ? 'aliasHint'
      : 'manualAliasHint';
    if (data?.migration_pending) {
      app.settings.hint = 'migrationPending';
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
    if (!source) return {error: 'missingSource', field: `source-${i}`};
    if (!target) return {error: 'missingTarget', field: `target-${i}`};
    if (source === target) return {error: 'sameModel', field: `target-${i}`};
    if (Object.hasOwn(aliases, source)) return {error: 'duplicateSource', field: `source-${i}`};
    aliases[source] = target;
  }
  if (Object.keys(aliases).length > 256) return {error: 'tooManyAliases'};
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
    priceMessage('aliasesSaved', true);
  } catch (error) {
    if (settingsController !== current) return;
    app.settings.saving = false;
    if (error === 401 || error === 403) {
      closeSettings(false);
      onSettingsAuthError();
    } else if (error === 400) {
      app.settings.status = 'invalidSettings';
    } else if (error === 500) {
      app.settings.status = 'settingsWriteFailed';
    } else {
      app.settings.status = 'saveFailed';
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
  app.storageWarning = false;
  app.rememberChecked = false;
  app.hint = message;
  app.forgetFailed = false;
  app.keyInput = '';
  app.query = '';
  app.sessionFilter = null;
  setStatus('all', false);
  setPaused(false);
}

export function lock(message = '') {
  let forgetFailed = false;
  if (app.remembered) {
    try {
      if (localStorage.getItem(storageKey) === app.key) localStorage.removeItem(storageKey);
    } catch {
      forgetFailed = true;
    }
  }
  clearPage(message);
  app.forgetFailed = forgetFailed;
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
  app.retryVisible = false;
  schedule(true);
}

export function submitAuth() {
  app.forgetFailed = false;
  if (!window.isSecureContext) {
    clearPage('secureContext');
    return;
  }
  app.key = app.keyInput.trim();
  app.keyInput = '';
  if (!app.key) {
    app.hint = 'keyRequired';
    focusAfterRender('#key');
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
      app.warning = 'unsafeSearch';
      if (app.selected) app.detail = {kind: 'error', message: 'invalidSearch', retry: false};
    }
    if (joining || heartbeat || unsafeSearch) {
      if (joining) viewer = crypto.randomUUID().replaceAll('-', '');
      await api('watch', {viewer}, {method: joining ? 'POST' : 'PUT', signal});
      if (version !== generation || heartbeat || unsafeSearch) return;
    }
    const params = {viewer, status: app.currentStatus, q: search, offset: app.offset, limit: pageLimit};
    if (app.sessionFilter?.key) params.session_key = app.sessionFilter.key;
    if (app.selected) params.detail = app.selected;
    const age = performance.now() - accountsAt;
    const missing = app.snapshot?.items.some(r => r.account && !Object.hasOwn(app.accounts, r.account));
    if (joining || !Object.keys(app.accounts).length || app.offset !== accountsOffset || age >= 30000 || (missing && age >= 5000)) {
      params.accounts = 1;
    }
    const data = await api('requests', params, {signal});
    if (version !== generation) return;
    if (!Array.isArray(data?.items)) throw new Error('Invalid request list');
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
      lock('authFailed');
      return;
    }
    if (error === 410 && !joining && !readingDetail && app.snapshot) {
      resetDirectory();
      // 重新加入监听会换用新记录库（HMAC 盐不同），旧的会话内部键不再匹配。
      app.sessionFilter = null;
      viewer = '';
      timer = setTimeout(poll, 0, heartbeat);
      return;
    }
    if (!app.snapshot) {
      leave();
      if (app.remembered) {
        app.retryVisible = true;
      } else {
        clearPage('readFailed');
      }
      return;
    }
    if (readingDetail && error === 404) {
      app.detail = {kind: 'error', message: 'expired', retry: false};
      app.detailWarning = '';
      app.selected = '';
    } else {
      if (!readingDetail) app.warning = 'staleList';
      if (app.selected && app.detail?.kind === 'ready') {
        app.detailWarning = 'staleDetail';
      } else if (app.selected && !unsafeSearch) {
        app.detail = {kind: 'error', message: 'detailFailed', retry: true};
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
    clearPage('keyChanged');
  }
}

export function handlePageHide() {
  clearPage();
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
