// 在临时回环 CPA 的 open 页运行，模拟面板覆盖在 iframe 上的左右悬浮按钮。
async page => {
  const url = new URL(page.url());
  if (url.hostname !== '127.0.0.1' || url.pathname !== '/v0/resource/plugins/live-monitor/open') {
    throw new Error('仅在本地测试页运行');
  }
  const viewport = page.viewportSize();
  const shell = new URL('/test-embedded', url).href;
  const row = {id:'1',model:'demo',status:'active',started_ms:Date.now(),attempts:[]};
  const frame = page.frameLocator('iframe');
  const storageKey = 'cpa-live-monitor.managementKey';
  if (await page.evaluate(() => localStorage.length || sessionStorage.length)) throw new Error('请使用全新浏览器会话');
  await page.route(shell, route => route.fulfill({contentType:'text/html',body:`<!doctype html>
    <style>
      iframe {position:fixed;inset:0;width:100%;height:100%;border:0}
      aside,nav {position:fixed;top:24px;right:24px;width:178px;height:52px;background:#888}
      aside {display:none}
      @media(max-width:768px){
        nav {top:12px;right:12px;width:162px;height:48px}
        aside {display:block;top:12px;left:12px;width:48px;height:48px}
      }
    </style><iframe src="${url.pathname}"></iframe><aside></aside><nav></nav>`}));
  await page.route('**/v0/management/plugins/live-monitor/**', route => {
    if (route.request().headers().authorization !== 'Bearer synthetic-embedded') return route.fulfill({status:401});
    return route.fulfill({json:new URL(route.request().url()).pathname.endsWith('/detail') ? row :
      {server_time_ms:Date.now(),active_count:1,total:1,items:[row]}});
  });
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
    await page.goto(shell);
    await frame.locator('#key').fill('synthetic-embedded');
    await frame.locator('#remember').check();
    await frame.locator('form button').click();
    await frame.locator('tbody tr').waitFor();
    await page.reload();
    await frame.locator('tbody tr').waitFor({timeout:3000});
    for (const width of [1028,769,768,690,390,320]) {
      await page.setViewportSize({width,height:740});
      for (const selector of ['.brand','#theme','#logout','#fresh','#query']) await clearOfHost(selector);
      await frame.locator('#theme').click({timeout:2000});
      await frame.locator('tbody tr').click();
      await clearOfHost('#detail-title');
      await clearOfHost('#dismiss');
      await frame.locator('#dismiss').click({timeout:2000});
    }
    // 模拟另一页面忘记密钥，当前 iframe 应清空列表并停止轮询。
    await page.evaluate(name => localStorage.removeItem(name), storageKey);
    await frame.locator('#key').waitFor({timeout:3000});
    if (await frame.locator('tbody tr').count()) throw new Error('其他页面锁定后仍显示日志');
    return '嵌入布局和自动连接通过';
  } finally {
    await page.evaluate(name => localStorage.removeItem(name), storageKey);
    if (viewport) await page.setViewportSize(viewport);
    await page.goto(url.href);
    await page.unrouteAll({behavior:'wait'});
  }
}
