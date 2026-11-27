// Lightweight syntax highlighting (tokens are escaped individually).
import { escapeHtml } from './util.js';

const MAX = 1_500_000;

function wrap(cls, text) {
  return `<span class="tk-${cls}">${escapeHtml(text)}</span>`;
}

export function highlightJSON(text) {
  if (text.length > MAX) return escapeHtml(text);
  const re = /("(?:\\.|[^"\\\n])*")(\s*:)?|\b(true|false)\b|\b(null)\b|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)/g;
  let out = '';
  let last = 0;
  let m;
  while ((m = re.exec(text)) !== null) {
    out += escapeHtml(text.slice(last, m.index));
    if (m[1]) out += m[2] ? wrap('key', m[1]) + escapeHtml(m[2]) : wrap('str', m[1]);
    else if (m[3]) out += wrap('bool', m[3]);
    else if (m[4]) out += wrap('null', m[4]);
    else out += wrap('num', m[5]);
    last = re.lastIndex;
  }
  return out + escapeHtml(text.slice(last));
}

function attrs(s) {
  const re = /([\w:.-]+)(\s*=\s*)("[^"]*"|'[^']*')/g;
  let out = '';
  let last = 0;
  let m;
  while ((m = re.exec(s)) !== null) {
    out += escapeHtml(s.slice(last, m.index)) + wrap('attr', m[1]) + escapeHtml(m[2]) + wrap('str', m[3]);
    last = re.lastIndex;
  }
  return out + escapeHtml(s.slice(last));
}

export function highlightXML(text) {
  if (text.length > MAX) return escapeHtml(text);
  const re = /(<!--[\s\S]*?-->)|(<!\[CDATA\[[\s\S]*?\]\]>)|(<[?!][\s\S]*?>)|(<\/?)([\w:.-]+)((?:[^>"']|"[^"]*"|'[^']*')*?)(\/?>)/g;
  let out = '';
  let last = 0;
  let m;
  while ((m = re.exec(text)) !== null) {
    out += escapeHtml(text.slice(last, m.index));
    if (m[1]) out += wrap('comment', m[1]);
    else if (m[2]) out += wrap('cdata', m[2]);
    else if (m[3]) out += wrap('decl', m[3]);
    else out += escapeHtml(m[4]) + wrap('tag', m[5]) + attrs(m[6]) + escapeHtml(m[7]);
    last = re.lastIndex;
  }
  return out + escapeHtml(text.slice(last));
}

export function highlight(text, formatId) {
  return formatId === 'xml' ? highlightXML(text) : highlightJSON(text);
}
