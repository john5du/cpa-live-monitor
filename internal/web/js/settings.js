import {$, node, svgEl} from './dom.js';

// 设置面板：读取并保存持久化的计费别名，后续设置项可继续放在同一面板。
export function createSettings({api, ready, onAuthError, onSaved}) {
  const settingsButton = $('#open-settings'), settingsPanel = $('#settings'), settingsBackdrop = $('#settings-backdrop');
  const logSection = $('#log');
  const aliasList = $('#alias-list'), aliasHint = $('#alias-hint'), cloudModels = $('#cloud-models');
  const settingsStatus = $('#settings-status'), settingsSave = $('#settings-save');
  let settingsController, settingsSaving = false;

  function isSettingsOpen() {
    return !settingsPanel.hidden;
  }

  function settingsMessage(text, tone = '') {
    settingsStatus.textContent = text;
    settingsStatus.classList.toggle('error', tone === 'error');
    settingsStatus.classList.toggle('success', tone === 'success');
  }

  function closeSettings(restoreFocus = true) {
    settingsController?.abort();
    settingsController = null;
    settingsSaving = false;
    settingsPanel.hidden = true;
    settingsBackdrop.hidden = true;
    settingsSave.disabled = false;
    settingsSave.textContent = '保存';
    if (restoreFocus && !logSection.hidden) settingsButton.focus();
  }

  function aliasRow(source = '', target = '') {
    const row = node('div', null, 'alias-row');
    const src = node('input');
    src.type = 'text';
    src.maxLength = 96;
    src.placeholder = '原模型，如 deepseek-v4.1-flash';
    src.autocomplete = 'off';
    src.spellcheck = false;
    src.setAttribute('aria-label', '原模型');
    src.value = source;
    const arrow = node('span', '→', 'alias-arrow');
    const dst = node('input');
    dst.type = 'text';
    dst.maxLength = 96;
    dst.placeholder = '计价模型，如 deepseek-chat';
    dst.autocomplete = 'off';
    dst.spellcheck = false;
    dst.setAttribute('aria-label', '计价模型');
    dst.setAttribute('list', 'cloud-models');
    dst.value = target;
    const remove = node('button', null, 'icon-btn');
    remove.type = 'button';
    remove.title = '删除别名';
    remove.setAttribute('aria-label', '删除别名');
    const svg = svgEl('svg', {});
    svg.append(svgEl('use', {href: '#close'}));
    remove.append(svg);
    remove.onclick = () => {
      row.remove();
      if (!aliasList.querySelector('.alias-row')) aliasRow().querySelector('input').focus();
      settingsMessage('');
    };
    row.append(src, arrow, dst, remove);
    aliasList.append(row);
    return row;
  }

  function renderAliases(aliases) {
    aliasList.replaceChildren();
    const rows = Object.entries(aliases && typeof aliases === 'object' ? aliases : {});
    if (!rows.length) aliasRow();
    else for (const [source, target] of rows) aliasRow(String(source), String(target));
  }

  async function openSettings() {
    if (!ready()) return;
    settingsController?.abort();
    settingsSaving = false;
    settingsSave.disabled = true;
    settingsSave.textContent = '保存';
    settingsMessage('');
    settingsBackdrop.hidden = false;
    settingsPanel.hidden = false;
    aliasList.replaceChildren(node('p', '正在读取设置…', 'settings-loading'));
    aliasHint.textContent = '';
    cloudModels.replaceChildren();
    const current = new AbortController();
    settingsController = current;
    try {
      const data = await api('settings', {}, {signal: current.signal});
      if (settingsController !== current) return;
      const models = Array.isArray(data?.cloud_models) ? data.cloud_models.filter(m => typeof m === 'string') : [];
      cloudModels.replaceChildren(...models.map(model => {
        const option = document.createElement('option');
        option.value = model;
        return option;
      }));
      aliasHint.textContent = models.length
        ? '计价模型可使用已更新的 Models.dev 云端模型，也可以手动填写。'
        : '尚未更新云端价格；可先点「更新价格」，或直接手动填写模型名。';
      renderAliases(data?.price_aliases);
      settingsSave.disabled = false;
      aliasList.querySelector('input')?.focus();
    } catch (error) {
      if (settingsController !== current) return;
      settingsController = null;
      if (error === 401 || error === 403) {
        closeSettings(false);
        onAuthError();
        return;
      }
      aliasList.replaceChildren(node('p', '读取设置失败，请关闭后重试。', 'settings-error'));
      settingsMessage('读取设置失败。', 'error');
    }
  }

  function collectAliases() {
    const aliases = Object.create(null);
    for (const row of aliasList.querySelectorAll('.alias-row')) {
      const [src, dst] = row.querySelectorAll('input');
      const source = src.value.trim(), target = dst.value.trim();
      if (!source && !target) continue;
      if (!source || !target) return {error: '请完整填写原模型和计价模型。'};
      if (Object.hasOwn(aliases, source)) return {error: `原模型 ${source} 重复配置。`};
      aliases[source] = target;
    }
    if (Object.keys(aliases).length > 256) return {error: '计费别名最多 256 条。'};
    return {aliases};
  }

  async function saveSettings() {
    if (settingsSaving || !isSettingsOpen()) return;
    const {aliases, error: invalid} = collectAliases();
    if (invalid) {
      settingsMessage(invalid, 'error');
      return;
    }
    settingsSaving = true;
    settingsSave.disabled = true;
    settingsSave.textContent = '保存中…';
    settingsMessage('');
    const current = new AbortController();
    settingsController?.abort();
    settingsController = current;
    try {
      await api('settings', {}, {
        method: 'PUT',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({price_aliases: aliases}),
        signal: current.signal
      });
      if (settingsController !== current) return;
      settingsSaving = false;
      closeSettings();
      onSaved('计费别名已保存，仅用于之后收到的用量。');
    } catch (error) {
      if (settingsController !== current) return;
      settingsSaving = false;
      settingsSave.disabled = false;
      settingsSave.textContent = '保存';
      if (error === 401 || error === 403) {
        closeSettings(false);
        onAuthError();
      } else if (error === 400) {
        settingsMessage('设置无效：请检查模型名、重复项或循环别名。', 'error');
      } else if (error === 500) {
        settingsMessage('保存失败：请检查 CPA 是否有权限写入设置文件。', 'error');
      } else {
        settingsMessage('保存失败，请稍后重试。', 'error');
      }
    }
  }

  function reset() {
    closeSettings(false);
    aliasList.replaceChildren();
    settingsMessage('');
  }

  settingsButton.onclick = openSettings;
  $('#settings-close').onclick = $('#settings-cancel').onclick = () => closeSettings();
  settingsBackdrop.onclick = () => closeSettings();
  settingsSave.onclick = saveSettings;
  $('#alias-add').onclick = () => aliasRow().querySelector('input').focus();
  settingsPanel.addEventListener('keydown', event => {
    if (event.key === 'Enter' && event.target instanceof HTMLInputElement) {
      event.preventDefault();
      saveSettings();
    }
  });

  return {isOpen: isSettingsOpen, close: closeSettings, open: openSettings, reset};
}
