import {displayLanguage, languageKey, languages, panelLanguage, panelLanguageKey} from './language.js';
import {duration as formatDuration, lookup} from './format.js';
import zhCN from './locales/zh-CN.js';
import en from './locales/en.js';

const messages = {'zh-CN': zhCN, en};
export const language = $state({code: 'zh-CN', preference: '', followsParent: false, hasPanel: false});

export function t(key, ...args) {
  if (!key) return '';
  const message = messages[language.code][key] ?? zhCN[key];
  return typeof message === 'function' ? message(...args) : message;
}

export function statusText(status) {
  const labels = messages[language.code].statuses;
  return lookup(labels, status) || labels.unknown;
}

export const accountStateText = state => lookup(messages[language.code].accountStates, state);
export const duration = ms => formatDuration(ms, language.code);

function readPreference(key) {
  try {
    return localStorage.getItem(key) || '';
  } catch {
    return '';
  }
}

let parentRoot;
let observer;

function syncLanguage() {
  // 同源嵌入时，面板已提供语言菜单。只观察父页 lang，不写入宿主偏好。
  const parent = parentRoot?.lang;
  const panel = parent ? '' : panelLanguage(readPreference(panelLanguageKey));
  language.followsParent = !!parent;
  language.hasPanel = !!panel;
  language.code = parent ? displayLanguage(parent) :
    language.preference || panel || displayLanguage(navigator.languages?.[0] || navigator.language);
  document.documentElement.lang = language.code;
}

export function setLanguage(code) {
  if (code !== '' && !Object.hasOwn(languages, code)) return;
  language.preference = code;
  try {
    if (code) localStorage.setItem(languageKey, code);
    else localStorage.removeItem(languageKey);
  } catch {} // 禁用存储时仍允许在当前页面切换。
  syncLanguage();
}

function loadLanguage() {
  const saved = readPreference(languageKey);
  language.preference = Object.hasOwn(languages, saved) ? saved : '';
  syncLanguage();
}

function onStorage(event) {
  if (event.key === panelLanguageKey) syncLanguage();
  if (event.key === null || event.key === languageKey) loadLanguage();
}

export function startLanguage() {
  if (window.parent !== window) {
    try {
      parentRoot = window.parent.document.documentElement;
      observer = new MutationObserver(syncLanguage);
      observer.observe(parentRoot, {attributes: true, attributeFilter: ['lang']});
    } catch {
      parentRoot = null;
    }
  }
  loadLanguage();
  window.addEventListener('storage', onStorage);
  window.addEventListener('languagechange', syncLanguage);
}

export function stopLanguage() {
  observer?.disconnect();
  parentRoot = null;
  window.removeEventListener('storage', onStorage);
  window.removeEventListener('languagechange', syncLanguage);
}
