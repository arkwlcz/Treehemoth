// Simple i18n: every UI string lives in locales/<lang>.json.
// Add a new language by dropping a file in locales/ and registering it below.
import en from './locales/en.json';
import pl from './locales/pl.json';

export const LANGUAGES = [
  { code: 'en', label: 'English' },
  { code: 'pl', label: 'Polski' },
];

const bundles = { en, pl };
const listeners = new Set();

function detect() {
  try {
    const saved = localStorage.getItem('tmh.lang');
    if (saved && bundles[saved]) return saved;
  } catch { /* storage unavailable */ }
  const nav = (navigator.language || 'en').toLowerCase();
  return nav.startsWith('pl') ? 'pl' : 'en';
}

let current = detect();

export function lang() {
  return current;
}

function lookup(bundle, key) {
  return key.split('.').reduce((o, k) => (o && typeof o === 'object' ? o[k] : undefined), bundle);
}

/** Translate key, interpolating {param} placeholders. Returns key when missing. */
export function t(key, params = {}) {
  let s = lookup(bundles[current], key);
  if (typeof s !== 'string') s = lookup(bundles.en, key);
  if (typeof s !== 'string') return key;
  return s.replace(/\{(\w+)\}/g, (m, p) => (params[p] !== undefined && params[p] !== null ? String(params[p]) : m));
}

export function has(key) {
  return typeof lookup(bundles[current], key) === 'string' || typeof lookup(bundles.en, key) === 'string';
}

/** Apply translations to elements with data-i18n* attributes. */
export function apply(root = document) {
  root.querySelectorAll('[data-i18n]').forEach((el) => { el.textContent = t(el.dataset.i18n); });
  root.querySelectorAll('[data-i18n-title]').forEach((el) => { el.title = t(el.dataset.i18nTitle); });
  root.querySelectorAll('[data-i18n-placeholder]').forEach((el) => { el.placeholder = t(el.dataset.i18nPlaceholder); });
  root.querySelectorAll('[data-i18n-aria]').forEach((el) => { el.setAttribute('aria-label', t(el.dataset.i18nAria)); });
  document.documentElement.lang = current;
}

export function setLang(code) {
  if (!bundles[code] || code === current) return;
  current = code;
  try { localStorage.setItem('tmh.lang', code); } catch { /* ignore */ }
  apply();
  listeners.forEach((fn) => fn(code));
}

export function onLangChange(fn) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

/** Strings needed by native (Go side) dialogs. */
export function nativeStrings() {
  const keys = [
    'dialog.open.title', 'dialog.save.title', 'dialog.filter.supported', 'dialog.filter.all',
    'dialog.unsaved.title', 'dialog.unsaved.message', 'dialog.unsaved.quit', 'dialog.cancel',
    'menu.file', 'menu.open', 'menu.openClipboard', 'menu.save', 'menu.saveAs', 'menu.close', 'menu.quit',
    'menu.tools', 'menu.toolJson', 'menu.toolXml', 'menu.toolJwt', 'menu.toolBcrypt', 'menu.help', 'menu.about',
  ];
  return { _lang: current, ...Object.fromEntries(keys.map((k) => [k, t(k)])) };
}
