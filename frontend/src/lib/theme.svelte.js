// 主题不读写存储：同源嵌入时跟随 CPA 宿主 data-theme，独立打开时跟随系统深浅色。
export const theme = $state({icon: 'moon', label: '切换深浅色'});

let disposeTheme = null;
let toggle = () => {};

export function startTheme() {
  const embedded = window.self !== window.top;
  document.documentElement.classList.toggle('embedded', embedded);

  const rootEl = document.documentElement;
  const colorScheme = matchMedia('(prefers-color-scheme: dark)');
  let manualTheme = false;
  let lastLightVariant = 'light';
  let parentThemeObserver = null;

  function applyTheme(mode) {
    const normalized = mode === 'dark' ? 'dark' : mode === 'white' ? 'white' : 'light';
    if (normalized !== 'dark') lastLightVariant = normalized;
    if (normalized === 'light') {
      rootEl.removeAttribute('data-theme');
    } else {
      rootEl.setAttribute('data-theme', normalized);
    }
    rootEl.classList.toggle('dark', normalized === 'dark');
    const isDark = normalized === 'dark';
    theme.icon = isDark ? 'sun' : 'moon';
    theme.label = isDark ? '切换为浅色主题' : '切换为深色主题';
  }

  function readParentTheme() {
    if (!embedded) return null;
    try {
      const parentDoc = window.parent.document.documentElement;
      if (!parentDoc) return null;
      const attr = parentDoc.getAttribute('data-theme');
      if (attr === 'dark') return 'dark';
      if (attr === 'white') return 'white';
      if (attr === null || attr === '') return 'light';
      return 'light';
    } catch {
      return null;
    }
  }

  function syncAutoTheme() {
    if (manualTheme) return;
    const parentMode = readParentTheme();
    if (parentMode != null) {
      applyTheme(parentMode);
      return;
    }
    applyTheme(colorScheme.matches ? 'dark' : 'light');
  }

  if (embedded) {
    try {
      const parentDoc = window.parent.document.documentElement;
      if (parentDoc) {
        parentThemeObserver = new MutationObserver(() => {
          manualTheme = false;
          syncAutoTheme();
        });
        parentThemeObserver.observe(parentDoc, {attributes: true, attributeFilter: ['data-theme']});
      }
    } catch {
      parentThemeObserver = null;
    }
  }

  function onSchemeChange() {
    if (!manualTheme && readParentTheme() == null) {
      applyTheme(colorScheme.matches ? 'dark' : 'light');
    }
  }
  colorScheme.addEventListener?.('change', onSchemeChange);

  toggle = () => {
    manualTheme = true;
    const isDark = rootEl.classList.contains('dark');
    applyTheme(isDark ? lastLightVariant : 'dark');
  };

  syncAutoTheme();
  disposeTheme = () => {
    parentThemeObserver?.disconnect();
    parentThemeObserver = null;
    colorScheme.removeEventListener?.('change', onSchemeChange);
  };
}

export function stopTheme() {
  disposeTheme?.();
  disposeTheme = null;
}

export function toggleTheme() {
  toggle();
}
