<script>
  import {app, addAlias, clearSettingsError, closeSettings, openSettings, removeAlias, saveSettings} from '../lib/app.svelte.js';

  let saveLabel = $derived(app.settings.saving ? '保存中…' : '保存');

  function onKeydown(event) {
    if (!event.isComposing && event.key === 'Enter' && event.target instanceof HTMLInputElement) {
      event.preventDefault();
      saveSettings();
    }
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events a11y_no_static_element_interactions -->
<div id="settings-backdrop" class="settings-backdrop" role="presentation" hidden={!app.settings.open} onclick={() => closeSettings()}></div>
<!-- svelte-ignore a11y_no_noninteractive_element_to_interactive_role -->
<section id="settings" class="settings-panel" role="dialog" aria-modal="true" aria-labelledby="settings-title" hidden={!app.settings.open} inert={!app.settings.open} onkeydown={onKeydown}>
  <header class="settings-header">
    <h2 id="settings-title">设置</h2>
    <button id="settings-close" class="icon-btn" type="button" title="关闭设置 (Esc)" aria-label="关闭设置" onclick={() => closeSettings()}><svg aria-hidden="true"><use href="#close"/></svg></button>
  </header>
  <div class="settings-body">
    <section class="settings-section">
      <div class="settings-copy">
        <h3>计费别名</h3>
        <p>缺少原模型单价时，按计价模型的单价估算费用。仅影响保存后的用量。</p>
      </div>
      <div id="alias-list" class="alias-list">
        {#if app.settings.loading}
          <div class="settings-skeleton" aria-busy="true">
            <span class="visually-hidden" role="status">正在读取设置…</span>
            <span aria-hidden="true"></span>
            <span aria-hidden="true"></span>
          </div>
        {:else if app.settings.loadError}
          <p class="settings-error" role="alert">未能读取计费别名，请重试。</p>
          <button class="btn-secondary settings-add" type="button" onclick={openSettings}>重新读取</button>
        {:else}
          {#each app.settings.rows as row, i (row)}
            <div class="alias-row">
              <label>
                <span>原模型</span>
                <input id={`source-${i}`} type="text" maxlength="96" placeholder="如 deepseek-v4.1-flash" autocomplete="off" spellcheck="false"
                  aria-invalid={app.settings.invalidField === `source-${i}`} disabled={app.settings.saving} oninput={clearSettingsError} bind:value={row.source} />
              </label>
              <span class="alias-arrow" aria-hidden="true">→</span>
              <label>
                <span>计价模型</span>
                <input id={`target-${i}`} type="text" maxlength="96" placeholder="如 deepseek-chat" autocomplete="off" spellcheck="false" list="cloud-models"
                  aria-invalid={app.settings.invalidField === `target-${i}`} disabled={app.settings.saving} oninput={clearSettingsError} bind:value={row.target} />
              </label>
              <button class="icon-btn" type="button" title="删除别名" aria-label="删除别名" disabled={app.settings.saving} onclick={() => removeAlias(i)}><svg aria-hidden="true"><use href="#trash"/></svg></button>
            </div>
          {/each}
        {/if}
      </div>
      {#if !app.settings.loading && !app.settings.loadError}
        <button id="alias-add" class="btn-secondary settings-add" disabled={app.settings.saving} type="button" onclick={addAlias}><svg aria-hidden="true"><use href="#plus"/></svg>添加别名</button>
        <p id="alias-hint" class="settings-hint">{app.settings.hint}</p>
      {/if}
      <datalist id="cloud-models">
        {#each app.settings.cloudModels as model}<option value={model}></option>{/each}
      </datalist>
    </section>
  </div>
  <div class="settings-footer">
    <p id="settings-status" class="settings-status" role="status">{app.settings.status}</p>
    <div class="actions">
      <button id="settings-cancel" class="btn-ghost" type="button" onclick={() => closeSettings()}>取消</button>
      <button id="settings-save" class="primary" type="button" disabled={app.settings.loading || app.settings.loadError || app.settings.saving} onclick={saveSettings}>{saveLabel}</button>
    </div>
  </div>
</section>
