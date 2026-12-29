// 在临时回环 CPA 的 open 页运行，模拟面板覆盖在 iframe 上的左右悬浮按钮。
async page => {
  const url = new URL(page.url());
  if (url.hostname !== '127.0.0.1' || url.pathname !== '/v0/resource/plugins/live-monitor/open') {
    throw new Error('仅在本地测试页运行');
  }
  const viewport = page.viewportSize();
  const shell = new URL('/test-embedded', url).href;
  const account = '0123456789abcdef', email = 'very.long.synthetic.account+primary@example.invalid';
  const row = {id:'1',account,client_ip:'192.168.1.25',model:'demo',status:'active',started_ms:Date.now(),attempts:[],
    metrics:{input:10000, output:100, cache_read:0, cache_rate:0, cost_usd:{input:0.01,cache_read:0,cache_write:0,output:0.001,total:0.011}}};
  const accounts = {[account]:{email, provider:'codex', auth_type:'oauth'}};
  const active = {...row, id:'2', requested_model:'demo', account:'', metrics:null};
  const done = {...active, id:'3', status:'succeeded', code:200, stream:true, duration_ms:61234,
    metrics:{...row.metrics, ttft_ms:1000, latency_ms:5000, output:200}};
  const hosts = {'192.168.1.25':'dev-box.lan'};
  const frame = page.frameLocator('iframe');
  const storageKey = 'cpa-live-monitor.managementKey';
  const preference = 'cpa-live-monitor.language';
  const panelKey = 'cli-proxy-language';
  async function panelLanguage(code) {
    await page.evaluate(lang => {document.documentElement.lang = lang;}, code);
    await frame.locator(`html[lang="${code}"]`).waitFor({timeout:3000});
  }
  if (await page.evaluate(() => localStorage.length || sessionStorage.length)) throw new Error('请使用全新浏览器会话');
  await page.route(shell, route => route.fulfill({contentType:'text/html',body:`<!doctype html><html lang="zh-CN">
    <style>
      iframe {position:fixed;inset:0;width:100%;height:100%;border:0}
      aside,nav {position:fixed;top:24px;right:24px;width:178px;height:52px;background:#888}
      aside {display:none}
      @media(max-width:768px){
        nav {top:12px;right:12px;width:162px;height:48px}
        aside {display:block;top:12px;left:12px;width:48px;height:48px}
      }
    </style><iframe src="${url.pathname}"></iframe><aside></aside><nav></nav>`}));
  const viewers = new Set();
  const management = '**/v0/management/plugins/live-monitor/**';
  const mock = route => {
    if (route.request().headers().authorization !== 'Bearer synthetic-embedded') return route.fulfill({status:401});
    const {pathname:path, searchParams} = new URL(route.request().url());
    const viewer = searchParams.get('viewer');
    if (path.endsWith('/watch')) {
      if (route.request().method() === 'POST') viewers.add(viewer);
      if (route.request().method() === 'DELETE') viewers.delete(viewer);
      return route.fulfill({status:204});
    }
    if (path.endsWith('/settings')) return route.fulfill({json:{price_aliases:{'demo-model':'demo-target'}}});
    if (path.endsWith('/detail')) return route.fulfill({json:searchParams.get('id') === '3' ? done : row});
    return route.fulfill({json:{server_time_ms:Date.now(),active_count:2,total:3,items:[row,active,done],accounts,hosts}});
  };
  await page.route(management, mock);
  async function clearOfHost(selector) {
    const box = await frame.locator(selector).boundingBox();
    if (!box) throw new Error(`${selector} 不可见`);
    for (const control of ['nav','aside']) {
      const b = await page.locator(control).boundingBox();
      if (b && box.x < b.x+b.width && b.x < box.x+box.width && box.y < b.y+b.height && b.y < box.y+box.height) {
        throw new Error(`${selector} 在 ${page.viewportSize().width}px 被 ${control} 遮挡`);
      }
    }
  }
  try {
    // 同源父页 lang 优先于独立页偏好，嵌入时只保留面板的语言菜单。
    await page.evaluate(name => localStorage.setItem(name, 'en'), preference);
    await page.goto(shell);
    await frame.locator('#key').fill('synthetic-embedded');
    if (await frame.locator('#language').count() || await frame.locator('.key').textContent() !== '管理密钥') {
      throw new Error('嵌入页未跟随父页语言或重复显示语言菜单');
    }
    await frame.locator('#remember').check();
    await frame.locator('form button').click();
    const rows = frame.locator('tbody tr');
    await rows.first().waitFor();
    await page.reload();
    await rows.first().waitFor({timeout:3000});
    const widths = [1440,1028,961,960,769,768,690,641,521,390,320];
    for (const [width, lang] of widths.flatMap(w => [[w,'zh-CN'],[w,'en']])) {
      await panelLanguage(lang);
      const en = lang === 'en';
      if (await frame.locator('h1').textContent() !== (en ? 'Live Requests' : '实时请求') ||
          await rows.last().locator('.dur-val').textContent() !== (en ? '1 min 1 s' : '1 分 1 秒')) {
        throw new Error('面板切换语言后列表或分钟单位未更新');
      }
      await page.setViewportSize({width,height:width === 320 ? 568 : 740});
      for (const selector of ['.brand','#theme','#logout','#fresh','#query','#update-prices','#reload','#clear-records']) await clearOfHost(selector);
      if (await frame.locator('.toolbar, footer').evaluateAll(els => els.some(el => el.scrollWidth > el.clientWidth))) {
        throw new Error(`操作按钮在 ${width}px 超出工具栏或底栏`);
      }
      await frame.locator('#clear-records').click();
      await clearOfHost('#clear-title');
      await clearOfHost('#confirm-clear');
      if (await frame.locator('#confirm-clear').textContent() !== (en ? 'Clear log' : '确认清空')) {
        throw new Error('清空提示未跟随面板语言');
      }
      await page.keyboard.press('Escape');
      await frame.locator('#clear-dialog').waitFor({state:'hidden',timeout:3000});
      if (await rows.first().locator('.cache-rate').textContent() !== '0.0%' ||
          await rows.first().locator('.cost-val').textContent() !== '$0.0110' ||
          await frame.locator('.scroll').evaluate(el => el.scrollWidth > el.clientWidth)) {
        throw new Error(`缓存率或预估成本在 ${width}px 未正常显示`);
      }
      if (width > 960 && await rows.evaluateAll(els => els.slice(1).some(el => el.offsetHeight !== 56))) {
        throw new Error(`进行中和已结束基础行高在 ${width}px 不一致`);
      }
      const text = frame.locator('.account-sub');
      if (await text.textContent() !== email || await text.evaluate(el => el.scrollWidth > el.clientWidth + 1)) {
        throw new Error(`账号邮箱在 ${width}px 被截断`);
      }
      await frame.locator('#theme').click({timeout:2000});
      await rows.last().locator('.row-open').click();
      await clearOfHost('#detail-title');
      await clearOfHost('#dismiss');
      await frame.locator('.ratio-legend').getByText(en ? 'Generation 80.0%' : '生成 80.0%').waitFor({timeout:3000});
      if (width === 1440 && en) {
        await panelLanguage('zh-CN');
        if (await frame.locator('#detail-title').textContent() !== '请求详情' ||
            !await frame.locator('#dismiss').evaluate(node => node === document.activeElement)) {
          throw new Error('切换语言后详情未更新或焦点丢失');
        }
        await panelLanguage('en');
        if (await frame.locator('#detail-title').textContent() !== 'Request details' ||
            !(await frame.locator('#detail ol').textContent()).includes('Request started')) {
          throw new Error('详情时间线未切换到英文');
        }
      }
      if (await frame.locator('#detail').evaluate(el => el.scrollWidth > el.clientWidth)) {
        throw new Error(`详情在 ${width}px 出现横向滚动`);
      }
      const scrollTop = () => frame.locator('.scroll').evaluate(el => el.scrollTop);
      const before = await scrollTop();
      await page.keyboard.press('k');
      await frame.locator('#detail-position').filter({hasText:'2 / 3'}).waitFor({timeout:3000});
      if (await scrollTop() !== before) throw new Error('切换详情时滚动了背景列表');
      await frame.locator('#dismiss').click({timeout:2000});
      if (!await rows.last().evaluate(el => el === document.activeElement)) throw new Error('关闭详情后未恢复行焦点');
      await frame.locator('#open-settings').click();
      await frame.locator('.alias-row').waitFor({timeout:3000});
      await clearOfHost('#settings-close');
      const inputs = frame.locator('.alias-row input');
      if (await inputs.evaluateAll(els => els.some(el => el.clientWidth < 160))) {
        throw new Error(`计费别名输入框在 ${width}px 过窄`);
      }
      if (width === 320 && en) {
        await inputs.first().fill('unsaved-model');
        await inputs.last().fill('');
        await frame.locator('#settings-save').click();
        if (await frame.locator('#settings-status').textContent() !== 'Enter the pricing model.') {
          throw new Error('英文别名校验提示缺失');
        }
        await panelLanguage('zh-CN');
        if (await frame.locator('#settings-status').textContent() !== '请填写计价模型。' ||
            await inputs.first().inputValue() !== 'unsaved-model' || !await inputs.last().evaluate(n => n === document.activeElement)) {
          throw new Error('切换面板语言时丢失未保存的别名、提示或焦点');
        }
      }
      await page.keyboard.press('Escape');
      await frame.locator('#settings').waitFor({state:'hidden',timeout:3000});
    }
    // 同一浏览器内再打开独立页面，应生成不同的页面 ID。锁定时两页都应退出。
    const embedded = Array.from(viewers).at(-1);
    const other = await page.context().newPage();
    try {
      await other.route(management, mock);
      await page.evaluate(name => localStorage.setItem(name, '{"state":{"language":"zh-CN"}}'), panelKey);
      await other.goto(url.href);
      await other.locator('tbody tr').first().waitFor({timeout:3000});
      if (await other.locator('html').getAttribute('lang') !== 'en') throw new Error('嵌入时改写了独立页语言');
      await other.locator('#language').click();
      await other.getByRole('menuitem', {name:'Follow panel'}).click();
      await other.locator('html[lang="zh-CN"]').waitFor({timeout:3000});
      await page.evaluate(name => localStorage.setItem(name, '{"state":{"language":"en"}}'), panelKey);
      await other.locator('html[lang="en"]').waitFor({timeout:3000});
      if (await frame.locator('html').getAttribute('lang') !== 'zh-CN') throw new Error('存储变更覆盖了当前面板语言');
      const standalone = Array.from(viewers).at(-1);
      if (!embedded || !standalone || embedded === standalone) throw new Error('多个页面复用了同一个 ID');
      await other.locator('#logout').click();
      await frame.locator('#key').waitFor({timeout:3000});
      for (let i = 0; i < 30 && (viewers.has(embedded) || viewers.has(standalone)); i++) await page.waitForTimeout(50);
      if (viewers.has(embedded) || viewers.has(standalone)) throw new Error('跨页锁定后仍在监听');
    } finally {
      await other.close();
    }
    if (await frame.locator('tbody tr').count()) throw new Error('其他页面锁定后仍显示日志');
    return '中英文嵌入布局、语言联动、自动连接、多页监听和跨页锁定通过';
  } finally {
    await page.evaluate(keys => keys.forEach(name => localStorage.removeItem(name)), [storageKey,preference,panelKey]);
    if (viewport) await page.setViewportSize(viewport);
    await page.goto(url.href);
    await page.unrouteAll({behavior:'wait'});
  }
}
