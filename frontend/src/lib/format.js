export const authTypes = {oauth:'OAuth', api_key:'API Key'};

export const emptyMark = '\u2014';

// 两种语言共用千位分组、24 小时时钟与美元计价，保持列表列宽稳定。
const fmt = new Intl.NumberFormat('en-US');
const clock = new Intl.DateTimeFormat('en-US', {hourCycle:'h23', hour:'2-digit', minute:'2-digit', second:'2-digit'});
const usd = new Intl.NumberFormat('en-US', {style:'currency', currency:'USD', minimumFractionDigits:4, maximumFractionDigits:6});
const rate = new Intl.NumberFormat('en-US', {maximumFractionDigits:1});

export const time = ms => ms == null ? emptyMark : clock.format(ms);
export const number = value => value == null ? emptyMark : fmt.format(value);
export const money = value => value == null ? emptyMark : value > 0 && value < 0.000001 ? '<$0.000001' : usd.format(value);

export function percent(rate) {
  if (rate == null) return emptyMark;
  if (rate > 0 && rate < 0.0005) return '<0.1%';
  if (rate < 1 && rate >= 0.9995) return '>99.9%';
  return `${(rate * 100).toFixed(1)}%`;
}

export function duration(ms, language = 'zh-CN') {
  if (ms == null) return emptyMark;
  if (ms < 1000) return `${ms} ms`;
  if (ms < 60000) return `${(ms / 1000).toFixed(2)} s`;
  const minutes = Math.floor(ms / 60000);
  const seconds = Math.floor(ms / 1000) % 60;
  return language === 'en' ? `${minutes} min ${seconds} s` : `${minutes} 分 ${seconds} 秒`;
}

export const offsetLabel = ms => ms < 0 ? '' : ms < 1000 ? `+${ms} ms` : `+${(ms/1000).toFixed(2)} s`;

// 仅用同一次用量上报的输出 Token、总耗时和 TTFT 计算，生成耗时必须为正。
export function tokenSpeed(output, latencyMs, ttftMs) {
  if (!(output > 0 && latencyMs > 0 && ttftMs > 0 && latencyMs > ttftMs)) return null;
  return output / ((latencyMs - ttftMs) / 1000);
}

export const speed = value => value == null ? emptyMark : value > 0 && value < 0.05 ? '<0.1 tok/s' : `${rate.format(value)} tok/s`;

export const accountName = info => info?.email || info?.note || info?.label;
export const hitTone = rate => rate >= 0.8 ? 'high' : rate >= 0.5 ? 'mid' : 'low';
export const lookup = (obj, key) => key && Object.hasOwn(obj, key) ? obj[key] : undefined;

export const sessionPeerAccountLabel = (peer, accounts) =>
  accountName(lookup(accounts, peer?.account)) || peer?.account || peer?.provider || '';

// 与后端 CPA 适配的前缀口径一致，用于父会话筛选标签提示是否为推断值。
export const looksInferredSessionLabel = id => typeof id === 'string' && /^(lcp:|ctx:|derived:|msg:)/i.test(id);
