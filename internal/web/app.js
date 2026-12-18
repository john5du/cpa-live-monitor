'use strict';
(() => {
  const $ = selector => document.querySelector(selector);
  const dialog = $('dialog');
  const statuses = Object.fromEntries(Array.from($('#status').options, o => [o.value, o.text]));
  const limit = 50;
  const fmt = new Intl.NumberFormat('zh-CN');
  const clock = new Intl.DateTimeFormat('zh-CN', {hour12:false, hour:'2-digit', minute:'2-digit', second:'2-digit'});
  const time = ms => ms == null ? '—' : clock.format(ms);
  const number = value => value == null ? '—' : fmt.format(value);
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
  function theme(dark) {
    document.documentElement.classList.toggle('dark',dark);
    icon($('#theme'),dark ? 'sun' : 'moon');
  }
  theme(matchMedia('(prefers-color-scheme: dark)').matches);
  $('#theme').onclick = () => theme(!document.documentElement.classList.contains('dark'));

  let key = '', selected = '', offset = 0, paused = false;
  let snapshot, received, timer, controller, generation = 0;
  const rows = new Map();
  function elapsed(el, item) {
    if (item.status === 'active') el.dataset.started = item.started_ms;
    else delete el.dataset.started;
    el.textContent = duration(item.duration_ms);
  }
  function tick() {
    if (!snapshot || document.hidden) return;
    const now = snapshot.server_time_ms + Math.round(performance.now() - received);
    for (const el of document.querySelectorAll('[data-started]')) {
      el.textContent = duration(Math.max(0, now - Number(el.dataset.started)));
    }
  }
  setInterval(tick, 200);
  function badge(item) {
    const el = node('span', statuses[item.status] || '未知', `badge ${item.status}`);
    if (item.stream) el.append(' · 流式');
    return el;
  }
  function pair(cell, main, secondary) {
    cell.replaceChildren(node('strong',main || '—'));
    if (secondary) cell.append(node('span',secondary,'sub'));
    cell.title = [main, secondary].filter(Boolean).join(' ');
  }
  function makeRow(id) {
    const tr = node('tr');
    for (let i=0; i<10; i++) tr.insertCell();
    const btn = node('button');
    btn.setAttribute('aria-label','查看请求详情');
    btn.append($('#nextPage svg').cloneNode(true));
    tr.cells[9].append(btn);
    tr.onclick = () => {
      selected = id;
      highlight();
      $('#detail').textContent = '正在读取详情…';
      $('#detail-warning').textContent = '';
      dialog.showModal();
      dialog.scrollTop = 0;
      schedule(true);
    };
    rows.set(id,tr);
    return tr;
  }
  function highlight() {
    for (const [id,tr] of rows) tr.setAttribute('aria-selected', String(id === selected));
  }
  function fill(tr,r) {
    const cells = tr.cells, m = r.metrics;
    tr.className = r.status === 'active' ? 'live' : '';
    cells[0].textContent = time(r.started_ms);
    cells[0].title = new Date(r.started_ms).toLocaleString('zh-CN');
    pair(cells[1], r.requested_model, r.model && r.model !== r.requested_model ? '→ ' + r.model : '');
    pair(cells[2], r.provider, r.account);
    cells[3].replaceChildren(badge(r));
    if (r.code != null) cells[3].append(node('span',r.code,'code'));
    elapsed(cells[4],r);
    cells[5].textContent = duration(m?.ttft_ms);
    cells[6].textContent = number(m?.input);
    cells[7].textContent = number(m?.output);
    cells[8].textContent = number(m?.cache_read);
  }
  function render(data) {
    snapshot = data;
    received = performance.now();
    $('#auth').hidden = true;
    $('#log').hidden = $('#active').hidden = $('#logout').hidden = false;
    $('#active').textContent = `${data.active_count} 进行中`;
    $('#count').textContent = `共 ${number(data.total)} 条记录`;
    $('#page').textContent = `${1+offset/limit} / ${Math.max(1,Math.ceil(data.total/limit))}`;
    $('#prev').disabled = offset === 0;
    $('#nextPage').disabled = offset + limit >= data.total;
    const ids = new Set(data.items.map(r => r.id));
    for (const [id,tr] of rows) {
      if (!ids.has(id)) { tr.remove(); rows.delete(id); }
    }
    const body = $('tbody');
    data.items.forEach((r,i) => {
      const tr = rows.get(r.id) || makeRow(r.id);
      if (body.children[i] !== tr) body.insertBefore(tr,body.children[i] || null);
      const signature = JSON.stringify(r);
      if (tr.signature !== signature) { fill(tr,r); tr.signature = signature; }
    });
    highlight();
    $('#empty').hidden = data.total !== 0;
    const filtered = $('#status').value !== 'all' || $('#query').value.trim();
    $('#empty strong').textContent = filtered ? '没有匹配的请求' : '暂无请求记录';
    $('#empty span').textContent = filtered ? '请尝试其他关键词或状态。' : '新的模型请求会自动出现在这里。';
    warning(data.dropped ? `观测容量已达上限，累计丢弃 ${number(data.dropped)} 次事件。` : '');
    fresh();
    tick();
  }
  function fresh() {
    $('#fresh').textContent = snapshot ? `${paused ? '已暂停' : '最近刷新'} · ${time(snapshot.server_time_ms)}` : '';
  }
  function warning(text) {
    $('#warning').hidden = !text;
    $('#warning').textContent = text;
  }
  function detail(d) {
    const box = $('#detail'), m = d.metrics;
    const head = node('div',null,'summary');
    head.append(badge(d),node('span', d.code == null ? '' : `HTTP ${d.code}`,'muted'));
    box.replaceChildren(head,node('h2',d.requested_model || '—'));
    const info = node('dl');
    function field(label,value) {
      const cell = node('div'), dd = node('dd',value || '—');
      cell.append(node('dt',label),dd); info.append(cell); return dd;
    }
    field('实际模型',d.model); field('协议',d.protocol);
    field('供应商',d.provider); field('账号',d.account);
    elapsed(field('总耗时'), d); field('首 Token 延迟',duration(m?.ttft_ms));
    field('输入 Token',number(m?.input)); field('输出 Token',number(m?.output));
    field('缓存读取',number(m?.cache_read)); field('缓存写入',number(m?.cache_write));
    field('推理 Token',number(m?.reasoning)); field('推理强度',m?.effort || d.effort);
    box.append(info);
    if (!m) box.append(node('p','尚无可唯一关联的用量，缺失字段以 — 表示。'));
    if (d.incomplete) box.append(node('p','部分事件缺失或无法唯一关联。'));
    const events = [[d.started_ms,'请求开始',new Date(d.started_ms).toLocaleDateString('zh-CN')]];
    d.attempts.forEach((a,i) => {
      events.push([a.selected_ms,`选择 ${i+1}`,`${a.model || '—'} · ${a.account || '—'}`]);
      const u = a.usage;
      if (!u) return;
      events.push([a.reported_ms,`用量 ${i+1} · ${u.failed ? '尝试失败' : '已上报'}`,
        `${a.provider || '—'} · ${a.served_model || a.model || '—'}\n尝试耗时 ${duration(u.latency_ms)} · TTFT ${duration(u.ttft_ms)}\n输入 ${number(u.input)} · 输出 ${number(u.output)} · 缓存读取 ${number(u.cache_read)}`]);
    });
    if (d.completed_ms != null) events.push([d.completed_ms,`请求结束 · ${statuses[d.status]}`]);
    const list = node('ol');
    for (const [at,title,note] of events.sort((a,b) => a[0]-b[0])) {
      const item = node('li');
      item.append(node('time',time(at)),node('strong',title));
      if (note) item.append(node('p',note));
      list.append(item);
    }
    box.append(node('h3','事件时间线'),list,node('p','选择记录不一定代表已发送上游请求。'));
    tick();
  }

  // 整轮串行读取。切换筛选、暂停及隐藏时，既取消网络请求也使旧响应失效。
  function invalidate() {
    generation++;
    clearTimeout(timer);
    controller?.abort();
  }
  function schedule(manual=false, delay=0) {
    invalidate();
    if (!key || document.hidden || (paused && !manual)) return;
    timer = setTimeout(poll,delay);
  }
  async function poll() {
    const version = generation;
    let readingDetail = false;
    const current = new AbortController();
    controller = current;
    const timeout = setTimeout(() => current.abort(), 10000);
    async function get(resource, params) {
      const res = await fetch('/v0/management/plugins/live-monitor/' + resource + '?' + new URLSearchParams(params), {
        signal:current.signal, redirect:'error', cache:'no-store', credentials:'omit', mode:'same-origin',
        headers:{Authorization:'Bearer ' + key}
      });
      if (!res.ok) throw res.status;
      return res.json();
    }
    try {
      const search = $('#query').value.trim();
      // 搜索词会进入管理接口 URL，阻止意外粘贴凭据、邮箱或网址。
      if (search && (search === key || /@|:\/\/|sk-|bearer|secret|github_pat_|[a-z0-9]{32,}/i.test(search))) {
        warning('请仅输入模型、供应商或脱敏账号，不要输入敏感信息。');
        return;
      }
      const data = await get('requests',{status:$('#status').value,q:search,offset,limit});
      if (version !== generation) return;
      if (offset && offset >= data.total) {offset = 0; schedule(true); return;}
      render(data);
      if (selected) {
        readingDetail = true;
        const d = await get('detail',{id:selected});
        if (version !== generation) return;
        $('#detail-warning').textContent = '';
        detail(d);
      }
    } catch (error) {
      if (version !== generation) return;
      if (error === 401 || error === 403) { lock('认证失败或已失效，请重新输入管理密钥。'); return; }
      if (!snapshot) {lock('读取失败，请检查管理接口后重试。');return;}
      if (readingDetail && error === 404) {
        $('#detail').textContent = '记录已过期。';
        $('#detail-warning').textContent = '';
        selected = ''; highlight();
      } else {
        if (!readingDetail) warning('读取失败，当前显示的快照可能已过期。');
        if (selected) $('#detail-warning').textContent = '读取失败，详情可能已过期。';
      }
    } finally {
      clearTimeout(timeout);
      if (version === generation) {
        $('form button').disabled = false;
        if (key && !paused && !document.hidden) timer = setTimeout(poll,1000);
      }
    }
  }
  function setPaused(value) {
    paused = value;
    icon($('#toggle'),paused ? 'play' : 'pause');
    $('#toggle span').textContent = paused ? '恢复' : '暂停';
    fresh(); schedule();
  }
  function lock(message='') {
    invalidate();
    key = selected = '';
    snapshot = null;
    rows.clear(); $('tbody').replaceChildren(); $('#detail').replaceChildren();
    dialog.close();
    for (const id of ['active','count','page','detail-warning']) $('#'+id).textContent = '';
    warning('');
    $('#log').hidden = $('#active').hidden = $('#logout').hidden = true;
    $('#auth').hidden = $('form button').disabled = false;
    $('#hint').textContent = message;
    $('#key').value = $('#query').value = '';
    $('#status').value = 'all'; offset = 0;
    setPaused(false);
  }
  $('form').onsubmit = event => {
    event.preventDefault();
    if (!window.isSecureContext) {lock('请通过 HTTPS 或本机回环地址访问。');return;}
    key = $('#key').value.trim(); $('#key').value = '';
    if (!key) return;
    $('form button').disabled = true;
    $('#hint').textContent = '正在连接…';
    schedule(true);
  };
  $('#logout').onclick = () => lock();
  $('#toggle').onclick = () => setPaused(!paused);
  $('#reload').onclick = () => schedule(true);
  $('#query').oninput = () => {offset = 0; schedule(true,250);};
  $('#status').onchange = () => {offset = 0; schedule(true);};
  $('#prev').onclick = () => {offset = Math.max(0,offset-limit);schedule(true);};
  $('#nextPage').onclick = () => {offset += limit;schedule(true);};
  $('#dismiss').onclick = () => dialog.close();
  dialog.onclose = () => {selected = ''; $('#detail').replaceChildren(); highlight();schedule();};
  dialog.onclick = event => {if (event.clientX < dialog.getBoundingClientRect().left) dialog.close();};
  document.addEventListener('visibilitychange',() => schedule(!snapshot));
  window.addEventListener('pagehide',() => lock());
})();
