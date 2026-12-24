export const $ = selector => document.querySelector(selector);
export const $$ = selector => Array.from(document.querySelectorAll(selector));

const svgNS = 'http://www.w3.org/2000/svg';

export function node(tag, text, css) {
  const el = document.createElement(tag);
  if (text != null) el.textContent = text;
  if (css) el.className = css;
  return el;
}

let toastTimer;

export function toast(message) {
  const el = $('#toast');
  if (!el) return;
  el.textContent = message;
  el.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { el.hidden = true; }, 1800);
}

export async function copyText(text) {
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {}
  }
  const field = node('textarea');
  field.value = text;
  field.readOnly = true;
  field.className = 'copy-buffer';
  field.setAttribute('aria-hidden', 'true');
  field.tabIndex = -1;
  document.body.append(field);
  field.select();
  field.setSelectionRange(0, field.value.length);
  let copied = false;
  try {
    copied = document.execCommand('copy');
  } catch {}
  field.remove();
  return copied;
}

export function svgEl(tag, attrs) {
  const el = document.createElementNS(svgNS, tag);
  for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, String(v));
  return el;
}

// 使用纯 SVG 几何属性绘制比例条，严格兼容 style-src 'self' CSP。
export function svgBar(segments, total, css = 'ratio-bar', viewWidth = 100, viewHeight = 6) {
  const svg = svgEl('svg', {
    viewBox: `0 0 ${viewWidth} ${viewHeight}`,
    preserveAspectRatio: 'none',
    class: css,
    'aria-hidden': 'true'
  });
  svg.append(svgEl('rect', {x: 0, y: 0, width: viewWidth, height: viewHeight, rx: viewHeight / 2, class: 'bar-track'}));
  if (total > 0) {
    let x = 0;
    for (const seg of segments) {
      if (!seg || !(seg.value > 0)) continue;
      const w = Math.min(viewWidth - x, (seg.value / total) * viewWidth);
      if (w <= 0) continue;
      svg.append(svgEl('rect', {x: x.toFixed(2), y: 0, width: w.toFixed(2), height: viewHeight, class: seg.cls}));
      x += w;
    }
  }
  return svg;
}

export function icon(button, name) {
  button.querySelector('use').setAttribute('href', '#' + name);
}
