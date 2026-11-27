// Tools window: JSON / XML beautifier-minifier-validator, JWT viewer, bcrypt.
import { Modal } from 'bootstrap';
import { api, errorText } from './api.js';
import { t, lang } from './i18n.js';
import { h, icon, formatBytes, formatNumber, copyText, debounce, toast } from './util.js';
import { highlightJSON, highlight } from './highlight.js';

const TOOLS = [
  { id: 'json', icon: 'braces' },
  { id: 'xml', icon: 'code-slash' },
  { id: 'jwt', icon: 'key' },
  { id: 'bcrypt', icon: 'shield-lock' },
];

const LIVE_LIMIT = 5 * 1024 * 1024;
const INSTANT_PAINT = 300 * 1024; // larger texts are re-highlighted with a short delay

export class ToolsWindow {
  constructor(app) {
    this.app = app;
    this.el = document.getElementById('toolModal');
    this.modal = Modal.getOrCreateInstance(this.el);
    this.current = 'json';
    this.state = {
      json: { text: '', indent: localStorage.getItem('tmh.indent') || '2' },
      xml: { text: '', indent: localStorage.getItem('tmh.indent') || '2' },
      jwt: { token: '', key: '', b64: false },
      bcrypt: { text: '', cost: 10, hash: '', vhash: '', vtext: '' },
    };
  }

  open(tool) {
    if (tool) this.current = tool;
    this.render();
    this.modal.show();
  }

  render() {
    const nav = h('ul', { class: 'nav nav-pills tool-nav' }, TOOLS.map((tl) => h('li', { class: 'nav-item' },
      h('button', { type: 'button', class: `nav-link ${this.current === tl.id ? 'active' : ''}`, onclick: () => { this.current = tl.id; this.render(); } },
        [icon(tl.icon, 'me-1'), t(`tools.tab.${tl.id}`)]))));
    this.el.querySelector('.tool-header-nav').replaceChildren(nav);
    this.el.querySelector('.modal-title').textContent = t('tools.title');
    const body = this.el.querySelector('.modal-body');
    const views = { json: () => this.codeTool('json'), xml: () => this.codeTool('xml'), jwt: () => this.jwtTool(), bcrypt: () => this.bcryptTool() };
    body.replaceChildren(views[this.current]());
  }

  // ---------- JSON / XML

  codeTool(kind) {
    const st = this.state[kind];
    const ta = h('textarea', { class: 'form-control font-monospace tool-editor', spellcheck: 'false', wrap: 'off', placeholder: t(kind === 'json' ? 'tools.placeholderJson' : 'tools.placeholderXml') });
    ta.value = st.text;
    // syntax highlighting: a <pre> under a transparent-text textarea, scrolled in sync
    const hl = h('pre', { class: 'tool-highlight', 'aria-hidden': 'true' });
    const editor = h('div', { class: 'tool-editor-wrap' }, [hl, ta]);
    const sync = () => { hl.scrollTop = ta.scrollTop; hl.scrollLeft = ta.scrollLeft; };
    const paint = () => { hl.innerHTML = `${highlight(ta.value, kind)}\n`; sync(); };
    const paintLater = debounce(paint, 150);
    ta.addEventListener('scroll', sync);
    const status = h('div', { class: 'tool-status small' });
    const sizeEl = h('span', { class: 'text-body-secondary small ms-auto' });

    const setText = (text) => { ta.value = text; st.text = text; updateSize(); paint(); };
    const updateSize = () => { sizeEl.textContent = formatBytes(new Blob([ta.value]).size); };
    const gotoPos = (line, col) => {
      const lines = ta.value.split('\n');
      let idx = 0;
      for (let i = 0; i < line - 1 && i < lines.length; i++) idx += lines[i].length + 1;
      idx += Math.max(0, col - 1);
      ta.focus();
      ta.setSelectionRange(idx, Math.min(idx + 1, ta.value.length));
      const lh = parseFloat(getComputedStyle(ta).lineHeight) || 18;
      ta.scrollTop = Math.max(0, (line - 4) * lh);
    };
    const showValidation = (v) => {
      if (!ta.value.trim()) { status.replaceChildren(h('span', { class: 'text-body-secondary' }, t('tools.empty'))); return v; }
      if (v.valid) {
        const parts = [t(kind === 'json' ? 'tools.validJson' : 'tools.validXml')];
        parts.push(kind === 'json' ? t('tools.values', { count: formatNumber(v.values) }) : t('tools.elements', { count: formatNumber(v.values) }));
        if (v.root) parts.push(t('tools.rootKind', { root: kind === 'json' ? t(`kind.${v.root}`) : `<${v.root}>` }));
        status.replaceChildren(h('span', { class: 'text-success d-inline-flex align-items-center gap-1' }, [icon('check-circle-fill'), parts.join(' · ')]));
      } else {
        status.replaceChildren(h('span', { class: 'text-danger d-inline-flex align-items-center gap-2 flex-wrap' }, [
          icon('x-circle-fill'),
          t('tools.errorAt', { line: v.line, column: v.column, detail: v.message }),
          h('button', { type: 'button', class: 'btn btn-sm btn-outline-danger py-0', onclick: () => gotoPos(v.line, v.column) }, [icon('crosshair', 'me-1'), t('tools.goto')]),
        ]));
      }
      return v;
    };
    const validate = async () => showValidation(await api.ToolValidate(kind, ta.value));
    const live = debounce(() => { if (ta.value.length <= LIVE_LIMIT) validate(); }, 400);
    ta.addEventListener('input', () => {
      st.text = ta.value;
      updateSize();
      if (ta.value.length <= INSTANT_PAINT) paint(); else paintLater();
      live();
    });
    ta.addEventListener('keydown', (e) => {
      if (e.key === 'Tab') {
        e.preventDefault();
        ta.setRangeText(st.indent === 'tab' ? '\t' : ' '.repeat(Number(st.indent)), ta.selectionStart, ta.selectionEnd, 'end');
        st.text = ta.value;
        paint();
      }
    });

    const run = async (fn) => {
      try {
        setText(await fn());
        await validate();
      } catch (e) {
        await validate();
        toast(errorText(e), 'danger', 6000);
      }
    };
    const indent = h('select', { class: 'form-select form-select-sm w-auto', title: t('tools.indent') }, [
      h('option', { value: '2' }, t('tools.indent2')), h('option', { value: '4' }, t('tools.indent4')), h('option', { value: 'tab' }, t('tools.indentTab')),
    ]);
    indent.value = st.indent;
    indent.addEventListener('change', () => { st.indent = indent.value; localStorage.setItem('tmh.indent', indent.value); });

    const toolbar = h('div', { class: 'd-flex flex-wrap gap-2 align-items-center mb-2' }, [
      h('div', { class: 'btn-group btn-group-sm' }, [
        h('button', { class: 'btn btn-outline-primary', onclick: () => run(() => api.ToolFormat(kind, ta.value, st.indent)) }, [icon('text-indent-left', 'me-1'), t('tools.beautify')]),
        h('button', { class: 'btn btn-outline-primary', onclick: () => run(() => api.ToolMinify(kind, ta.value)) }, [icon('arrows-angle-contract', 'me-1'), t('tools.minify')]),
        h('button', { class: 'btn btn-outline-primary', onclick: validate }, [icon('check2-circle', 'me-1'), t('tools.validate')]),
      ]),
      indent,
      h('div', { class: 'btn-group btn-group-sm' }, [
        h('button', { class: 'btn btn-outline-secondary', title: t('tools.paste'), onclick: async () => { try { setText(await api.ClipboardText()); validate(); } catch (e) { toast(errorText(e), 'danger'); } } }, [icon('clipboard', 'me-1'), t('tools.paste')]),
        h('button', { class: 'btn btn-outline-secondary', title: t('tools.copy'), onclick: () => copyText(ta.value) }, [icon('copy', 'me-1'), t('tools.copy')]),
        h('button', { class: 'btn btn-outline-secondary', title: t('tools.clear'), onclick: () => { setText(''); status.replaceChildren(); ta.focus(); } }, icon('eraser')),
      ]),
      h('button', { class: 'btn btn-sm btn-primary ms-auto', onclick: () => this.explore(kind, ta.value) }, [icon('diagram-3', 'me-1'), t('tools.explore')]),
    ]);
    updateSize();
    paint();
    if (ta.value) setTimeout(validate, 0);
    setTimeout(() => ta.focus(), 200);
    return h('div', { class: 'd-flex flex-column h-100' }, [
      toolbar,
      editor,
      h('div', { class: 'd-flex align-items-center gap-2 mt-2' }, [status, sizeEl]),
    ]);
  }

  async explore(kind, text) {
    if (!(await this.app.confirmDiscard())) return;
    try {
      const doc = await api.OpenText(text, kind, t(kind === 'json' ? 'tools.pastedJson' : 'tools.pastedXml'));
      this.modal.hide();
      await this.app.loaded(doc);
    } catch (e) {
      toast(errorText(e), 'danger', 6000);
    }
  }

  // ---------- JWT

  jwtTool() {
    const st = this.state.jwt;
    const ta = h('textarea', { class: 'form-control font-monospace', rows: 4, spellcheck: 'false', placeholder: t('tools.jwt.placeholder') });
    ta.value = st.token;
    const out = h('div', { class: 'mt-3' });
    const decode = () => {
      st.token = ta.value;
      out.replaceChildren(...this.jwtView(st));
    };
    ta.addEventListener('input', decode);
    decode();
    setTimeout(() => ta.focus(), 200);
    return h('div', {}, [
      h('div', { class: 'd-flex align-items-center gap-2 mb-2' }, [
        h('span', { class: 'small text-body-secondary' }, [icon('shield-check', 'me-1 text-success'), t('tools.jwt.hint')]),
        h('div', { class: 'btn-group btn-group-sm ms-auto' }, [
          h('button', { class: 'btn btn-outline-secondary', onclick: async () => { try { ta.value = (await api.ClipboardText()).trim(); decode(); } catch (e) { toast(errorText(e), 'danger'); } } }, [icon('clipboard', 'me-1'), t('tools.paste')]),
          h('button', { class: 'btn btn-outline-secondary', onclick: () => { ta.value = ''; decode(); ta.focus(); } }, icon('eraser')),
        ]),
      ]),
      ta,
      out,
    ]);
  }

  jwtView(st) {
    const raw = st.token.trim().replace(/^Bearer\s+/i, '');
    if (!raw) return [];
    const parts = raw.split('.');
    if (parts.length === 5) return [h('div', { class: 'alert alert-info' }, t('tools.jwt.err.jwe'))];
    if (parts.length !== 3) return [h('div', { class: 'alert alert-danger' }, t('tools.jwt.err.parts', { count: parts.length }))];
    let header; let payload; let payloadText;
    try { header = JSON.parse(b64urlText(parts[0])); } catch (e) { return [h('div', { class: 'alert alert-danger' }, t('tools.jwt.err.decode', { part: t('tools.jwt.header'), detail: e.message }))]; }
    try { payloadText = b64urlText(parts[1]); payload = JSON.parse(payloadText); } catch (e) {
      if (payloadText === undefined) return [h('div', { class: 'alert alert-danger' }, t('tools.jwt.err.decode', { part: t('tools.jwt.payload'), detail: e.message }))];
      payload = null;
    }

    const colored = h('div', { class: 'jwt-colored font-monospace small p-2 rounded border mb-3' }, [
      h('span', { class: 'jwt-h' }, parts[0]), '.', h('span', { class: 'jwt-p' }, parts[1]), '.', h('span', { class: 'jwt-s' }, parts[2]),
    ]);
    const statusBadges = h('div', { class: 'd-flex flex-wrap gap-2 mb-3' }, [
      h('span', { class: 'badge text-bg-primary' }, `${t('tools.jwt.alg')}: ${header.alg || '—'}`),
      header.typ ? h('span', { class: 'badge text-bg-secondary' }, header.typ) : null,
      ...(payload && typeof payload === 'object' ? [jwtStatus(payload)] : []),
    ]);
    const jsonCard = (title, cls, obj, text) => h('div', { class: 'card shadow-sm h-100' }, [
      h('div', { class: `card-header py-2 small fw-semibold jwt-head ${cls}` }, title),
      h('div', { class: 'card-body p-0' }, h('pre', { class: 'code-view mb-0', html: highlightJSON(obj !== null && obj !== undefined ? JSON.stringify(obj, null, 2) : text) })),
    ]);
    const cards = h('div', { class: 'row g-3 mb-3' }, [
      h('div', { class: 'col-lg-5' }, jsonCard(t('tools.jwt.header'), 'jwt-h', header)),
      h('div', { class: 'col-lg-7' }, jsonCard(t('tools.jwt.payload'), 'jwt-p', payload, payloadText)),
    ]);
    const claims = payload && typeof payload === 'object' && !Array.isArray(payload) ? this.claimsTable(payload) : null;
    return [colored, statusBadges, cards, claims, this.jwtVerify(st, raw, header, parts[2])];
  }

  claimsTable(payload) {
    const rows = Object.entries(payload).map(([k, v]) => {
      const desc = `tools.jwt.c.${k}`;
      const known = t(desc) !== desc;
      let val = typeof v === 'string' ? v : JSON.stringify(v);
      let extra = null;
      if (['exp', 'iat', 'nbf', 'auth_time', 'updated_at'].includes(k) && typeof v === 'number') {
        const d = new Date(v * 1000);
        extra = h('div', { class: 'small text-body-secondary' }, `${d.toLocaleString(lang())} · ${relTime(d)}`);
      }
      if (val.length > 300) val = `${val.slice(0, 300)}…`;
      return h('tr', {}, [
        h('td', { class: 'font-monospace tk-key text-nowrap' }, k),
        h('td', { class: 'text-break' }, [h('span', { class: 'font-monospace small' }, val), extra]),
        h('td', { class: 'small text-body-secondary' }, known ? t(desc) : ''),
      ]);
    });
    return h('div', { class: 'card shadow-sm mb-3' }, [
      h('div', { class: 'card-header py-2 small fw-semibold' }, [icon('list-check', 'me-1'), t('tools.jwt.claims')]),
      h('div', { class: 'table-responsive' }, h('table', { class: 'table table-sm mb-0 align-middle' }, [
        h('thead', {}, h('tr', {}, [h('th', {}, t('tools.jwt.claim')), h('th', {}, t('tools.jwt.value')), h('th', {}, t('tools.jwt.meaning'))])),
        h('tbody', {}, rows),
      ])),
    ]);
  }

  jwtVerify(st, token, header, sig) {
    const alg = String(header.alg || '');
    const isHmac = alg.startsWith('HS');
    const key = h('textarea', { class: 'form-control font-monospace small', rows: isHmac ? 1 : 5, spellcheck: 'false', placeholder: isHmac ? '' : '-----BEGIN PUBLIC KEY-----' });
    key.value = st.key;
    key.addEventListener('input', () => { st.key = key.value; });
    const b64 = h('input', { class: 'form-check-input', type: 'checkbox', id: 'jwtB64', checked: st.b64 });
    b64.addEventListener('change', () => { st.b64 = b64.checked; });
    const result = h('span', {});
    const verify = async () => {
      result.replaceChildren(h('span', { class: 'spinner-border spinner-border-sm' }));
      try {
        const r = await api.JWTVerify(token, key.value, b64.checked);
        result.replaceChildren(r.valid
          ? h('span', { class: 'badge text-bg-success fs-6' }, [icon('patch-check-fill', 'me-1'), t('tools.jwt.sigValid')])
          : h('span', { class: 'badge text-bg-danger fs-6' }, [icon('patch-exclamation-fill', 'me-1'), t('tools.jwt.sigInvalid')]));
      } catch (e) {
        result.replaceChildren(h('span', { class: 'text-danger small' }, errorText(e)));
      }
    };
    return h('div', { class: 'card shadow-sm' }, [
      h('div', { class: 'card-header py-2 small fw-semibold jwt-head jwt-s' }, [t('tools.jwt.signature'), h('span', { class: 'badge text-bg-light border ms-2' }, alg || '—')]),
      h('div', { class: 'card-body' }, [
        h('div', { class: 'font-monospace small text-break mb-3 text-body-secondary' }, sig || '—'),
        h('h6', { class: 'small text-uppercase text-body-secondary' }, t('tools.jwt.verify')),
        h('label', { class: 'form-label small' }, t(isHmac ? 'tools.jwt.secret' : 'tools.jwt.publicKey')),
        key,
        isHmac ? h('div', { class: 'form-check mt-2' }, [b64, h('label', { class: 'form-check-label small', for: 'jwtB64' }, t('tools.jwt.secretB64'))]) : null,
        h('div', { class: 'd-flex align-items-center gap-3 mt-3' }, [
          h('button', { class: 'btn btn-sm btn-primary', onclick: verify }, [icon('shield-check', 'me-1'), t('tools.jwt.verifyBtn')]),
          result,
        ]),
      ]),
    ]);
  }

  // ---------- bcrypt

  bcryptTool() {
    const st = this.state.bcrypt;
    const text = h('input', { class: 'form-control font-monospace', type: 'password', value: st.text, autocomplete: 'off' });
    const eye = h('button', { class: 'btn btn-outline-secondary', type: 'button', title: t('tools.bcrypt.show') }, icon('eye'));
    eye.addEventListener('click', () => {
      const show = text.type === 'password';
      text.type = show ? 'text' : 'password';
      eye.replaceChildren(icon(show ? 'eye-slash' : 'eye'));
    });
    const bytes = h('div', { class: 'form-text' });
    const updBytes = () => {
      const n = new TextEncoder().encode(text.value).length;
      bytes.replaceChildren(t('tools.bcrypt.bytes', { count: n }), n > 72 ? h('span', { class: 'text-danger ms-2' }, t('tools.bcrypt.tooLong')) : null);
    };
    text.addEventListener('input', () => { st.text = text.value; updBytes(); });
    updBytes();
    const cost = h('select', { class: 'form-select' }, Array.from({ length: 15 }, (_, i) => i + 4).map((c) => h('option', { value: c },
      t('tools.bcrypt.costOption', { cost: c, rounds: formatNumber(2 ** c) }) + (c === 10 ? ` (${t('tools.bcrypt.costDefault')})` : ''))));
    cost.value = String(st.cost);
    cost.addEventListener('change', () => { st.cost = Number(cost.value); });
    const out = h('input', { class: 'form-control font-monospace', readonly: true, value: st.hash });
    const took = h('div', { class: 'form-text' });
    const genBtn = h('button', { class: 'btn btn-primary', type: 'button' }, [icon('hash', 'me-1'), t('tools.bcrypt.run')]);
    genBtn.addEventListener('click', async () => {
      genBtn.disabled = true;
      genBtn.prepend(h('span', { class: 'spinner-border spinner-border-sm me-2' }));
      try {
        const r = await api.BcryptHash(text.value, Number(cost.value));
        st.hash = r.hash;
        out.value = r.hash;
        took.textContent = t('tools.bcrypt.took', { ms: formatNumber(r.millis), cost: r.cost });
      } catch (e) {
        toast(errorText(e), 'danger', 6000);
      } finally {
        genBtn.disabled = false;
        genBtn.querySelector('.spinner-border')?.remove();
      }
    });

    const vhash = h('input', { class: 'form-control font-monospace', value: st.vhash, placeholder: '$2a$10$…', spellcheck: 'false' });
    vhash.addEventListener('input', () => { st.vhash = vhash.value; });
    const vtext = h('input', { class: 'form-control font-monospace', type: 'password', value: st.vtext, autocomplete: 'off' });
    vtext.addEventListener('input', () => { st.vtext = vtext.value; });
    const vres = h('span', {});
    const check = async () => {
      vres.replaceChildren(h('span', { class: 'spinner-border spinner-border-sm' }));
      try {
        const r = await api.BcryptCompare(vhash.value, vtext.value);
        vres.replaceChildren(r.match
          ? h('span', { class: 'badge text-bg-success fs-6' }, [icon('check-circle-fill', 'me-1'), t('tools.bcrypt.match', { cost: r.cost, ms: formatNumber(r.millis) })])
          : h('span', { class: 'badge text-bg-danger fs-6' }, [icon('x-circle-fill', 'me-1'), t('tools.bcrypt.noMatch', { cost: r.cost })]));
      } catch (e) {
        vres.replaceChildren(h('span', { class: 'text-danger small' }, errorText(e)));
      }
    };

    return h('div', { class: 'row g-3' }, [
      h('div', { class: 'col-lg-6' }, h('div', { class: 'card shadow-sm h-100' }, [
        h('div', { class: 'card-header py-2 small fw-semibold' }, [icon('hash', 'me-1'), t('tools.bcrypt.generate')]),
        h('div', { class: 'card-body' }, [
          h('label', { class: 'form-label small' }, t('tools.bcrypt.text')),
          h('div', { class: 'input-group' }, [text, eye]),
          bytes,
          h('label', { class: 'form-label small mt-3' }, t('tools.bcrypt.cost')),
          cost,
          h('div', { class: 'form-text' }, t('tools.bcrypt.costHint')),
          h('div', { class: 'mt-3' }, genBtn),
          h('label', { class: 'form-label small mt-3' }, t('tools.bcrypt.result')),
          h('div', { class: 'input-group' }, [
            out,
            h('button', { class: 'btn btn-outline-secondary', title: t('tools.copy'), onclick: () => out.value && copyText(out.value) }, icon('copy')),
          ]),
          took,
        ]),
      ])),
      h('div', { class: 'col-lg-6' }, h('div', { class: 'card shadow-sm h-100' }, [
        h('div', { class: 'card-header py-2 small fw-semibold' }, [icon('patch-check', 'me-1'), t('tools.bcrypt.verify')]),
        h('div', { class: 'card-body' }, [
          h('label', { class: 'form-label small' }, t('tools.bcrypt.hash')),
          vhash,
          h('button', { class: 'btn btn-link btn-sm px-0', onclick: () => { if (st.hash) { vhash.value = st.hash; st.vhash = st.hash; vtext.value = text.value; st.vtext = text.value; } } }, [icon('arrow-return-left', 'me-1'), t('tools.bcrypt.useResult')]),
          h('label', { class: 'form-label small d-block mt-2' }, t('tools.bcrypt.text')),
          vtext,
          h('div', { class: 'd-flex align-items-center gap-3 mt-3' }, [
            h('button', { class: 'btn btn-outline-primary', onclick: check }, [icon('search', 'me-1'), t('tools.bcrypt.check')]),
            vres,
          ]),
        ]),
      ])),
    ]);
  }
}

function b64urlText(s) {
  let b = s.replace(/-/g, '+').replace(/_/g, '/');
  while (b.length % 4) b += '=';
  const bin = atob(b);
  const bytes = Uint8Array.from(bin, (c) => c.charCodeAt(0));
  return new TextDecoder('utf-8', { fatal: true }).decode(bytes);
}

function relTime(d) {
  const diff = (d.getTime() - Date.now()) / 1000;
  const rtf = new Intl.RelativeTimeFormat(lang(), { numeric: 'auto' });
  const abs = Math.abs(diff);
  const units = [['year', 31536000], ['month', 2592000], ['day', 86400], ['hour', 3600], ['minute', 60], ['second', 1]];
  for (const [u, s] of units) if (abs >= s || u === 'second') return rtf.format(Math.round(diff / s), u);
  return '';
}

function jwtStatus(p) {
  const now = Date.now() / 1000;
  const fmt = (s) => new Date(s * 1000).toLocaleString(lang());
  if (typeof p.nbf === 'number' && p.nbf > now) {
    return h('span', { class: 'badge text-bg-warning' }, [icon('hourglass-split', 'me-1'), t('tools.jwt.status.notYet', { date: fmt(p.nbf) })]);
  }
  if (typeof p.exp === 'number') {
    return p.exp < now
      ? h('span', { class: 'badge text-bg-danger' }, [icon('clock-history', 'me-1'), t('tools.jwt.status.expired', { rel: relTime(new Date(p.exp * 1000)) })])
      : h('span', { class: 'badge text-bg-success' }, [icon('clock', 'me-1'), t('tools.jwt.status.valid', { date: fmt(p.exp) })]);
  }
  return h('span', { class: 'badge text-bg-light border' }, t('tools.jwt.status.noExp'));
}
