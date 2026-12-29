<script>
  import {
    app,
    pageLimit,
    moreStatuses,
    setStatus,
    resetFilters,
    onQueryInput,
    clearQuery,
    clearRecords,
    toggleActiveFilter,
    openDetail,
    closeInspector,
    stepDetail,
    changeOffset,
    updatePrices,
    openSettings,
    lock,
    submitAuth,
    retryConnect,
    setPaused,
    triggerReload,
    handleVisibilityChange,
    handleStorage,
    handlePageHide,
    handlePageShow,
    handleKeydown
  } from './lib/app.svelte.js';
  import {theme, toggleTheme, stopTheme} from './lib/theme.svelte.js';
  import {toastState} from './lib/toast.svelte.js';
  import {number, time} from './lib/format.js';
  import Row from './components/Row.svelte';
  import Detail from './components/Detail.svelte';
  import Settings from './components/Settings.svelte';
  import ModelIconSprite from './components/ModelIconSprite.svelte';

  const tabs = [
    {value: 'all', label: '全部'},
    {value: 'active', label: '进行中'},
    {value: 'succeeded', label: '成功'},
    {value: 'failed', label: '失败'}
  ];

  let queryEl = $state(null);
  let clearDialog = $state(null);

  let snapshot = $derived(app.snapshot);
  let items = $derived(snapshot?.items ?? []);
  let navIdx = $derived(app.selected ? items.findIndex(r => r.id === app.selected) : -1);
  let hasNav = $derived(navIdx >= 0 && items.length > 0);
  let filtered = $derived(app.currentStatus !== 'all' || app.query.trim().length > 0);
  let emptyVisible = $derived(!!snapshot && snapshot.total === 0);
  let freshLabel = $derived(app.paused ? '已暂停' : '最近刷新');
  let freshTime = $derived(snapshot ? time(snapshot.server_time_ms) : '');
  let activeText = $derived(snapshot ? `${snapshot.active_count} 进行中` : '');
  let countText = $derived(snapshot ? `共 ${number(snapshot.total)} 条记录` : '');
  let pageText = $derived(snapshot ? `${1 + app.offset / pageLimit} / ${Math.max(1, Math.ceil(snapshot.total / pageLimit))}` : '');
  let detailPosition = $derived(hasNav ? `${navIdx + 1} / ${items.length}` : '');
  let statusMoreValue = $derived(moreStatuses.has(app.currentStatus) ? app.currentStatus : '');
  let priceLabel = $derived(app.price.busy ? '更新中…' : '更新价格');
  let toggleLabel = $derived(app.paused ? '恢复' : '暂停');

  function submit(event) {
    event.preventDefault();
    submitAuth();
  }

  function queryKeydown(event) {
    if (event.isComposing || event.key !== 'Escape') return;
    if (app.query) {
      event.preventDefault();
      clearQuery();
    } else {
      event.currentTarget.blur();
    }
  }

  function onClearQuery() {
    clearQuery();
    queryEl?.focus();
  }

  function confirmClear() {
    app.clearError = '';
    clearDialog.showModal();
  }

  function onStatusMore(event) {
    setStatus(event.currentTarget.value || 'all', true);
  }

  function onPageHide() {
    stopTheme();
    handlePageHide();
  }
</script>

<svelte:window onkeydown={handleKeydown} onstorage={handleStorage} onpagehide={onPageHide} onpageshow={handlePageShow} />
<svelte:document onvisibilitychange={handleVisibilityChange} />

<svg class="icons" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
  <symbol id="pulse" viewBox="0 0 24 24"><path d="M2 12h5l3-9 4 18 3-9h5"/></symbol>
  <symbol id="search" viewBox="0 0 24 24"><circle cx="10.5" cy="10.5" r="6.5"/><path d="m15.5 15.5 5 5"/></symbol>
  <symbol id="refresh" viewBox="0 0 24 24"><path d="M20 10a8 8 0 1 0-1 7M20 4v6h-6"/></symbol>
  <symbol id="price-tag" viewBox="0 0 24 24"><path d="M3 4a1 1 0 0 1 1-1h8l9 9-9 9-9-9Z"/><circle cx="8" cy="8" r="1.2"/></symbol>
  <symbol id="moon" viewBox="0 0 24 24"><path d="M21 13A9 9 0 0 1 11 3a9 9 0 1 0 10 10Z"/></symbol>
  <symbol id="sun" viewBox="0 0 24 24"><circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1 1m12 12 1 1M5 19l1-1M18 6l1-1"/></symbol>
  <symbol id="lock" viewBox="0 0 24 24"><rect x="4" y="10" width="16" height="11" rx="3"/><path d="M7 10V7a5 5 0 0 1 10 0v3m-5 5v2"/></symbol>
  <symbol id="bookmark" viewBox="0 0 24 24"><path d="M6 3h12a1 1 0 0 1 1 1v17l-7-5-7 5V4a1 1 0 0 1 1-1Z"/></symbol>
  <symbol id="pause" viewBox="0 0 24 24"><path stroke-width="2.4" d="M8.5 5.5v13M15.5 5.5v13"/></symbol>
  <symbol id="play" viewBox="0 0 24 24"><path d="M7 4.5v15l12-7.5Z"/></symbol>
  <symbol id="close" viewBox="0 0 24 24"><path d="m6.5 6.5 11 11M6.5 17.5l11-11"/></symbol>
  <symbol id="next" viewBox="0 0 24 24"><path d="m9 6 6 6-6 6"/></symbol>
  <symbol id="chevron-up" viewBox="0 0 24 24"><path d="m6 15 6-6 6 6"/></symbol>
  <symbol id="chevron-down" viewBox="0 0 24 24"><path d="m6 9 6 6 6-6"/></symbol>
  <symbol id="alert" viewBox="0 0 24 24"><circle cx="12" cy="12" r="9"/><path d="M12 8v5m0 3.5h.01"/></symbol>
  <symbol id="reset" viewBox="0 0 24 24"><path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/></symbol>
  <symbol id="settings-icon" viewBox="0 0 24 24"><path d="M4 7h9m4 0h3M4 17h3m4 0h9"/><circle cx="15" cy="7" r="2"/><circle cx="9" cy="17" r="2"/></symbol>
  <symbol id="plus" viewBox="0 0 24 24"><path d="M5 12h14M12 5v14"/></symbol>
  <symbol id="trash" viewBox="0 0 24 24"><path d="M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7"/></symbol>
</svg>
<ModelIconSprite />

<main inert={app.inspectorOpen || app.settings.open}>
  <header>
    <div class="brand">
      <h1>实时请求</h1>
      <button
        id="active"
        class={['badge active', (snapshot?.active_count ?? 0) > 0 && 'has-live', app.currentStatus === 'active' && 'is-filtering']}
        type="button"
        title="点击切换仅看进行中"
        aria-pressed={String(app.currentStatus === 'active')}
        hidden={!snapshot}
        onclick={toggleActiveFilter}
      >{activeText}</button>
    </div>
    <div class="actions">
      <span id="fresh" class="fresh" data-state={app.paused ? 'paused' : 'live'} hidden={!snapshot} title={`${freshLabel} ${freshTime}`}>
        <span class="fresh-label">{freshLabel}</span>
        <span class="fresh-time mono">{freshTime}</span>
      </span>
      <button id="theme" class="icon-btn" type="button" title={theme.label} aria-label={theme.label} onclick={toggleTheme}><svg aria-hidden="true"><use href={`#${theme.icon}`} /></svg></button>
      <button id="logout" class="icon-btn" type="button" hidden={!snapshot} title="忘记密钥并锁定" aria-label="忘记密钥并锁定" onclick={() => lock()}><svg aria-hidden="true"><use href="#lock" /></svg></button>
    </div>
  </header>

  <section id="auth" hidden={!!snapshot}>
    <form class="panel auth-card" autocomplete="off" hidden={app.restoreVisible} onsubmit={submit}>
      <label class="key" for="key"><svg aria-hidden="true"><use href="#lock" /></svg>管理密钥</label>
      <div class="field">
        <input id="key" type="password" required placeholder="请输入 CPA 管理密钥" autocomplete="off" maxlength="2048" value={app.keyInput} disabled={app.formBusy} oninput={e => app.keyInput = e.currentTarget.value} />
        <label class="remember" title="在此浏览器记住管理密钥" hidden={!app.rememberVisible}>
          <input id="remember" type="checkbox" autocomplete="off" aria-label="在此浏览器记住管理密钥" aria-describedby="remember-note" checked={app.rememberChecked} disabled={app.formBusy} onchange={e => app.rememberChecked = e.currentTarget.checked} />
          <svg aria-hidden="true"><use href="#bookmark" /></svg>
        </label>
      </div>
      <small id="remember-note">将在此浏览器明文保存密钥，退出 CPA 面板不会清除。</small>
      {#if app.hint}<p id="hint" role="alert">{app.hint}</p>{/if}
      <button class="primary" type="submit" disabled={app.formBusy}>{app.formBusy ? '正在连接…' : '进入'}</button>
    </form>
    <div id="restore" class="panel auth-card" hidden={!app.restoreVisible}>
      <p id="restore-status" role="status" class={app.retryVisible ? 'failed' : undefined}><svg aria-hidden="true"><use href={app.retryVisible ? '#alert' : '#refresh'}/></svg>{app.restoreStatus}</p>
      <button id="retry" class="primary" type="button" hidden={!app.retryVisible} onclick={retryConnect}>重新连接</button>
      <button id="forget" class="btn-ghost" type="button" onclick={() => lock()}>忘记密钥</button>
    </div>
  </section>

  <section id="log" class="panel" hidden={!snapshot}>
    <div class="toolbar">
      <div class="toolbar-filters">
        <div class={['search', app.query.length > 0 && 'has-value']}>
          <svg class="search-icon" aria-hidden="true"><use href="#search" /></svg>
          <input
            id="query"
            type="search"
            aria-label="搜索模型、供应商、账号索引或 IP"
            placeholder="搜索模型、供应商、账号索引或 IP"
            maxlength="64"
            autocomplete="off"
            value={app.query}
            bind:this={queryEl}
            oninput={e => onQueryInput(e.currentTarget.value)}
            onkeydown={queryKeydown}
          />
          <kbd class="kbd" aria-hidden="true">/</kbd>
          <button id="clear-query" class="clear-btn" type="button" hidden={app.query.length === 0} aria-label="清空搜索" onclick={onClearQuery}><svg aria-hidden="true"><use href="#close" /></svg></button>
        </div>
        <div class="status-segment" role="group" aria-label="按请求状态筛选">
          {#each tabs as tab}
            <button class="status-tab" type="button" data-status={tab.value} aria-pressed={String(app.currentStatus === tab.value)} onclick={() => setStatus(tab.value, true)}>{tab.label}</button>
          {/each}
          <div class={['select-wrap status-more-wrap', statusMoreValue !== '' && 'is-active']}>
            <select id="status-more" aria-label="更多请求状态" value={statusMoreValue} onchange={onStatusMore}>
              <option value="">更多</option>
              <option value="rejected">被拒绝</option>
              <option value="canceled">已取消</option>
              <option value="unknown">未知</option>
            </select>
            <svg class="select-arrow" aria-hidden="true"><use href="#chevron-down" /></svg>
          </div>
        </div>
        <button id="reset-filters" class="btn-ghost" type="button" disabled={!filtered} aria-label="重置筛选" title="清除搜索与状态筛选" onclick={resetFilters}><svg aria-hidden="true"><use href="#reset" /></svg><span>重置</span></button>
      </div>
      <div class="actions">
        <button id="open-settings" class="icon-btn" type="button" title="设置" aria-label="设置" aria-haspopup="dialog" onclick={openSettings}><svg aria-hidden="true"><use href="#settings-icon" /></svg></button>
        <button id="update-prices" class="btn-ghost" type="button" title="从 Models.dev 更新模型价格，仅用于后续用量" disabled={app.price.busy} onclick={updatePrices}><svg aria-hidden="true"><use href={`#${app.price.busy ? 'refresh' : 'price-tag'}`} /></svg><span>{priceLabel}</span></button>
        <span class="toolbar-sep" aria-hidden="true"></span>
        <button id="toggle" class={['btn-secondary', app.paused && 'paused']} type="button" aria-pressed={String(app.paused)} title="暂停或恢复自动刷新 (P)" onclick={() => setPaused(!app.paused)}><svg aria-hidden="true"><use href={`#${app.paused ? 'play' : 'pause'}`} /></svg><span>{toggleLabel}</span></button>
        <button id="reload" class="btn-secondary" type="button" title="立即刷新 (R)" onclick={triggerReload}><svg aria-hidden="true"><use href="#refresh" /></svg><span>刷新</span></button>
      </div>
    </div>
    <div id="price-status" class={['banner', app.price.success && 'success']} role="status" hidden={!app.price.message}>{app.price.message}</div>
    <div id="storage-warning" class="banner" role="status" hidden={!app.storageWarning}>浏览器未能保存密钥，本次连接仅在当前页面有效。</div>
    <div id="warning" class="banner" role="status" hidden={!app.warning}><svg aria-hidden="true"><use href="#alert" /></svg><span>{app.warning}</span></div>
    <div class="workspace">
      <div class="log-pane">
        <div class="scroll">
          <table aria-label="请求日志">
            <thead>
              <tr>
                <th>时间</th>
                <th>模型</th>
                <th>供应商 / 账号</th>
                <th title="优先取 X-Forwarded-For；局域网 IP 通过系统解析反查主机名">访问 IP</th>
                <th>状态</th>
                <th title="总耗时与首 Token 延迟 (TTFT)">延迟</th>
                <th title="输入 / 输出 Token，及缓存读取与缓存命中率">Token / 缓存</th>
                <th title="输出 Token ÷ (耗时 - TTFT)">生成速度</th>
                <th title="最后一次尝试的文本 Token 等价成本（美元），非实际扣费">预估成本</th>
                <th aria-label="查看详情"></th>
              </tr>
            </thead>
            <tbody>
              {#each items as item (item.id)}
                <Row item={item} accounts={app.accounts} hosts={app.hosts} selected={app.selected === item.id} onopen={openDetail} />
              {/each}
            </tbody>
          </table>
          <div id="empty" hidden={!emptyVisible}>
            <span class="empty-icon" aria-hidden="true"><svg><use href="#pulse" /></svg></span>
            <div class="empty-copy">
              <strong>{filtered ? '没有匹配的请求' : '暂无请求记录'}</strong>
              <span>{filtered ? '请尝试其他关键词或状态筛选。' : app.paused ? '已暂停自动刷新，可手动刷新或恢复。' : '新的模型请求会自动出现在这里。'}</span>
            </div>
            <button id="empty-reset" class="btn-secondary" type="button" hidden={!filtered} onclick={resetFilters}>重置筛选</button>
          </div>
        </div>
        <footer>
          <div class="actions">
            <span id="count">{countText}</span>
            <button id="clear-records" class="btn-ghost" type="button" aria-haspopup="dialog" aria-label="清空记录" title="清空所有页面的请求记录" disabled={!filtered && !snapshot?.total && !snapshot?.dropped} onclick={confirmClear}>
              <svg aria-hidden="true"><use href="#trash" /></svg><span>清空记录</span>
            </button>
          </div>
          <div class="actions pager">
            <button id="prev" type="button" aria-label="上一页" disabled={!snapshot || app.offset === 0} onclick={() => changeOffset(-pageLimit)}><svg aria-hidden="true"><use href="#next" /></svg></button>
            <span id="page" class="mono">{pageText}</span>
            <button id="nextPage" type="button" aria-label="下一页" disabled={!snapshot || app.offset + pageLimit >= snapshot.total} onclick={() => changeOffset(pageLimit)}><svg aria-hidden="true"><use href="#next" /></svg></button>
          </div>
        </footer>
      </div>
    </div>
  </section>
</main>

<!-- svelte-ignore a11y_click_events_have_key_events a11y_no_static_element_interactions -->
<div id="inspector-backdrop" class="inspector-backdrop" role="presentation" hidden={!app.inspectorOpen} onclick={() => closeInspector()}></div>
<div id="inspector" class="inspector" role="dialog" aria-modal="true" aria-labelledby="detail-title" hidden={!app.inspectorOpen} inert={!app.inspectorOpen}>
  <header>
    <div class="detail-header-title">
      <h2 id="detail-title">请求详情</h2>
      <span id="detail-position" class="detail-position mono" hidden={!hasNav}>{detailPosition}</span>
    </div>
    <div class="detail-header-actions">
      <div class="detail-nav">
        <button id="detail-prev" class="icon-btn" type="button" title="上一条 (↑)" aria-label="上一条请求" disabled={!hasNav || navIdx <= 0} onclick={() => stepDetail(-1)}><svg aria-hidden="true"><use href="#chevron-up" /></svg></button>
        <button id="detail-next" class="icon-btn" type="button" title="下一条 (↓)" aria-label="下一条请求" disabled={!hasNav || navIdx >= items.length - 1} onclick={() => stepDetail(1)}><svg aria-hidden="true"><use href="#chevron-down" /></svg></button>
      </div>
      <button id="dismiss" class="icon-btn" type="button" title="关闭详情 (Esc)" aria-label="关闭详情" onclick={() => closeInspector()}><svg aria-hidden="true"><use href="#close" /></svg></button>
    </div>
  </header>
  {#if app.detailWarning}<p id="detail-warning" class="banner" role="status">{app.detailWarning}</p>{/if}
  <!-- svelte-ignore a11y_no_noninteractive_tabindex (抽屉内容需要支持键盘滚动) -->
  <div id="detail" role="region" aria-label="详情内容" aria-busy={app.detail?.kind === 'loading'} tabindex="0">
    {#if app.detail?.kind === 'loading' && !app.detail.data}
      <div class="detail-skeleton" aria-busy="true">
        <span class="visually-hidden" role="status">正在读取详情…</span>
        <span class="skel-line skel-line--sm" aria-hidden="true"></span>
        <span class="skel-line skel-line--lg" aria-hidden="true"></span>
        <div class="skel-kpi" aria-hidden="true"><span></span><span></span><span></span><span></span></div>
        <div class="skel-rows" aria-hidden="true"><span></span><span></span><span></span><span></span></div>
      </div>
    {:else if app.detail?.kind === 'error'}
      <div class="detail-error">
        <svg aria-hidden="true"><use href="#alert" /></svg>
        <p role="alert">{app.detail.message}</p>
        {#if app.detail.retry}
          <button class="btn-secondary" type="button" onclick={() => openDetail(app.selected)}>重新读取</button>
        {:else}
          <button class="btn-secondary" type="button" onclick={() => closeInspector()}>返回列表</button>
        {/if}
      </div>
    {:else if app.detail?.data}
      {#key app.detail.data.id}
        <div class="detail-record">
          <Detail detail={app.detail.data} loading={app.detail.kind === 'loading'} accounts={app.accounts} hosts={app.hosts} />
        </div>
      {/key}
    {/if}
  </div>
</div>

<Settings />

{#if snapshot}
  <dialog id="clear-dialog" bind:this={clearDialog} aria-labelledby="clear-title" aria-describedby="clear-description" oncancel={event => { if (app.clearing) event.preventDefault(); }}>
    <h2 id="clear-title">清空全部记录？</h2>
    <p id="clear-description">将清空所有页面的记录，包括筛选隐藏的记录和进行中的记录。清空后无法恢复。正在执行的请求不受影响，新请求仍会记录。</p>
    {#if app.clearError}<p role="alert">{app.clearError}</p>{/if}
    <div class="actions">
      <button class="btn-secondary" type="button" disabled={app.clearing} onclick={() => clearDialog.close()}>{app.clearError ? '返回列表' : '取消'}</button>
      {#if !app.clearError}
        <button id="confirm-clear" type="button" disabled={app.clearing} onclick={clearRecords}>{app.clearing ? '清空中…' : '确认清空'}</button>
      {/if}
    </div>
  </dialog>
{/if}

{#if snapshot && toastState.message}
  <div id="toast" class="toast" role="status" aria-live="polite">{toastState.message}</div>
{/if}
