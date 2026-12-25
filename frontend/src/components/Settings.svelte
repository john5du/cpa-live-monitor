<script>
  import {app, addAlias, closeSettings, removeAlias, saveSettings} from '../lib/app.svelte.js';

  let saveLabel = $derived(app.settings.saving ? '保存中…' : '保存');

  function onKeydown(event) {
    if (event.key === 'Enter' && event.target instanceof HTMLInputElement) {
      event.preventDefault();
      saveSettings();
    }
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events a11y_no_static_element_interactions -->
<div id="settings-backdrop" class="settings-backdrop" role="presentation" hidden={!app.settings.open} onclick={() => closeSettings()}></div>
<!-- svelte-ignore a11y_no_noninteractive_element_to_interactive_role -->
<section id="settings" class="settings-panel" role="dialog" aria-modal="true" aria-labelledby="settings-title" hidden={!app.settings.open} onkeydown={onKeydown}>
  <header class="settings-header">
    <h2 id="settings-title">设置</h2>
    <button id="settings-close" class="icon-btn" type="button" title="关闭设置 (Esc)" aria-label="关闭设置" onclick={() => closeSettings()}><svg aria-hidden="true"><use href="#close"/></svg></button>
  </header>
  <div class="settings-body">
    <section class="settings-section">
      <div class="settings-copy">
        <h3>计费别名</h3>
        <p>为没有价格的模型指定按另一个模型的单价估算，仅用于之后收到的用量。</p>
      </div>
      <div id="alias-list" class="alias-list">
        {#if app.settings.loading}
          <div class="settings-skeleton" aria-busy="true">
            <span class="visually-hidden" role="status">正在读取设置…</span>
            <span aria-hidden="true"></span>
            <span aria-hidden="true"></span>
          </div>
        {:else if app.settings.loadError}
          <p class="settings-error" role="alert">读取设置失败，请关闭后重试。</p>
        {:else}
          {#each app.settings.rows as row, i (row)}
            <div class="alias-row">
              <input type="text" maxlength="96" placeholder="原模型，如 deepseek-v4.1-flash" autocomplete="off" spellcheck="false" aria-label="原模型" bind:value={row.source} />
              <span class="alias-arrow">→</span>
              <input type="text" maxlength="96" placeholder="计价模型，如 deepseek-chat" autocomplete="off" spellcheck="false" aria-label="计价模型" list="cloud-models" bind:value={row.target} />
              <button class="icon-btn" type="button" title="删除别名" aria-label="删除别名" onclick={() => removeAlias(i)}><svg aria-hidden="true"><use href="#close"/></svg></button>
            </div>
          {/each}
        {/if}
      </div>
      <button id="alias-add" class="btn-secondary settings-add" type="button" onclick={() => addAlias()}>添加别名</button>
      <p id="alias-hint" class="settings-hint">{app.settings.hint}</p>
      <datalist id="cloud-models">
        {#each app.settings.cloudModels as model}<option value={model}></option>{/each}
      </datalist>
    </section>
  </div>
  <div class="settings-footer">
    <p id="settings-status" class={['settings-status', app.settings.tone === 'error' && 'error', app.settings.tone === 'success' && 'success']} role="status">{app.settings.status}</p>
    <div class="actions">
      <button id="settings-cancel" class="btn-ghost" type="button" onclick={() => closeSettings()}>取消</button>
      <button id="settings-save" class="primary" type="button" disabled={app.settings.saveDisabled} onclick={() => saveSettings()}>{saveLabel}</button>
    </div>
  </div>
</section>
