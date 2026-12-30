<script>
  import {
    app,
    pageLimit,
    statusTabs,
    setStatus,
    resetFilters,
    onQueryInput,
    clearQuery,
    clearSessionFilter,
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
    restoreKey,
    handleKeydown
  } from './lib/app.svelte.js';
  import {theme, toggleTheme, startTheme, stopTheme} from './lib/theme.svelte.js';
  import {toastState} from './lib/toast.svelte.js';
  import {time} from './lib/format.js';
  import {language, startLanguage, statusText, stopLanguage, t} from './lib/i18n.svelte.js';
  import LanguageMenu from './components/LanguageMenu.svelte';
  import StatusMoreMenu from './components/StatusMoreMenu.svelte';
  import Row from './components/Row.svelte';
  import Detail from './components/Detail.svelte';
  import SessionId from './components/SessionId.svelte';
  import Settings from './components/Settings.svelte';
  import ModelIconSprite from './components/ModelIconSprite.svelte';

  let queryEl = $state(null);
  let clearDialog = $state(null);

  let snapshot = $derived(app.snapshot);
  let items = $derived(snapshot?.items ?? []);
  let navIdx = $derived(app.selected ? items.findIndex(r => r.id === app.selected) : -1);
  let hasNav = $derived(navIdx >= 0 && items.length > 0);
  let filtered = $derived(app.currentStatus !== 'all' || app.query.trim().length > 0 || !!app.sessionFilter);
  let emptyVisible = $derived(!!snapshot && snapshot.total === 0);
  let themeLabel = $derived(t(theme.icon === 'sun' ? 'lightTheme' : 'darkTheme'));
  let freshLabel = $derived(t(app.paused ? 'paused' : 'lastRefresh'));
  let freshTime = $derived(snapshot ? time(snapshot.server_time_ms) : '');
  let activeText = $derived(snapshot ? t('activeCount', snapshot.active_count) : '');
  let countText = $derived(snapshot ? t('recordCount', snapshot.total) : '');
  let pageText = $derived(snapshot ? `${1 + app.offset / pageLimit} / ${Math.max(1, Math.ceil(snapshot.total / pageLimit))}` : '');
  let detailPosition = $derived(hasNav ? `${navIdx + 1} / ${items.length}` : '');
  let priceLabel = $derived(t(app.price.busy ? 'updating' : 'updatePrices'));
  let toggleLabel = $derived(t(app.paused ? 'resume' : 'pause'));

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

  function onClearSession(event) {
    clearSessionFilter();
    // 键盘操作时归还焦点，触屏清除时避免唤起软键盘。
    if (event.detail === 0) queryEl?.focus({preventScroll: true});
  }

  function confirmClear() {
    app.clearError = '';
    clearDialog.showModal();
  }

  function onPageHide() {
    stopLanguage();
    stopTheme();
    handlePageHide();
  }

  function onPageShow(event) {
    if (!event.persisted) return;
    startLanguage();
    startTheme();
    restoreKey();
  }
</script>

<svelte:head>
  <title>{t('pageTitle')}</title>
  <meta name="description" content={t('pageDescription')} />
</svelte:head>

<svelte:window onkeydown={handleKeydown} onstorage={handleStorage} onpagehide={onPageHide} onpageshow={onPageShow} />
<svelte:document onvisibilitychange={handleVisibilityChange} />

<svg class="icons" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
  <symbol id="pulse" viewBox="0 0 24 24"><path d="M2 12h5l3-9 4 18 3-9h5"/></symbol>
  <symbol id="search" viewBox="0 0 24 24"><circle cx="10.5" cy="10.5" r="6.5"/><path d="m15.5 15.5 5 5"/></symbol>
  <symbol id="filter" viewBox="0 0 24 24"><path d="M3 4h18l-7 8v6l-4 2v-8Z"/></symbol>
  <symbol id="copy" viewBox="0 0 24 24"><rect x="9" y="9" width="12" height="12" rx="2"/><path d="M15 6V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h1"/></symbol>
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
      <h1>{t('title')}</h1>
      <button
        id="active"
        class={['badge active', (snapshot?.active_count ?? 0) > 0 && 'has-live', app.currentStatus === 'active' && 'is-filtering']}
        type="button"
        title={t('toggleActive')}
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
      {#if !language.followsParent}<LanguageMenu />{/if}
      <button id="theme" class="icon-btn" type="button" title={themeLabel} aria-label={themeLabel} onclick={toggleTheme}><svg aria-hidden="true"><use href={`#${theme.icon}`} /></svg></button>
      <button id="logout" class="icon-btn" type="button" hidden={!snapshot} title={t('lock')} aria-label={t('lock')} onclick={() => lock()}><svg aria-hidden="true"><use href="#lock" /></svg></button>
    </div>
  </header>

  <section id="auth" hidden={!!snapshot}>
    <form class="panel auth-card" autocomplete="off" novalidate hidden={app.restoreVisible} onsubmit={submit}>
      <label class="key" for="key"><svg aria-hidden="true"><use href="#lock" /></svg>{t('managementKey')}</label>
      <div class="field">
        <input id="key" type="password" required aria-describedby={app.hint || app.forgetFailed ? 'hint' : undefined} placeholder={t('keyPlaceholder')} autocomplete="off" maxlength="2048" value={app.keyInput} disabled={app.formBusy} oninput={e => app.keyInput = e.currentTarget.value} />
        <label class="remember" title={t('remember')} hidden={!app.rememberVisible}>
          <input id="remember" type="checkbox" autocomplete="off" aria-label={t('remember')} aria-describedby="remember-note" checked={app.rememberChecked} disabled={app.formBusy} onchange={e => app.rememberChecked = e.currentTarget.checked} />
          <svg aria-hidden="true"><use href="#bookmark" /></svg>
        </label>
      </div>
      <small id="remember-note">{t('rememberNote')}</small>
      {#if app.hint || app.forgetFailed}
        <p id="hint" role="alert">{t(app.hint)}{#if app.forgetFailed} {t('forgetFailed')}{/if}</p>
      {/if}
      <button class="primary" type="submit" disabled={app.formBusy}>{t(app.formBusy ? 'connecting' : 'connect')}</button>
    </form>
    <div id="restore" class="panel auth-card" hidden={!app.restoreVisible}>
      <p id="restore-status" role="status" class={app.retryVisible ? 'failed' : undefined}><svg aria-hidden="true"><use href={app.retryVisible ? '#alert' : '#refresh'}/></svg>{t(app.retryVisible ? 'autoConnectFailed' : 'autoConnecting')}</p>
      <button id="retry" class="primary" type="button" hidden={!app.retryVisible} onclick={retryConnect}>{t('reconnect')}</button>
      <button id="forget" class="btn-ghost" type="button" onclick={() => lock()}>{t('forget')}</button>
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
            aria-label={t('search')}
            placeholder={t('searchPlaceholder')}
            maxlength="64"
            autocomplete="off"
            value={app.query}
            bind:this={queryEl}
            oninput={e => onQueryInput(e.currentTarget.value)}
            onkeydown={queryKeydown}
          />
          <kbd class="kbd" aria-hidden="true">/</kbd>
          <button id="clear-query" class="clear-btn" type="button" hidden={app.query.length === 0} aria-label={t('clearSearch')} onclick={onClearQuery}><svg aria-hidden="true"><use href="#close" /></svg></button>
        </div>
        <div class="status-segment" role="group" aria-label={t('filterByStatus')}>
          {#each statusTabs as tab}
            <button class="status-tab" type="button" data-status={tab} aria-pressed={String(app.currentStatus === tab)} onclick={() => setStatus(tab, true)}>{statusText(tab)}</button>
          {/each}
          <StatusMoreMenu />
        </div>
        <button id="reset-filters" class="btn-ghost" type="button" disabled={!filtered} aria-label={t('resetFilters')} title={t('resetHint')} onclick={resetFilters}><svg aria-hidden="true"><use href="#reset" /></svg><span>{t('reset')}</span></button>
      </div>
      <div class="actions">
        <button id="open-settings" class="icon-btn" type="button" title={t('settings')} aria-label={t('settings')} aria-haspopup="dialog" onclick={openSettings}><svg aria-hidden="true"><use href="#settings-icon" /></svg></button>
        <button id="update-prices" class="btn-ghost" type="button" aria-label={priceLabel} title={t('updateHint')} disabled={app.price.busy} onclick={updatePrices}><svg aria-hidden="true"><use href={`#${app.price.busy ? 'refresh' : 'price-tag'}`} /></svg><span>{priceLabel}</span></button>
        <span class="toolbar-sep" aria-hidden="true"></span>
        <button id="toggle" class={['btn-secondary', app.paused && 'paused']} type="button" aria-pressed={String(app.paused)} aria-label={toggleLabel} title={t('togglePause')} onclick={() => setPaused(!app.paused)}><svg aria-hidden="true"><use href={`#${app.paused ? 'play' : 'pause'}`} /></svg><span>{toggleLabel}</span></button>
        <button id="reload" class="btn-secondary" type="button" aria-label={t('refresh')} title={t('refreshNow')} onclick={triggerReload}><svg aria-hidden="true"><use href="#refresh" /></svg><span>{t('refresh')}</span></button>
      </div>
    </div>
    <div id="price-status" class={['banner', app.price.success && 'success']} role="status" hidden={!app.price.message}>{t(app.price.message, app.price.models)}</div>
    <div id="storage-warning" class="banner" role="status" hidden={!app.storageWarning}>{t('storageWarning')}</div>
    <div id="warning" class="banner" role="status" hidden={!app.warning}><svg aria-hidden="true"><use href="#alert" /></svg><span>{t(app.warning, snapshot?.dropped)}</span></div>
    {#if app.sessionFilter}
      <div id="session-filter-bar" class="session-filter-bar">
        <span class="session-filter-kind"><svg aria-hidden="true"><use href="#filter" /></svg>{t('sessionFilterLabel')}</span>
        <SessionId value={app.sessionFilter.label} />
        {#if app.sessionFilter.inferred}<span class="session-inferred-tag" title={t('sessionInferredNotice')}>{t('sessionInferred')}</span>{/if}
        <button id="clear-session-filter" class="btn-ghost" type="button" aria-label={t('clearSessionFilter')} title={t('clearSessionFilter')} onclick={onClearSession}>
          <svg aria-hidden="true"><use href="#close" /></svg>{t('clearFilterShort')}
        </button>
      </div>
    {/if}
    <div class="workspace">
      <div class="log-pane">
        <div class="scroll">
          <table aria-label={t('requestLog')}>
            <thead>
              <tr>
                <th>{t('time')}</th>
                <th>{t('model')}</th>
                <th>{t('providerAccount')}</th>
                <th title={t('ipHint')}>{t('clientIP')}</th>
                <th>{t('status')}</th>
                <th title={t('latencyHint')}>{t('latency')}</th>
                <th title={t('tokensHint')}>{t('tokensCache')}</th>
                <th title={t('speedHint')}>{t('speed')}</th>
                <th title={t('costHint')}>{t('estimatedCost')}</th>
                <th aria-label={t('viewDetails')}></th>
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
              <strong>{t(filtered ? 'noMatches' : 'noRequests')}</strong>
              <span>{t(app.sessionFilter ? 'noSessionMatches' : filtered ? 'tryFilters' : app.paused ? 'pausedHint' : 'waiting')}</span>
            </div>
            <button id="empty-reset" class="btn-secondary" type="button" hidden={!filtered} onclick={resetFilters}>{t('resetFilters')}</button>
          </div>
        </div>
        <footer>
          <div class="actions">
            <span id="count">{countText}</span>
            <button id="clear-records" class="btn-ghost" type="button" aria-haspopup="dialog" aria-label={t('clearRecords')} title={t('clearHint')} disabled={!filtered && !snapshot?.total && !snapshot?.dropped} onclick={confirmClear}>
              <svg aria-hidden="true"><use href="#trash" /></svg><span>{t('clearRecords')}</span>
            </button>
          </div>
          <div class="actions pager">
            <button id="prev" type="button" aria-label={t('previousPage')} disabled={!snapshot || app.offset === 0} onclick={() => changeOffset(-pageLimit)}><svg aria-hidden="true"><use href="#next" /></svg></button>
            <span id="page" class="mono">{pageText}</span>
            <button id="nextPage" type="button" aria-label={t('nextPage')} disabled={!snapshot || app.offset + pageLimit >= snapshot.total} onclick={() => changeOffset(pageLimit)}><svg aria-hidden="true"><use href="#next" /></svg></button>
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
      <h2 id="detail-title">{t('details')}</h2>
      <span id="detail-position" class="detail-position mono" hidden={!hasNav}>{detailPosition}</span>
    </div>
    <div class="detail-header-actions">
      <div class="detail-nav">
        <button id="detail-prev" class="icon-btn" type="button" title={t('previous')} aria-label={t('previousRequest')} disabled={!hasNav || navIdx <= 0} onclick={() => stepDetail(-1)}><svg aria-hidden="true"><use href="#chevron-up" /></svg></button>
        <button id="detail-next" class="icon-btn" type="button" title={t('next')} aria-label={t('nextRequest')} disabled={!hasNav || navIdx >= items.length - 1} onclick={() => stepDetail(1)}><svg aria-hidden="true"><use href="#chevron-down" /></svg></button>
      </div>
      <button id="dismiss" class="icon-btn" type="button" title={`${t('closeDetails')} (Esc)`} aria-label={t('closeDetails')} onclick={() => closeInspector()}><svg aria-hidden="true"><use href="#close" /></svg></button>
    </div>
  </header>
  {#if app.detailWarning}<p id="detail-warning" class="banner" role="status">{t(app.detailWarning)}</p>{/if}
  <!-- svelte-ignore a11y_no_noninteractive_tabindex (抽屉内容需要支持键盘滚动) -->
  <div id="detail" role="region" aria-label={t('detailContent')} aria-busy={app.detail?.kind === 'loading'} tabindex="0">
    {#if app.detail?.kind === 'loading' && !app.detail.data}
      <div class="detail-skeleton" aria-busy="true">
        <span class="visually-hidden" role="status">{t('loadingDetail')}</span>
        <span class="skel-line skel-line--sm" aria-hidden="true"></span>
        <span class="skel-line skel-line--lg" aria-hidden="true"></span>
        <div class="skel-kpi" aria-hidden="true"><span></span><span></span><span></span><span></span></div>
        <div class="skel-rows" aria-hidden="true"><span></span><span></span><span></span><span></span></div>
      </div>
    {:else if app.detail?.kind === 'error'}
      <div class="detail-error">
        <svg aria-hidden="true"><use href="#alert" /></svg>
        <p role="alert">{t(app.detail.message)}</p>
        {#if app.detail.retry}
          <button class="btn-secondary" type="button" onclick={() => openDetail(app.selected)}>{t('retry')}</button>
        {:else}
          <button class="btn-secondary" type="button" onclick={() => closeInspector()}>{t('backToList')}</button>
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
    <h2 id="clear-title">{t('clearTitle')}</h2>
    <p id="clear-description">{t('clearDescription')}</p>
    {#if app.clearError}<p role="alert">{t(app.clearError)}</p>{/if}
    <div class="actions">
      <button class="btn-secondary" type="button" disabled={app.clearing} onclick={() => clearDialog.close()}>{t(app.clearError ? 'backToList' : 'cancel')}</button>
      {#if !app.clearError}
        <button id="confirm-clear" type="button" disabled={app.clearing} onclick={clearRecords}>{t(app.clearing ? 'clearing' : 'confirmClear')}</button>
      {/if}
    </div>
  </dialog>
{/if}

{#if snapshot && toastState.message}
  <div id="toast" class="toast" role="status" aria-live="polite">{t(toastState.message, toastState.model)}</div>
{/if}
