export const panelLanguageKey = 'cli-proxy-language';
export const languageKey = 'cpa-live-monitor.language';
export const languages = {'zh-CN': '简体中文', en: 'English'};

// 面板的简繁中文共用简体界面，其他语言使用英文。
export function displayLanguage(tag) {
  return !tag || /^zh(?:-|$)/i.test(tag) ? 'zh-CN' : 'en';
}

// 兼容 CPA 的 Zustand 持久化格式，以及旧版的对象、JSON 字符串和纯文本。
export function panelLanguage(raw) {
  if (!raw) return '';
  let value = raw;
  try {
    const parsed = JSON.parse(raw);
    value = parsed?.state?.language ?? parsed?.language ?? parsed;
  } catch {}
  if (typeof value !== 'string' || !/^(?:zh|en|ru|vi|ko|tr)(?:-[a-z0-9]+)*$/i.test(value)) return '';
  return displayLanguage(value);
}
