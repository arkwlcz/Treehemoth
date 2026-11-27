import { Toast } from 'bootstrap';
import { t, lang } from './i18n.js';
import { api } from './api.js';

export function escapeHtml(s) {
  return String(s ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

/** Tiny DOM builder: h('div', {class: 'x', onclick}, [children]) */
export function h(tag, attrs = {}, children = []) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === undefined || v === null || v === false) continue;
    if (k === 'class') el.className = v;
    else if (k === 'text') el.textContent = v;
    else if (k === 'html') el.innerHTML = v;
    else if (k === 'dataset') Object.assign(el.dataset, v);
    else if (k.startsWith('on') && typeof v === 'function') el.addEventListener(k.slice(2), v);
    else if (v === true) el.setAttribute(k, '');
    else el.setAttribute(k, v);
  }
  for (const c of [].concat(children)) {
    if (c === null || c === undefined || c === false) continue;
    el.append(c instanceof Node ? c : document.createTextNode(String(c)));
  }
  return el;
}

export function icon(name, extra = '') {
  return h('i', { class: `bi bi-${name} ${extra}`.trim(), 'aria-hidden': 'true' });
}

export function formatBytes(n) {
  if (n === undefined || n === null || n < 0) return '';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  let v = n;
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
  const nf = new Intl.NumberFormat(lang(), { maximumFractionDigits: i === 0 ? 0 : 1 });
  return `${nf.format(v)} ${units[i]}`;
}

export function formatNumber(n) {
  return new Intl.NumberFormat(lang()).format(n);
}

export function debounce(fn, ms = 200) {
  let tmr;
  return (...a) => { clearTimeout(tmr); tmr = setTimeout(() => fn(...a), ms); };
}

const toastIcons = { success: 'check-circle-fill', danger: 'exclamation-triangle-fill', info: 'info-circle-fill', warning: 'exclamation-circle-fill' };

export function toast(message, variant = 'info', delay = 4000) {
  const container = document.getElementById('toasts');
  const el = h('div', { class: `toast align-items-center border-0 shadow-sm text-bg-${variant}`, role: 'alert', 'aria-live': 'assertive', 'aria-atomic': 'true' }, [
    h('div', { class: 'd-flex' }, [
      h('div', { class: 'toast-body d-flex gap-2 align-items-start' }, [icon(toastIcons[variant] || 'info-circle-fill'), h('span', { text: message })]),
      h('button', { type: 'button', class: 'btn-close btn-close-white me-2 m-auto', 'data-bs-dismiss': 'toast', 'aria-label': 'Close' }),
    ]),
  ]);
  container.append(el);
  const tt = new Toast(el, { delay });
  el.addEventListener('hidden.bs.toast', () => el.remove());
  tt.show();
}

export async function copyText(text) {
  try {
    await api.SetClipboardText(text);
    toast(t('node.copied'), 'success', 1500);
  } catch {
    const ta = h('textarea', { style: 'position:fixed;opacity:0' });
    ta.value = text;
    document.body.append(ta);
    ta.select();
    document.execCommand('copy');
    ta.remove();
    toast(t('node.copied'), 'success', 1500);
  }
}

export const KIND_ICONS = {
  document: 'file-earmark-code',
  object: 'braces',
  array: 'list-ol',
  string: 'quote',
  number: '123',
  bool: 'toggle-on',
  null: 'slash-circle',
  element: 'code-slash',
};

export const KIND_CLASS = {
  document: 'text-secondary',
  object: 'text-primary',
  array: 'text-info',
  string: 'text-success',
  number: 'text-warning',
  bool: 'text-danger',
  null: 'text-secondary',
  element: 'text-primary',
};

/** Label for a node as shown in tree / lists. */
export function nodeLabel(info, docName = '', topLevel = false) {
  if (info.kind === 'document') return docName || t('kind.document');
  if (info.kind === 'element') return info.name;
  if (topLevel) return info.index > 0 ? `$[${info.index}]` : '$';
  if (info.name) return info.name;
  if (info.index >= 0) return `[${info.index}]`;
  return t(`kind.${info.kind}`);
}

/** Short attribute summary for XML elements (id / name / key first). */
export function attrSummary(info) {
  const attrs = (info.attrs || []).filter((a) => !a.name.startsWith('xmlns'));
  if (!attrs.length) return '';
  const pref = ['id', 'name', 'key', 'code', 'type'];
  const sorted = [...attrs].sort((a, b) => {
    const ia = pref.indexOf(a.name); const ib = pref.indexOf(b.name);
    return (ia < 0 ? 99 : ia) - (ib < 0 ? 99 : ib);
  });
  return sorted.slice(0, 2).map((a) => `${a.name}="${a.value.length > 40 ? `${a.value.slice(0, 40)}…` : a.value}"`).join(' ');
}

export const AUTHOR = 'arkwlcz';
export const AUTHOR_URL = 'https://github.com/arkwlcz';

/** "With ♥ from arkwlcz" built from the language file (about.madeWith). */
export function madeWith(authorNode) {
  const parts = t('about.madeWith').split(/(\{heart\}|\{author\})/);
  return parts.filter(Boolean).map((p) => {
    if (p === '{heart}') return icon('heart-fill', 'mx-1');
    if (p === '{author}') return authorNode || AUTHOR;
    return p;
  });
}

export function spanKey(info) {
  return `${info.start}:${info.end}`;
}
