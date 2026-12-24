import {copyText, node, svgBar, toast} from './dom.js';
import {authTypes, duration, money, number, percent, statuses, time} from './format.js';

export function setMetric(el, formatted) {
  el.textContent = formatted;
  el.classList.toggle('empty-val', formatted === '—');
}

export function hitTone(rate) {
  return rate >= 0.8 ? 'high' : rate >= 0.5 ? 'mid' : 'low';
}

export function cacheRate(el, rate) {
  setMetric(el, percent(rate));
  if (rate == null) delete el.dataset.hit;
  else el.dataset.hit = hitTone(rate);
}

export function elapsed(el, item) {
  if (item.status === 'active') {
    el.dataset.started = item.started_ms;
    el.classList.remove('empty-val');
    el.textContent = duration(item.duration_ms);
  } else {
    delete el.dataset.started;
    setMetric(el, duration(item.duration_ms));
  }
}

export function tick(now) {
  for (const el of document.querySelectorAll('[data-started]')) {
    el.textContent = duration(Math.max(0, now - Number(el.dataset.started)));
    el.classList.remove('empty-val');
  }
}

export function statusPill(item, codePrefix = '') {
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

export function effortBadge(level) {
  if (!level) return null;
  const tone = level === 'xhigh' || level === 'max' ? ' effort-max' : level === 'high' || level === 'medium' ? ' effort-high' : '';
  const el = node('span', level, 'effort' + tone);
  el.title = `思考强度: ${level}`;
  return el;
}

function modelCell(cell, requested, actual, eff) {
  const head = node('div', null, 'model-head');
  if (requested) {
    const copy = node('button', requested, 'model-copy mono');
    copy.type = 'button';
    copy.title = '点击复制模型名';
    copy.setAttribute('aria-label', `复制模型名 ${requested}`);
    copy.onclick = event => {
      event.stopPropagation();
      copyText(requested).then(copied => {
        copy.classList.toggle('is-copied', copied);
        toast(copied ? `已复制模型名：${requested}` : '复制失败，请手动选择模型名');
        if (copied) setTimeout(() => copy.classList.remove('is-copied'), 1200);
      });
    };
    head.append(copy);
  } else {
    head.append(node('span', '—', 'empty-val'));
  }
  const tag = effortBadge(eff);
  if (tag) head.append(tag);
  cell.replaceChildren(head);
  const rewritten = actual && actual !== requested ? '→ ' + actual : '';
  if (rewritten) {
    cell.append(node('span', rewritten, 'sub mono'));
  }
  cell.title = [requested, eff ? `思考强度: ${eff}` : '', rewritten].filter(Boolean).join(' ');
}

export function accountName(info) {
  return info?.email || info?.note || info?.label;
}

function accountCell(cell, r, accounts) {
  const info = accounts.get(r.account);
  const provider = r.provider || info?.provider;
  const type = authTypes[r.metrics?.auth_type || info?.auth_type];
  const main = [provider, type].filter(Boolean).join(' · ');
  const name = accountName(info) || r.account;
  cell.replaceChildren(main ? node('strong', main) : node('span', '—', 'empty-val'));
  if (name) cell.append(node('span', name, 'sub mono account-sub'));
  cell.title = [...new Set([main, name, info?.note, info?.label, r.account].filter(Boolean))].join('\n');
}

function ipCell(cell, r, hosts) {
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

export function fillRow(tr, r, accounts, hosts) {
  const cells = tr.cells, m = r.metrics;
  tr.className = r.status === 'active' ? 'live' : r.status === 'failed' ? 'is-failed' : r.status === 'rejected' ? 'is-rejected' : '';
  cells[0].textContent = time(r.started_ms);
  cells[0].title = new Date(r.started_ms).toLocaleString('zh-CN');
  modelCell(cells[1], r.requested_model, r.model, m?.effort || r.effort);
  accountCell(cells[2], r, accounts);
  ipCell(cells[3], r, hosts);
  cells[4].replaceChildren(statusPill(r));
  latencyCell(cells[5], r);
  usageCell(cells[6], r);
  const costEl = node('span', null, 'cost-val mono');
  setMetric(costEl, money(m?.cost_usd?.total));
  cells[7].replaceChildren(costEl);
}
