export const statuses = {
  all: '全部状态',
  active: '进行中',
  succeeded: '成功',
  failed: '失败',
  rejected: '被拒绝',
  canceled: '已取消',
  unknown: '未知'
};

export const authTypes = {oauth:'OAuth', api_key:'API Key'};
export const accountStates = {active:'正常', pending:'待处理', refreshing:'刷新中', error:'异常', disabled:'已禁用', unavailable:'不可用'};

export const emptyMark = '\u2014';

const fmt = new Intl.NumberFormat('zh-CN');
const clock = new Intl.DateTimeFormat('zh-CN', {hour12:false, hour:'2-digit', minute:'2-digit', second:'2-digit'});
const usd = new Intl.NumberFormat('en-US', {style:'currency', currency:'USD', minimumFractionDigits:4, maximumFractionDigits:6});
const rate = new Intl.NumberFormat('zh-CN', {maximumFractionDigits:1});

export const time = ms => ms == null ? emptyMark : clock.format(ms);
export const number = value => value == null ? emptyMark : fmt.format(value);
export const money = value => value == null ? emptyMark : value > 0 && value < 0.000001 ? '<$0.000001' : usd.format(value);

export function percent(rate) {
  if (rate == null) return emptyMark;
  if (rate > 0 && rate < 0.0005) return '<0.1%';
  if (rate < 1 && rate >= 0.9995) return '>99.9%';
  return `${(rate * 100).toFixed(1)}%`;
}

export const duration = ms => ms == null ? emptyMark : ms < 1000 ? `${ms} ms` : ms < 60000 ? `${(ms/1000).toFixed(2)} s` : `${Math.floor(ms/60000)} 分 ${Math.floor(ms/1000)%60} 秒`;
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
