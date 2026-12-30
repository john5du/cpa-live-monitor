// 用 playwright-cli run-code 加载；当前页须为本地隔离 CPA 的 open 静态页。
// 管理响应全部由浏览器拦截合成，不接触真实密钥或请求数据。
async page => {
  const origin = new URL(page.url());
  if (origin.hostname !== '127.0.0.1' || origin.pathname !== '/v0/resource/plugins/live-monitor/open') {
    throw new Error('仅在本地测试页运行');
  }
  const check = (ok, message) => { if (!ok) throw new Error(message); };
  const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
  const el = selector => page.locator(selector);
  const focused = selector => el(selector).evaluate(node => node === document.activeElement);
  const auth = 'synthetic-browser-only';
  const storageKey = 'cpa-live-monitor.managementKey';
  const languageKey = 'cpa-live-monitor.language';
  const panelKey = 'cli-proxy-language';
  async function chooseLanguage(code) {
    await el('#language').click();
    const option = code ? `[role="menuitemradio"][lang="${code}"]` : '[role="menuitem"]';
    await el(option).click();
    check(await focused('#language'), '语言切换后未归还焦点');
  }
  const saved = () => page.evaluate(([name, value]) => localStorage.getItem(name) === value, [storageKey, auth]);
  const remember = async () => {
    await el('#key').fill(auth);
    await el('#remember').check();
    check(await el('#remember-note').isVisible(), '开启记住密钥时未提示明文保存');
    await el('form button').click();
  };
  const email = 'alice+primary@example.invalid';
  const first = '0123456789abcdef', last = 'abcdef0123456789', unknown = '9999000011112222';
  const accounts = {
    [first]:{note:'备用账号', auth_type:'api_key'},
    [last]:{provider:'codex', email, note:'主力 01', auth_type:'oauth', priority:0, status:'active'},
    [unknown]:null
  };
  const usage = {
    input:0, output:200, cache_read:9000, cache_write:1000, reasoning:90, cache_rate:0.9,
    service_tier:'auto', effective_service_tier:'priority', response_service_tier:'default',
    ttft_ms:1000, latency_ms:5000,
    cost_usd:{input:0, cache_read:0.0027, cache_write:0.00375, output:0.003, total:0.00945, cloud:true}
  };
  const hosts = {'192.168.1.25':'dev-box.lan'};
  const rows = ['succeeded', 'canceled'].map((status, i) => ({
    id:String(i), status, requested_model:'demo', model:i ? 'demo' : 'claude-sonnet-4-6', stream:true,
    service_tier:i ? 'priority' : 'auto', effort:'high',
    account:i ? unknown : last, client_ip:i ? '' : '192.168.1.25', started_ms:Date.now()-5000, duration_ms:5000,
    attempts:[first, last].map((account, j) => ({account, selected_ms:Date.now()-4000+j*100,
      usage:!i && j ? usage : null, reported_ms:Date.now()-200})),
    metrics:i ? {input:0, auth_type:'api_key', effective_service_tier:'default'} : usage
  }));
  let mode = '', requests = 0, lookups = 0, leaked = false, beats = 0, updates = 0, saves = 0, clears = 0;
  let pendingDetail;
  const sessionRawId = 'ctx:v1:' + 'ab'.repeat(32);
  const parentRawId = 'claude:11111111-2222-4333-8444-555555555555';
  const sessionKeyHex = '0123456789abcdef01234567';
  const sessBase = Date.now() - 20000;
  const sessRow2 = {id:'sess-2', status:'active', requested_model:'sess-model-2', model:'sess-model-2', started_ms:sessBase+5000, account:unknown, provider:'codex'};
  const sessRow1 = {id:'sess-1', status:'succeeded', code:200, requested_model:'sess-model-1', model:'sess-model-1', started_ms:sessBase+2000, duration_ms:2400, account:first, provider:'demo', metrics:usage};
  const sessPlainRow = {id:'sess-plain', status:'succeeded', code:200, requested_model:'plain-model', model:'plain-model', started_ms:sessBase+1000, duration_ms:900, account:first};
  const sessListAll = [sessRow2, sessRow1, sessPlainRow];
  const makeSessionDetail = id => {
    const base = id === 'sess-2' ? sessRow2 : id === 'sess-1' ? sessRow1 : sessPlainRow;
    const items = [
      {id:'sess-1', seq:1, started_ms:sessRow1.started_ms, duration_ms:2400, requested_model:'sess-model-1', model:'sess-model-1', provider:'demo', account:first, status:'succeeded', code:200, ttft_ms:800, cache_rate:0.9, cost:0.00945},
      {id:'sess-2', seq:2, started_ms:sessRow2.started_ms, duration_ms:null, requested_model:'sess-model-2', model:'sess-model-2', provider:'codex', account:unknown, status:'active', code:null, ttft_ms:null, cache_rate:null, cost:null}
    ];
    const session = id === 'sess-plain' ? null : {
      key:sessionKeyHex, id:sessionRawId, inferred:id === 'sess-2' || undefined,
      parent_id:parentRawId, parent_key:'aaaaaaaaaaaaaaaaaaaaaaaa',
      total:2, active:1, account_count:2, input:1000, output:200, cache_read:900, cache_write:0, cost:0.00945, items
    };
    return {...base, attempts:[], metrics:base.metrics || null, session};
  };
  const viewers = new Set();
  check(await page.evaluate(() => localStorage.length + sessionStorage.length === 0), '请使用全新浏览器会话');
  await page.route('**/v0/management/plugins/live-monitor/**', async route => {
    const url = new URL(route.request().url());
    const viewer = url.searchParams.get('viewer');
    const watch = url.pathname.endsWith('/watch');
    const prices = url.pathname.endsWith('/prices');
    if (prices) updates++;
    else if (!watch) requests++;
    if (url.href.includes(auth) || decodeURIComponent(url.href).includes(email)) leaked = true;
    if (mode === 'session-test' && /ctx:v1:|claude:11111111/.test(decodeURIComponent(url.href))) leaked = true;
    if (mode === 'network') return route.abort();
    if (mode === 'denied' || route.request().headers().authorization !== 'Bearer ' + auth) {
      return route.fulfill({status:401,body:'{}'});
    }
    if (mode === 'forbidden') return route.fulfill({status:403,body:'{}'});
    if (url.pathname.endsWith('/settings')) {
      if (mode === 'settings-error') return route.fulfill({status:500});
      if (route.request().method() === 'PUT') saves++;
      return route.fulfill({json:{price_aliases:{'demo-source':'demo-target'}, migration_pending:mode === 'migration-error'}});
    }
    if (prices) {
      if (route.request().method() !== 'POST' || url.search || route.request().postData()) return route.fulfill({status:400});
      if (mode === 'offline') return route.fulfill({status:502});
      if (mode === 'write-error') return route.fulfill({status:500});
      await wait(350);
      return route.fulfill({json:{models:42}});
    }
    if (url.pathname.endsWith('/detail')) {
      if (mode === 'detail-error') return route.fulfill({status:500});
      if (mode === 'session-test') return route.fulfill({json:makeSessionDetail(url.searchParams.get('id'))});
      if (pendingDetail) await pendingDetail;
      return route.fulfill({json:rows[0]});
    }
    if (!/^[0-9a-f]{32}$/.test(viewer)) return route.fulfill({status:400});
    if (watch) {
      const method = route.request().method();
      if (method === 'DELETE') viewers.delete(viewer);
      if (method === 'POST') viewers.add(viewer);
      if (method === 'PUT') {
        if (!viewers.has(viewer)) return route.fulfill({status:410});
        beats++;
      }
      return route.fulfill({status:204});
    }
    if (!viewers.has(viewer)) return route.fulfill({status:410});
    if (url.pathname.endsWith('/requests') && route.request().method() === 'DELETE') {
      clears++;
      if (url.searchParams.size !== 1 || route.request().postData()) return route.fulfill({status:400});
      if (mode === 'clear-error') return route.fulfill({status:500});
      await wait(300);
      rows.length = 0;
      return route.fulfill({status:204});
    }
    const status = url.searchParams.get('status');
    if (mode === 'session-test') {
      const sk = url.searchParams.get('session_key');
      if (sk && sk !== sessionKeyHex && sk !== 'aaaaaaaaaaaaaaaaaaaaaaaa') return route.fulfill({status:400});
      if (sk === 'aaaaaaaaaaaaaaaaaaaaaaaa') await wait(350);
      const baseItems = sk === sessionKeyHex ? [sessRow2, sessRow1] : sk ? [] : sessListAll;
      const data = {server_time_ms:Date.now(), active_count:1, total:baseItems.length, items:baseItems, hosts:{}, accounts};
      return route.fulfill({json:data});
    }
    if (mode === 'slow' && status === 'succeeded') await wait(600);
    const items = rows.filter(r => (status === 'all' || r.status === status) && !url.searchParams.get('q'));
    if (mode === 'inject') items[0] = {...rows[0], requested_model:'<img src=x onerror=alert(1)>'};
    const data = {server_time_ms:Date.now(), active_count:0, total:items.length, items, hosts};
    if (url.searchParams.get('accounts') === '1') { data.accounts = accounts; lookups++; }
    return route.fulfill({json:data});
  });
  try {
    // 浏览器首选英文，面板和插件各自的偏好应按优先级生效。
    await page.addInitScript(() => {
      Object.defineProperty(navigator, 'languages', {value:['en-US', 'zh-CN']});
    });
    await page.clock.install();
    await page.reload();
    check(await el('html').getAttribute('lang') === 'en' && (await page.title()).includes('Live Requests') &&
      (await el('meta[name="description"]').getAttribute('content')).includes('latency'), '未跟随英文浏览器');
    await el('#language').focus();
    await page.keyboard.press('ArrowDown');
    check(await focused('[role="menuitemradio"][lang="en"]'), '打开语言菜单时未聚焦当前语言');
    await page.keyboard.press('ArrowUp');
    check(await focused('[role="menuitemradio"][lang="zh-CN"]'), '无法用方向键选择语言');
    await page.keyboard.press('Shift+Tab');
    check(await focused('#language') && !await el('[role="menu"]').count(), '反向切换焦点后语言菜单仍然打开');
    await el('form button').click();
    await el('#hint').getByText('Enter your management key.').waitFor({timeout:3000});
    await el('#key').fill(auth);
    await chooseLanguage('zh-CN');
    check(await el('#key').inputValue() === auth && await el('#hint').textContent() === '请输入管理密钥。' &&
      await page.evaluate(key => localStorage.getItem(key) === null, panelKey), '切换语言影响了密钥、提示或面板设置');
    await page.reload();
    check(await el('html').getAttribute('lang') === 'zh-CN' && !await saved(), '未保留手动选择或意外保存了密钥');
    await chooseLanguage('');
    check(await el('html').getAttribute('lang') === 'en' &&
      await page.evaluate(() => localStorage.length === 0), '未恢复跟随浏览器');
    const panelValue = JSON.stringify({state:{language:'zh-CN'},version:0});
    await page.evaluate(([name,value]) => localStorage.setItem(name,value), [panelKey,panelValue]);
    await page.reload();
    check((await el('main').innerText()).trim().replace(/\s+/g, ' ') === '管理密钥 进入', '登录页文案不符合预期');
    check(!await el('#remember').isChecked(), '默认不应记住密钥');
    check(!viewers.size, '未登录就开始监听');
    await el('#key').fill(auth);
    await el('form button').click();
    await el('tbody tr').first().waitFor({timeout:4000});
    check(!await el('tbody tr.arriving').count(), '首次加载不应把整页当成新请求');
    check(await page.evaluate(([name,value]) => localStorage.length === 1 && localStorage.getItem(name) === value &&
      sessionStorage.length === 0, [panelKey,panelValue]), '未勾选就保存了密钥或更改了面板偏好');
    const accountCells = el('tbody td:nth-child(3)');
    check(await accountCells.first().locator('.account-sub').textContent() === email &&
      (await accountCells.first().textContent()).includes('codex · OAuth'), '未显示完整邮箱、供应商或认证方式');
    check((await accountCells.last().textContent()).includes('API Key') &&
      await accountCells.last().locator('.account-sub').textContent() === unknown, '缺少目录信息时未显示原始索引');
    const ipCells = el('tbody td:nth-child(4)');
    check(await ipCells.first().locator('.ip-val').textContent() === '192.168.1.25' &&
      await ipCells.first().locator('.ip-host').textContent() === 'dev-box.lan', '未显示访问 IP 或局域网主机名');
    check(await ipCells.last().textContent() === '—', '缺少访问 IP 时未显示占位符');
    const rates = el('tbody .cache-rate'), speeds = el('tbody td:nth-child(8) .tok-speed'), costs = el('tbody td:nth-child(9) .cost-val');
    check(await rates.first().textContent() === '90.0%' && await rates.first().getAttribute('data-hit') === 'high' &&
      await costs.first().textContent() === '$0.00945', '缓存率或成本格式错误');
    check(await speeds.first().textContent() === '50 tok/s' && await speeds.last().textContent() === '—', '列表生成速度列格式错误');
    check(await rates.last().textContent() === '—' && await costs.last().textContent() === '—', '缺失用量不应显示为零');
    const badges = el('tbody .fast-badge');
    check(await badges.count() === 1 && await el('tbody tr').first().locator('.fast-badge').textContent() === 'Fast',
      '应按转发档位显示 Fast，响应 default 不应覆盖转发档位');
    delete rows[1].metrics.effective_service_tier;
    await el('#reload').click();
    await el('tbody tr').last().locator('.fast-badge').waitFor({timeout:3000});
    check(await badges.last().getAttribute('title') === '客户端请求了 Fast', '缺少转发档位时应显示客户端请求的 Fast');
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
    const modelCopy = el('tbody td:nth-child(2) .model-copy').first();
    check(await modelCopy.textContent() === 'demo' && await modelCopy.getAttribute('title') === '点击复制模型名', '模型名复制按钮缺失');
    await modelCopy.click();
    await el('#toast').filter({hasText:'已复制模型名：demo'}).waitFor({timeout:3000});
    check(await page.evaluate(() => navigator.clipboard.readText()) === 'demo', '点击模型名未复制模型名');
    check(await el('#inspector').isHidden(), '点击模型名不应打开详情');
    await el('#toggle').click();
    const initial = requests;
    await wait(1200);
    await page.clock.fastForward(15000);
    await wait(300);
    check(beats === 1 && requests === initial, '暂停时应只发心跳');
    await el('#reload').click(); await wait(300);
    check(requests === initial+1, '暂停时手动刷新异常');
    check(updates === 0, '登录、心跳或列表刷新不应更新价表');
    const pausedViewer = [...viewers][0];
    await chooseLanguage('en');
    check(await el('#count').textContent() === '2 requests' && await el('#toggle').textContent() === 'Resume' &&
      await el('tbody .status-main').last().textContent() === 'Canceled' &&
      await el('.status-tab[data-status="succeeded"]').textContent() === 'Success' &&
      await el('tbody tr').first().locator('td:nth-child(8)').getAttribute('data-label') === 'Speed' &&
      await el('#logout').getAttribute('aria-label') === 'Forget key and lock', '英文列表、窄屏标签或操作提示未同步更新');
    await el('#update-prices').click();
    check(await el('#update-prices').isDisabled(), '下载期间未禁用更新按钮');
    await el('#price-status').filter({hasText:'42 models'}).waitFor({timeout:3000});
    await chooseLanguage('');
    check(viewers.size === 1 && viewers.has(pausedViewer) && await el('html').getAttribute('lang') === 'zh-CN' &&
      await page.evaluate(([name,value]) => localStorage.getItem(name) === value, [panelKey,panelValue]),
      '恢复跟随面板时改变了监听或原有面板设置');
    await el('#price-status').filter({hasText:'42 个模型'}).waitFor({timeout:3000});
    mode = 'offline';
    await el('#update-prices').click();
    await el('#price-status').filter({hasText:'仍使用原价表'}).waitFor({timeout:3000});
    mode = 'write-error';
    await el('#update-prices').click();
    await el('#price-status').filter({hasText:'价表保存失败，仍使用原价表'}).waitFor({timeout:3000});
    check(updates === 3 && requests === initial+1 && await el('#update-prices').isEnabled() &&
      await el('#toggle').getAttribute('aria-pressed') === 'true', '手动更新不应影响暂停或轮询');
    mode = '';
    await el('#toggle').click(); await wait(300);
    check(requests === initial+2, '恢复后未立即刷新');
    check(lookups === 1, '普通轮询不应重复读取账号目录');
    const [old] = viewers;
    viewers.clear();
    await el('#reload').click(); await wait(400);
    check(viewers.size === 1 && !viewers.has(old) && requests === initial+4, '页面超时后未重新加入');
    check(lookups === 2, '重新加入后应重新查询账号目录');
    mode = 'slow';
    await el('.status-tab[data-status="succeeded"]').click(); await wait(60);
    await el('#status-more').click();
    check(await el('#status-more').getAttribute('aria-expanded') === 'true' &&
      await el('#status-more-menu [role="menuitemradio"]').count() === 3, '更多状态菜单未展开');
    await el('#status-more-menu [data-status="canceled"]').click(); await wait(850);
    check(await el('#status-more').getAttribute('aria-expanded') === 'false' &&
      (await el('#status-more').textContent()).includes('已取消') &&
      await el('tbody tr').count() === 1 && (await el('tbody').textContent()).includes('已取消'), '旧响应覆盖新筛选');
    await el('#query').fill('unmatched'); await el('#empty').waitFor({timeout:3000});
    await el('#query').fill(''); await el('.status-tab[data-status="all"]').click();
    await el('tbody tr').first().waitFor({timeout:3000});
    mode = 'network';
    await el('#reload').click(); await el('#warning').waitFor({timeout:3000});
    check(await el('tbody tr').count() === 2, '网络错误丢失快照');
    mode = 'inject';
    await el('#reload').click();
    await el('tbody').getByText('<img src=x onerror=alert(1)>').waitFor({timeout:3000});
    check(await el('img').count() === 0, '执行了非静态 HTML');
    check(await el('tbody .tok-in').first().textContent() === '0', '确定的零被隐藏');
    mode = '';
    const logWidthBefore = await el('.log-pane').evaluate(n => n.getBoundingClientRect().width);
    await el('tbody tr').first().click(); await el('#detail ol').waitFor({timeout:3000});
    check(await el('#inspector-backdrop').isVisible() &&
      await el('#inspector').evaluate(n => getComputedStyle(n).position === 'fixed') &&
      Math.abs(await el('.log-pane').evaluate(n => n.getBoundingClientRect().width) - logWidthBefore) < 1,
      '请求详情应为右侧覆盖抽屉，不应挤压列表');
    check(await focused('#dismiss') && await el('main').evaluate(n => n.inert), '详情打开后焦点仍在列表');
    await page.keyboard.press('Tab');
    check(await focused('#detail'), '无法用键盘进入详情滚动区域');
    await page.keyboard.press('Tab');
    check(await focused('#detail-next'), 'Tab 焦点离开了抽屉');
    check(lookups === 3, '打开详情时未更新账号信息');
    const route = await el('#detail .kv-list').innerText();
    check(await el('#detail .fast-badge').textContent() === 'Fast' &&
      ['客户端档位', 'auto', '转发档位', 'Fast (priority)', '响应档位', 'default'].every(v => route.includes(v)), '详情未区分 Fast 档位来源');
    check([email, last, '主力 01', 'OAuth', '正常', '当前优先级', '192.168.1.25', 'dev-box.lan'].every(v => route.includes(v)), '详情账号或访问 IP 信息缺失');
    check(await el('.metrics-grid [data-hit]').textContent() === '90.0%' &&
      await el('.cost-head span').textContent() === '$0.00945' &&
      (await el('#detail').innerText()).includes('Models.dev') &&
      (await el('.cost-list dd').allTextContents()).join() === '$0.0000,$0.0027,$0.00375,$0.0030', '详情费用拆分有误');
    const timeline = await el('#detail ol').textContent();
    check(timeline.includes('转发档位 Fast (priority)'), '重试时间线缺少转发档位');
    check(timeline.includes('生成速度 50 tok/s') && timeline.includes('缓存率 90.0%') && timeline.includes('预估成本 $0.00945'), '时间线未显示每次尝试的估算');
    check([first, '备用账号', last, email].every(v => timeline.includes(v)), '切换账号时未逐次展示账号');

    // 会话追踪：定位、复制完整 ID、多账号提示、同会话切换、内部键筛选与 URL 隐私。
    check(!await el('.session-jump, .session-section').count(), '没有会话的请求不应显示跳转入口或会话区块');
    await page.keyboard.press('Escape');
    await el('#inspector').waitFor({state:'hidden', timeout:3000});
    mode = 'session-test';
    await el('#reload').click();
    await page.waitForFunction(() => document.querySelectorAll('tbody tr').length === 3, null, {timeout:3000});
    await el('tbody tr').first().click();
    await el('.session-section').waitFor({timeout:3000});
    await el('.session-jump').click();
    check(await focused('#session-title') && await el('#session-title').evaluate(n =>
      n.getBoundingClientRect().bottom <= document.getElementById('detail').getBoundingClientRect().bottom), '会话入口未定位到会话标题');
    check(await el('#inspector').evaluate(n => getComputedStyle(n).position === 'fixed') &&
      await el('.session-inferred-tag').textContent() === '推断' &&
      (await el('.session-parent-line').innerText()).includes('父会话') &&
      (await el('.session-note.warn').innerText()).includes('2 个账号'), '会话区块未显示推断标记、父会话或账号数');
    check(await el('.session-peer').count() === 2 && await el('.session-peer').nth(1).isDisabled() &&
      (await el('.session-stats').innerText()).includes('1,000'), '会话汇总指标或同会话列表异常');
    const elapsed = el('.session-peer[aria-current] .peer-duration');
    const elapsedBefore = await elapsed.innerText();
    await page.clock.fastForward(1000);
    check((await elapsed.innerText()) !== elapsedBefore, '同会话中进行中的请求未计时');
    const originalSize = page.viewportSize();
    await page.setViewportSize({width:320, height:700});
    check(await el('#detail').evaluate(n => n.scrollWidth === n.clientWidth) &&
      await el('.session-id-copy .session-id').evaluate((n,id) => n.textContent === id &&
        n.firstElementChild.scrollWidth > n.firstElementChild.clientWidth && n.lastChild.textContent === id.slice(-6), sessionRawId),
      '窄屏长 ID 应保留末六位且不引起横向滚动');
    await el('.session-id-copy').click();
    check(await page.evaluate(() => navigator.clipboard.readText()) === sessionRawId, '点击会话 ID 未复制完整值');
    await el('.session-parent-copy').click();
    check(await page.evaluate(() => navigator.clipboard.readText()) === parentRawId, '点击父会话 ID 未复制完整值');
    if (originalSize) await page.setViewportSize(originalSize);
    await el('.session-peer').nth(0).click();
    await el('#detail .detail-model-name').filter({hasText:'sess-model-1'}).waitFor({timeout:3000});
    check(await el('.session-peer').nth(0).isDisabled() && await focused('#detail'), '点击同会话请求未切换详情或未保持抽屉内焦点');
    check(!(await el('.session-inferred-tag').count()), '显式会话不应显示推断标记');
    await el('.session-toggle-btn').click();
    await el('#session-filter-bar').waitFor({timeout:3000});
    await el('tbody tr').first().waitFor({timeout:3000});
    await page.waitForFunction(() => document.querySelectorAll('tbody tr').length === 2, null, {timeout:3000});
    check((await el('#session-filter-bar').innerText()).includes('ctx:v1:') && await el('.session-toggle-btn').getAttribute('aria-pressed') === 'true',
      '会话筛选提示条或按钮状态异常');
    await page.keyboard.press('Escape');
    await el('#inspector').waitFor({state:'hidden', timeout:3000});
    check(await el('#session-filter-bar').isVisible(), '关闭抽屉后不应丢失会话筛选');
    await el('#clear-session-filter').click();
    await el('#session-filter-bar').waitFor({state:'detached', timeout:3000});
    await page.waitForFunction(() => document.querySelectorAll('tbody tr').length === 3, null, {timeout:3000});
    // 暂停时立刻返回列表，仍需完成刚刚发起的父会话筛选。
    await el('#toggle').click();
    await el('tbody tr').first().click();
    await el('.session-parent-line .session-filter-btn').click();
    await el('.session-applied button').click();
    await el('#inspector').waitFor({state:'hidden', timeout:3000});
    await el('#empty').filter({hasText:'清除会话筛选'}).waitFor({timeout:3000});
    check(await el('#session-filter-bar .session-id').textContent() === parentRawId &&
      await el('#toggle').getAttribute('aria-pressed') === 'true', '返回列表后未保留父会话筛选与暂停状态');
    await el('#empty-reset').click();
    await el('#session-filter-bar').waitFor({state:'detached', timeout:3000});
    await el('#toggle').click();
    check(!leaked, '会话 ID 或凭据泄露到了管理请求 URL');
    mode = '';
    await el('#reload').click();
    await page.waitForFunction(() => document.querySelectorAll('tbody tr').length === 2, null, {timeout:3000});

    mode = 'denied';
    await el('#key').waitFor({timeout:4000});
    check(await el('tbody tr').count() === 0 && await el('#detail').textContent() === '', '鉴权失败未清空');
    const at = requests; await wait(1200);
    check(requests === at && !leaked, '鉴权失败后仍在重试，或 URL 含凭据');
    mode = 'network';
    await remember();
    await el('#hint').filter({hasText:'读取失败'}).waitFor({timeout:3000});
    check(!await saved(), '未成功认证就保存了密钥');
    mode = '';
    await remember();
    await el('#log').waitFor({timeout:3000});
    check(await saved(), '成功认证后未记住密钥');
    await page.reload();
    await el('tbody tr').first().waitFor({timeout:3000});
    check(await el('#key').inputValue() === '', '自动连接不应回填密钥');
    mode = 'network';
    await page.reload();
    await el('#retry').waitFor({timeout:3000});
    check(await el('#key').isHidden(), '自动重连时不应同时显示登录表单');
    check(await saved() && !await el('#log').isVisible(), '网络失败应保留密钥但不展示数据');
    mode = '';
    await el('#retry').click();
    await el('#log').waitFor({timeout:3000});
    const latest = Array.from(viewers).at(-1);
    await el('#logout').click({timeout:3000});
    await wait(200);
    check(!viewers.has(latest), '锁定未退出监听');
    check(!await saved(), '锁定未清除密钥');
    await page.reload();
    await el('#key').waitFor({timeout:3000});
    await remember();
    await el('#log').waitFor({timeout:3000});
    mode = 'network';
    await page.reload();
    await el('#retry').waitFor({timeout:3000});
    await el('#forget').click();
    check(!await saved() && await el('#key').isVisible(), '自动连接失败后无法忘记密钥');
    for (const failure of ['denied', 'forbidden']) {
      mode = '';
      await remember();
      await el('#log').waitFor({timeout:3000});
      mode = failure;
      await page.reload();
      await el('#hint').filter({hasText:'认证失败'}).waitFor({timeout:3000});
      check(!await saved() && !await el('#log').isVisible(), '自动认证失败未清除密钥');
    }
    mode = '';
    await page.evaluate(() => { Storage.prototype.setItem = () => { throw new Error('blocked'); }; });
    await remember();
    await el('#storage-warning').waitFor({timeout:3000});
    check(!await saved() && await el('#log').isVisible(), '存储受限时未降级为当前页面连接');
    await chooseLanguage('en');
    check((await el('#storage-warning').textContent()).includes('could not save'), '存储受限时未能切换语言');
    await chooseLanguage('zh-CN');
    await el('#toggle').click();
    mode = 'detail-error';
    await el('tbody tr').first().click();
    await el('.detail-error').waitFor({timeout:3000});
    check(!await el('.detail-skeleton').count(), '首次读取详情失败后仍显示骨架');
    mode = '';
    await el('#detail').getByRole('button', {name:'重新读取'}).click();
    await el('#detail ol').waitFor({timeout:3000});
    const settleInspector = () => el('#inspector').evaluate(panel =>
      Promise.allSettled(panel.getAnimations().map(animation => animation.finished)));
    await settleInspector();
    await page.keyboard.press('Escape');
    check(await focused('tbody tr:first-child') && await el('#inspector').evaluate(n => n.inert), '退场时应立即归还焦点并禁用抽屉');
    let releaseDetail;
    pendingDetail = new Promise(resolve => { releaseDetail = resolve; });
    try {
      await page.keyboard.press('Enter');
      check(await el('#detail').getAttribute('aria-busy') === 'true' &&
        await el('#detail .detail-model-name').textContent() === 'demo' && !await el('#detail ol').count(),
        '等待读取详情时应显示对应行的摘要，不能提前展示时间线');
    } finally {
      releaseDetail();
      pendingDetail = null;
    }
    await el('#detail ol').waitFor({timeout:3000});
    await settleInspector();
    check(await focused('#dismiss') && await el('#detail ol').isVisible(), '快速重开时上一轮退场清空了新详情');
    await page.keyboard.press('Escape');
    await el('#inspector').waitFor({state:'hidden',timeout:3000});
    await el('#detail ol').waitFor({state:'detached',timeout:3000});
    mode = 'settings-error';
    await page.emulateMedia({reducedMotion:'reduce'});
    await el('#open-settings').click();
    await el('.settings-error').waitFor({timeout:3000});
    check(await el('#settings, #settings-backdrop').evaluateAll(nodes => nodes.every(node =>
      getComputedStyle(node).transitionDuration === '0s' && getComputedStyle(node).animationName === 'none')),
      '减少动态效果时设置与遮罩仍在播放动画');
    await page.emulateMedia({reducedMotion:null});
    check(await el('#alias-add').isHidden() && await el('#settings-save').isDisabled(), '读取失败时不应允许编辑别名');
    mode = 'migration-error';
    await el('#settings').getByRole('button', {name:'重新读取'}).click();
    await el('#alias-hint').filter({hasText:'旧版别名尚未迁移'}).waitFor({timeout:3000});
    check(await el('#source-0').inputValue() === 'demo-source', '迁移失败时仍应显示旧版别名');
    mode = '';
    await el('#alias-add').click();
    const source = el('.alias-row').last().locator('input').first();
    const target = el('.alias-row').last().locator('input').last();
    await source.fill('another-source');
    await el('#settings-save').click();
    check(!saves && await target.evaluate(n => n === document.activeElement && n.getAttribute('aria-invalid') === 'true'),
      '别名未填完整时应定位到缺失字段');
    await target.fill('another-target');
    await el('#settings-save').click();
    await el('#settings').waitFor({state:'hidden',timeout:3000});
    check(saves === 1 && await focused('#open-settings'), '保存后未恢复设置入口焦点');
    const clear = el('#clear-records'), confirm = el('#confirm-clear');
    const activeViewer = Array.from(viewers).at(-1);
    await clear.click();
    check(await focused('#clear-dialog button:first-child'), '确认清空时应默认聚焦取消');
    await page.keyboard.press('p');
    await page.keyboard.press('Escape');
    await el('#clear-dialog').waitFor({state:'hidden',timeout:3000});
    check(!clears && await focused('#clear-records') && await el('#toggle').getAttribute('aria-pressed') === 'true',
      '取消清空后焦点或暂停状态异常');
    mode = 'clear-error';
    await clear.click();
    await confirm.click();
    await el('#clear-dialog [role="alert"]').waitFor({timeout:3000});
    check(clears === 1 && await el('tbody tr').count() === 2, '清空失败不应丢失列表');
    await el('#clear-dialog').getByText('返回列表').click();
    mode = '';
    const newRow = {id:'after-clear', status:'active', requested_model:'demo', started_ms:Date.now()};
    await el('.status-tab[data-status="succeeded"]').click();
    await el('#count').filter({hasText:'共 1 条记录'}).waitFor({timeout:3000});
    await clear.click();
    await confirm.click();
    check(await confirm.isDisabled(), '清空期间应防止重复提交');
    await el('#toast').filter({hasText:'已清空全部记录'}).waitFor({timeout:3000});
    check(clears === 2 && !rows.length && await el('#empty').isVisible() && await el('#count').textContent() === '共 0 条记录' &&
      await el('.status-tab[data-status="succeeded"]').getAttribute('aria-pressed') === 'true' &&
      await el('#toggle').getAttribute('aria-pressed') === 'true' && viewers.has(activeViewer), '清空后列表、筛选、暂停或监听状态异常');
    await Promise.all([
      page.waitForResponse(r => r.url().includes('/requests?') && r.request().method() === 'GET', {timeout:3000}),
      el('#reset-filters').click()
    ]);
    check(await clear.isDisabled(), '空列表不应允许清空');
    rows.push(newRow);
    await el('#reload').click();
    await el('tbody tr').first().waitFor({timeout:3000});
    check(await clear.isEnabled() && await el('tbody tr').count() === 1 && await el('tr.arriving').isVisible(), '清空后未标记新请求');
    newRow.status = 'succeeded';
    await el('#reload').click();
    await el('tr.just-ended .succeeded').waitFor({timeout:3000});
    check(!await el('tr.arriving').count(), '进行中的请求结束时不应再次淡入');
    await el('#reload').click();
    await el('tr.just-ended').waitFor({state:'detached',timeout:3000});
    check(!await el('tr.arriving').count(), '相同快照不应重复标记新请求');
    await clear.click();
    viewers.delete(activeViewer);
    await Promise.all([
      page.waitForResponse(r => r.url().includes('/requests?') && r.request().method() === 'GET' && r.ok(), {timeout:3000}),
      confirm.click()
    ]);
    await el('#clear-dialog [role="alert"]').filter({hasText:'监听已过期'}).waitFor({timeout:3000});
    check(clears === 2 && rows.length === 1 && await confirm.isHidden(), '监听过期后不应重放清空操作');
    await el('#clear-dialog').getByText('返回列表').click();
    mode = 'forbidden';
    await el('#update-prices').click();
    await el('#key').waitFor({timeout:3000});
    check(updates === 4 && !await el('#log').isVisible(), '价表请求鉴权失效后未锁定');
    mode = '';
    await remember();
    await el('#toggle').click();
    await clear.click();
    mode = 'denied';
    await confirm.click();
    await el('#key').waitFor({timeout:3000});
    check(await el('#clear-dialog').isHidden() && !await el('tbody tr').count(), '清空请求鉴权失效后未锁定');
    check(!leaked, '自动连接 URL 含凭据');
    return '通过';
  } finally {
    await page.evaluate(keys => keys.forEach(key => localStorage.removeItem(key)), [storageKey,languageKey,panelKey]);
    await page.reload();
    await page.unrouteAll({behavior:'wait'});
  }
}
