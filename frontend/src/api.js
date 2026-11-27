// Thin wrapper over the Wails-generated bindings (frontend/wailsjs is generated
// by `wails build` / `wails dev`).
import * as Backend from '../wailsjs/go/main/App';
import { t, has } from './i18n.js';

export const api = Backend;

/** Backend errors are JSON {code, params}; convert to an object. */
export function parseError(e) {
  const s = typeof e === 'string' ? e : (e && e.message) || String(e);
  try {
    const o = JSON.parse(s);
    if (o && o.code) return o;
  } catch { /* not JSON */ }
  return { code: 'generic', params: { detail: s } };
}

export function errorText(e) {
  const o = parseError(e);
  const key = `errors.${o.code}`;
  if (has(key)) return t(key, o.params || {});
  return t('errors.generic', { detail: (o.params && o.params.detail) || o.code });
}

export function isCancelled(e) {
  return parseError(e).code === 'job.cancelled';
}
