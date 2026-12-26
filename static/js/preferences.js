// Apply saved preferences before paint. Storage is optional; reading isn't.
window.notebookPreferences = (() => {
  const root = document.documentElement;
  const systemTheme = window.matchMedia('(prefers-color-scheme: dark)');
  const read = key => { try { return localStorage.getItem(key); } catch { return null; } };
  const save = (key, value) => { try { localStorage.setItem(key, value); } catch {} };
  let theme = read('notebook-theme') || 'dark';
  let size = Number(read('notebook-size')) || ({ small: 18, large: 22 }[read('notebook-text')] ?? null);
  let leading = read('notebook-leading') || '1.5';
  let measure = read('notebook-width') || '68';
  let quiet = read('notebook-quiet') === 'true';
  if (!['dark', 'light', 'auto'].includes(theme)) theme = 'dark';
  if (size !== null && (size < 16 || size > 26 || !Number.isInteger(size))) size = null;
  if (!['1.4', '1.5', '1.7'].includes(leading)) leading = '1.5';
  if (!['56', '68', '80'].includes(measure)) measure = '68';
  const applyTheme = () => {
    root.classList.add('theme-changing');
    root.dataset.theme = theme === 'auto' ? (systemTheme.matches ? 'dark' : 'light') : theme;
    requestAnimationFrame(() => requestAnimationFrame(() => root.classList.remove('theme-changing')));
  };
  applyTheme();
  const applyType = () => {
    if (size === null) root.style.removeProperty('--reader-base');
    else root.style.setProperty('--reader-base', `${size}px`);
    root.style.setProperty('--reader-adjustment', '0px');
    root.style.setProperty('--reader-leading', leading);
    root.style.setProperty('--reading-measure', `${measure}ch`);
    root.dataset.quiet = String(quiet);
  };
  applyType();
  systemTheme.addEventListener('change', () => { if (theme === 'auto') applyTheme(); });

  return {
    root, save, applyTheme, applyType,
    get theme() { return theme; }, set theme(value) { theme = value; },
    get size() { return size; }, set size(value) { size = value; },
    get leading() { return leading; }, set leading(value) { leading = value; },
    get measure() { return measure; }, set measure(value) { measure = value; },
    get quiet() { return quiet; }, set quiet(value) { quiet = value; }
  };
})();
