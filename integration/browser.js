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
  const auth = 'synthetic-browser-only';
  const storageKey = 'cpa-live-monitor.managementKey';
  const saved = () => page.evaluate(([name, value]) => localStorage.getItem(name) === value, [storageKey, auth]);
  const remember = async () => {
    await el('#key').fill(auth);
    await el('#remember').check();
    check(await el('#remember-note').isVisible(), '开启记住密钥时未提示明文保存');
    await el('form button').click();
  };
  const rows = ['succeeded', 'canceled'].map((status, i) => ({
    id:String(i), status, requested_model:'demo', model:'demo', stream:true,
    started_ms:Date.now()-5000, duration_ms:5000, attempts:[], metrics:{input:0}
  }));
  let mode = '', requests = 0, leaked = false;
  check(await page.evaluate(() => localStorage.length + sessionStorage.length === 0), '请使用全新浏览器会话');
  await page.route('**/v0/management/plugins/live-monitor/**', async route => {
    requests++;
    const url = new URL(route.request().url());
    if (url.href.includes(auth)) leaked = true;
    if (mode === 'network') return route.abort();
    if (mode === 'denied' || route.request().headers().authorization !== 'Bearer ' + auth) {
      return route.fulfill({status:401,body:'{}'});
    }
    if (mode === 'forbidden') return route.fulfill({status:403,body:'{}'});
    if (url.pathname.endsWith('/detail')) return route.fulfill({json:rows[0]});
    const status = url.searchParams.get('status');
    if (mode === 'slow' && status === 'succeeded') await wait(600);
    const items = rows.filter(r => (status === 'all' || r.status === status) && !url.searchParams.get('q'));
    if (mode === 'inject') items[0] = {...rows[0], requested_model:'<img src=x onerror=alert(1)>'};
    return route.fulfill({json:{server_time_ms:Date.now(), active_count:0, total:items.length, items}});
  });
  try {
    await page.reload();
    check((await el('main').innerText()).trim().replace(/\s+/g, ' ') === '管理密钥 进入', '登录页文案不符合预期');
    check(!await el('#remember').isChecked(), '默认不应记住密钥');
    await el('#key').fill(auth);
    await el('form button').click();
    await el('tbody tr').first().waitFor({timeout:4000});
    check(await page.evaluate(() => localStorage.length + sessionStorage.length === 0), '未勾选就保存了密钥');
    await el('#toggle').click();
    const initial = requests;
    await wait(1200);
    check(requests === initial, '暂停时仍在轮询');
    await el('#reload').click(); await wait(300);
    check(requests === initial+1, '暂停时手动刷新异常');
    await el('#toggle').click(); await wait(300);
    check(requests === initial+2, '恢复后未立即刷新');
    mode = 'slow';
    await el('#status').selectOption('succeeded'); await wait(60);
    await el('#status').selectOption('canceled'); await wait(850);
    check(await el('tbody tr').count() === 1 && (await el('tbody').textContent()).includes('已取消'), '旧响应覆盖新筛选');
    await el('#query').fill('unmatched'); await el('#empty').waitFor({timeout:3000});
    await el('#query').fill(''); await el('#status').selectOption('all');
    await el('tbody tr').first().waitFor({timeout:3000});
    mode = 'network';
    await el('#reload').click(); await el('#warning').waitFor({timeout:3000});
    check(await el('tbody tr').count() === 2, '网络错误丢失快照');
    mode = 'inject';
    await el('#reload').click();
    await el('tbody').getByText('<img src=x onerror=alert(1)>').waitFor({timeout:3000});
    check(await el('img').count() === 0, '执行了非静态 HTML');
    check(await el('td:nth-child(7)').first().textContent() === '0', '确定的零被隐藏');
    mode = '';
    await el('tbody tr').first().click(); await el('#detail ol').waitFor({timeout:3000});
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
    check(await saved() && !await el('#log').isVisible(), '网络失败应保留密钥但不展示数据');
    mode = '';
    await el('#retry').click();
    await el('#logout').click({timeout:3000});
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
    check(!leaked, '自动连接 URL 含凭据');
    return '通过';
  } finally {
    await page.evaluate(name => localStorage.removeItem(name), storageKey);
    await page.reload();
    await page.unrouteAll({behavior:'wait'});
  }
}
