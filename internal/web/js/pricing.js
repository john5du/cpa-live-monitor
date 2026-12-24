import {$, icon} from './dom.js';
import {number} from './format.js';

// 价表更新与列表轮询、暂停和筛选独立，只有锁定或离开页面才清理。
export function createPricing({api, ready, onAuthError}) {
  const priceButton = $('#update-prices'), priceStatus = $('#price-status');
  let priceController, priceTimer;

  function priceBusy(busy) {
    priceButton.disabled = busy;
    icon(priceButton, busy ? 'refresh' : 'price-tag');
    priceButton.querySelector('span').textContent = busy ? '更新中…' : '更新价格';
  }

  function priceMessage(message, success = false) {
    clearTimeout(priceTimer);
    priceStatus.textContent = message;
    priceStatus.hidden = !message;
    priceStatus.classList.toggle('success', success);
    if (message) priceTimer = setTimeout(() => priceMessage(''), 6000);
  }

  priceButton.onclick = async () => {
    if (!ready() || priceController) return;
    const current = new AbortController();
    priceController = current;
    priceMessage('');
    priceBusy(true);
    const timeout = setTimeout(() => current.abort(), 20000);
    try {
      const {models} = await api('prices', {}, {method:'POST', signal:current.signal});
      if (priceController !== current) return;
      if (!Number.isSafeInteger(models) || models <= 0) throw new Error('无效价表');
      priceMessage(`已从 Models.dev 更新 ${number(models)} 个模型的价格，仅用于后续用量。`, true);
    } catch (error) {
      if (priceController !== current) return;
      if (error === 401 || error === 403) {
        onAuthError();
      } else if (error === 409) {
        priceMessage('其他页面正在更新价格，请稍后再试。');
      } else {
        priceMessage(error === 502 ? '更新失败，仍使用原价表。请检查 CPA 能否访问 Models.dev。' : '未能确认更新结果，请稍后重试。');
      }
    } finally {
      clearTimeout(timeout);
      if (priceController === current) {
        priceController = null;
        priceBusy(false);
      }
    }
  };

  function reset() {
    priceController?.abort();
    priceController = null;
    priceBusy(false);
    priceMessage('');
  }

  return {message: priceMessage, reset};
}
