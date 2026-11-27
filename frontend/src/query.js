// "Query builder" pane: click together XPath / JSONPath expressions, choose
// fields to extract and export the results.
import { api, errorText, isCancelled } from './api.js';
import { t } from './i18n.js';
import { h, icon, KIND_ICONS, KIND_CLASS, nodeLabel, formatNumber, toast } from './util.js';
import { buildQuery, stepsFromSegments, jsonIndexConflict } from './paths.js';

const OPS = ['eq', 'ne', 'lt', 'le', 'gt', 'ge', 'contains', 'starts', 'regex', 'exists', 'notexists'];

export class QueryPane {
  constructor(pane, app) {
    this.pane = pane;
    this.app = app;
    this.reset();
  }

  get lang() { return (this.app.doc && this.app.doc.queryLanguage) || 'jsonpath'; }

  reset() {
    this.steps = [];
    this.fields = [];
    this.expr = '';
    this.manual = false;
    this.result = null;
    this.view = 'nodes';
    this.exact = false;
    this.render();
  }

  setFromSegments(segments) {
    this.steps = stepsFromSegments(segments, this.lang, this.exact);
    this.manual = false;
    this.fields = [];
    this.regen();
    this.render();
    this.suggest();
  }

  regen() {
    if (!this.manual) this.expr = buildQuery(this.steps, this.lang);
  }

  changed() {
    this.manual = false;
    this.regen();
    if (this.exprInput) this.exprInput.value = this.expr;
    if (this.warn) this.warn.classList.toggle('d-none', !(this.lang === 'jsonpath' && jsonIndexConflict(this.steps)));
    if (this.manualNote) this.manualNote.classList.add('d-none');
  }

  render() {
    if (!this.app.doc) { this.pane.replaceChildren(); return; }
    const lang = this.lang;
    // expression bar
    this.exprInput = h('input', { class: 'form-control font-monospace', value: this.expr, spellcheck: 'false', placeholder: lang === 'xpath' ? '//item[@id="1"]' : '$.items[*]' });
    this.exprInput.addEventListener('input', () => { this.expr = this.exprInput.value; this.manual = true; this.manualNote.classList.toggle('d-none', !this.steps.length); });
    this.exprInput.addEventListener('keydown', (e) => { if (e.key === 'Enter') this.run(); });
    this.limitSel = h('select', { class: 'form-select flex-grow-0 w-auto' }, [100, 1000, 10000, 100000].map((n) => h('option', { value: n }, formatNumber(n))));
    this.limitSel.value = String(this.limit || 1000);
    this.limitSel.addEventListener('change', () => { this.limit = Number(this.limitSel.value); });
    this.manualNote = h('div', { class: 'form-text text-warning d-none' }, t('query.manual'));
    const exprCard = h('div', { class: 'card shadow-sm mb-3' }, h('div', { class: 'card-body' }, [
      h('label', { class: 'form-label small text-body-secondary d-flex align-items-center' }, [
        t('query.expression'), h('span', { class: 'badge text-bg-secondary ms-2' }, t(`query.language.${lang}`)),
        h('a', { class: 'ms-auto small', 'data-bs-toggle': 'collapse', href: '#queryHelp', role: 'button' }, [icon('question-circle', 'me-1'), t('query.help')]),
      ]),
      h('div', { class: 'collapse', id: 'queryHelp' }, h('div', { class: 'alert alert-light border small py-2 font-monospace' }, t(lang === 'xpath' ? 'query.helpXpath' : 'query.helpJsonpath'))),
      h('div', { class: 'input-group' }, [
        h('span', { class: 'input-group-text' }, icon('funnel')),
        this.exprInput,
        this.limitSel,
        h('button', { class: 'btn btn-primary', onclick: () => this.run() }, [icon('play-fill', 'me-1'), t('query.run')]),
      ]),
      this.manualNote,
    ]));

    // steps builder
    const exact = h('input', { class: 'form-check-input', type: 'checkbox', id: 'qExact', checked: this.exact });
    exact.addEventListener('change', () => { this.exact = exact.checked; });
    this.warn = h('div', { class: `alert alert-warning small py-2 ${lang === 'jsonpath' && jsonIndexConflict(this.steps) ? '' : 'd-none'}` }, t('query.jsonIndexIgnored'));
    const stepsCard = h('div', { class: 'card shadow-sm mb-3' }, [
      h('div', { class: 'card-header d-flex align-items-center gap-2 py-2 flex-wrap' }, [
        icon('signpost-split', 'text-body-secondary'), h('span', { class: 'fw-semibold small' }, t('query.steps')),
        h('div', { class: 'ms-auto d-flex align-items-center gap-2' }, [
          h('div', { class: 'form-check form-switch mb-0 small' }, [exact, h('label', { class: 'form-check-label', for: 'qExact' }, t('query.exactPositions'))]),
          h('button', { class: 'btn btn-sm btn-outline-primary', onclick: () => this.app.buildQueryFrom(this.app.tree.selected, false) }, [icon('cursor', 'me-1'), t('query.fromNode')]),
          h('button', { class: 'btn btn-sm btn-outline-secondary', onclick: () => this.reset() }, [icon('x-lg', 'me-1'), t('query.clear')]),
        ]),
      ]),
      h('div', { class: 'card-body' }, [
        h('p', { class: 'small text-body-secondary' }, t('query.stepsHint')),
        this.warn,
        h('div', { class: 'vstack gap-2' }, this.steps.map((s, i) => this.stepRow(s, i))),
        h('button', { class: 'btn btn-sm btn-outline-secondary mt-2', onclick: () => { this.steps.push({ axis: this.steps.length ? 'child' : 'desc', name: '', index: '', conds: [] }); this.changed(); this.render(); } }, [icon('plus-lg', 'me-1'), t('query.addStep')]),
      ]),
    ]);

    this.pane.replaceChildren(exprCard, stepsCard, this.fieldsCard(), this.resultsBox());
    this.renderResults();
  }

  stepRow(s, i) {
    const lang = this.lang;
    const axis = h('select', { class: 'form-select form-select-sm', style: 'max-width: 13rem' }, ['child', 'desc'].map((a) => h('option', { value: a }, t(`query.axis.${a}`))));
    axis.value = s.axis;
    axis.addEventListener('change', () => { s.axis = axis.value; this.changed(); });
    const name = h('input', { class: 'form-control form-control-sm font-monospace', value: s.name, placeholder: lang === 'jsonpath' ? t('query.arrayItems') : '*', list: 'qNames' });
    name.addEventListener('input', () => { s.name = name.value.trim(); this.changed(); });
    const idx = h('input', { class: 'form-control form-control-sm', type: 'number', min: lang === 'xpath' ? 0 : undefined, value: s.index, placeholder: t('query.anyIndex'), title: t('query.indexHint'), style: 'max-width: 6.5rem' });
    idx.addEventListener('input', () => { s.index = idx.value === '' ? '' : Number(idx.value); this.changed(); });
    const conds = h('div', { class: 'vstack gap-1 mt-2' }, s.conds.map((c, j) => this.condRow(s, c, j)));
    const addCond = h('button', { class: 'btn btn-sm btn-link px-0', onclick: () => { s.conds.push({ field: '', op: 'eq', value: '' }); this.changed(); this.render(); } }, [icon('plus-circle', 'me-1'), t('query.addCondition')]);
    const del = h('button', { class: 'btn btn-sm btn-outline-danger', title: t('actions.delete'), onclick: () => { this.steps.splice(i, 1); this.changed(); this.render(); } }, icon('x-lg'));
    return h('div', { class: 'step-row border rounded p-2' }, [
      h('div', { class: 'd-flex gap-2 align-items-center' }, [
        h('span', { class: 'badge rounded-pill text-bg-primary step-no' }, String(i + 1)),
        axis,
        h('div', { class: 'input-group input-group-sm' }, [h('span', { class: 'input-group-text' }, t('query.name')), name]),
        h('div', { class: 'input-group input-group-sm', style: 'max-width: 12rem' }, [h('span', { class: 'input-group-text' }, t('query.index')), idx]),
        del,
      ]),
      conds,
      addCond,
    ]);
  }

  condRow(s, c, j) {
    const field = h('input', { class: 'form-control form-control-sm font-monospace', value: c.field, placeholder: t('query.fieldSelf'), list: 'qFields' });
    field.addEventListener('input', () => { c.field = field.value.trim(); this.changed(); });
    const op = h('select', { class: 'form-select form-select-sm', style: 'max-width: 11rem' }, OPS.map((o) => h('option', { value: o }, t(`query.op.${o}`))));
    op.value = c.op;
    const val = h('input', { class: 'form-control form-control-sm', value: c.value, placeholder: t('query.valuePh') });
    const sync = () => { val.disabled = c.op === 'exists' || c.op === 'notexists'; };
    op.addEventListener('change', () => { c.op = op.value; sync(); this.changed(); });
    val.addEventListener('input', () => { c.value = val.value; this.changed(); });
    sync();
    const del = h('button', { class: 'btn btn-sm btn-link text-danger', onclick: () => { s.conds.splice(j, 1); this.changed(); this.render(); } }, icon('dash-circle'));
    return h('div', { class: 'd-flex gap-2 align-items-center ps-4' }, [icon('arrow-return-right', 'text-body-secondary'), field, op, val, del]);
  }

  fieldsCard() {
    const list = h('div', { class: 'd-flex flex-wrap gap-2' });
    if (!this.fields.length) list.append(h('span', { class: 'small text-body-secondary' }, t('query.noFields')));
    this.fields.forEach((f) => {
      const id = `fld-${Math.random().toString(36).slice(2)}`;
      const cb = h('input', { class: 'btn-check', type: 'checkbox', id, checked: f.checked, autocomplete: 'off' });
      cb.addEventListener('change', () => { f.checked = cb.checked; });
      list.append(cb, h('label', { class: 'btn btn-sm btn-outline-primary', for: id }, [
        f.path === '' ? t('query.fieldSelf') : h('span', { class: 'font-monospace' }, f.path),
        f.count ? h('span', { class: 'badge text-bg-light ms-1' }, String(f.count)) : null,
      ]));
    });
    const custom = h('input', { class: 'form-control form-control-sm font-monospace', placeholder: t('query.customField') });
    const add = () => {
      const v = custom.value.trim();
      if (!this.fields.some((f) => f.path === v)) this.fields.push({ path: v, checked: true, count: 0 });
      this.render();
    };
    custom.addEventListener('keydown', (e) => { if (e.key === 'Enter') add(); });
    const dl = h('datalist', { id: 'qFields' }, this.fields.map((f) => h('option', { value: f.path })));
    return h('div', { class: 'card shadow-sm mb-3' }, [
      h('div', { class: 'card-header d-flex align-items-center gap-2 py-2' }, [
        icon('ui-checks', 'text-body-secondary'), h('span', { class: 'fw-semibold small' }, t('query.fields')),
        h('button', { class: 'btn btn-sm btn-outline-primary ms-auto', onclick: () => this.suggest() }, [icon('magic', 'me-1'), t('query.suggest')]),
      ]),
      h('div', { class: 'card-body' }, [
        h('p', { class: 'small text-body-secondary' }, t('query.fieldsHint')),
        list,
        h('div', { class: 'input-group input-group-sm mt-3', style: 'max-width: 36rem' }, [custom, h('button', { class: 'btn btn-outline-secondary', onclick: add }, [icon('plus-lg', 'me-1'), t('query.add')])]),
        dl,
      ]),
    ]);
  }

  async suggest() {
    if (!this.expr) return;
    try {
      const sug = await this.app.busy('query', api.SuggestFields(this.expr));
      const checked = new Set(this.fields.filter((f) => f.checked).map((f) => f.path));
      const custom = this.fields.filter((f) => !sug.some((s) => s.path === f.path));
      this.fields = [...sug.map((s) => ({ path: s.path, count: s.count, checked: checked.has(s.path) })), ...custom];
      this.render();
    } catch (e) {
      if (!isCancelled(e)) toast(errorText(e), 'danger');
    }
  }

  resultsBox() {
    this.resultsEl = h('div', { class: 'mb-4' });
    return this.resultsEl;
  }

  async run() {
    this.expr = this.exprInput.value;
    const fields = this.fields.filter((f) => f.checked).map((f) => f.path);
    const limit = Number(this.limitSel.value);
    this.resultsEl.replaceChildren(h('div', { class: 'small text-body-secondary' }, [h('span', { class: 'spinner-border spinner-border-sm me-2' }), t('status.op.query')]));
    try {
      if (fields.length) {
        const tb = await this.app.busy('query', api.Extract(this.expr, fields, limit));
        this.result = { items: tb.nodes || [], table: tb, truncated: tb.truncated, millis: tb.millis };
        this.view = 'table';
      } else {
        const r = await this.app.busy('query', api.Query(this.expr, limit));
        this.result = { items: r.items || [], table: null, truncated: r.truncated, millis: r.millis };
        this.view = 'nodes';
      }
      this.renderResults();
    } catch (e) {
      this.resultsEl.replaceChildren(h('div', { class: isCancelled(e) ? 'alert alert-secondary' : 'alert alert-danger' }, errorText(e)));
    }
  }

  renderResults() {
    const r = this.result;
    if (!r || !this.resultsEl) return;
    const tabs = h('ul', { class: 'nav nav-pills nav-sm' }, [
      ['nodes', 'query.resultsNodes', 'diagram-3'],
      ['table', 'query.resultsTable', 'table'],
    ].map(([v, key, ic]) => h('li', { class: 'nav-item' }, h('button', {
      class: `nav-link py-1 px-2 ${this.view === v ? 'active' : ''}`, disabled: v === 'table' && !r.table,
      onclick: () => { this.view = v; this.renderResults(); },
    }, [icon(ic, 'me-1'), t(key)]))));
    const exportBtns = h('div', { class: 'btn-group btn-group-sm ms-auto' }, [
      r.table ? h('button', { class: 'btn btn-outline-secondary', onclick: () => this.exportTable('csv') }, [icon('filetype-csv', 'me-1'), t('query.exportCsv')]) : null,
      r.table ? h('button', { class: 'btn btn-outline-secondary', onclick: () => this.exportTable('json') }, [icon('filetype-json', 'me-1'), t('query.exportJson')]) : null,
      h('button', { class: 'btn btn-outline-secondary', onclick: () => this.exportNodes(), disabled: !r.items.length }, [icon('box-arrow-up-right', 'me-1'), t('query.exportNodes')]),
    ]);
    const head = h('div', { class: 'd-flex align-items-center gap-2 mb-2 flex-wrap' }, [
      tabs,
      h('span', { class: 'small fw-semibold ms-2' }, t('query.results', { count: formatNumber(r.items.length), ms: formatNumber(r.millis) })),
      r.truncated ? h('span', { class: 'badge text-bg-warning' }, t('query.truncated')) : null,
      exportBtns,
    ]);
    if (!r.items.length) {
      this.resultsEl.replaceChildren(head, h('p', { class: 'text-body-secondary' }, t('query.none')));
      return;
    }
    const body = this.view === 'table' && r.table ? this.tableView(r) : this.nodesView(r);
    this.resultsEl.replaceChildren(head, body);
  }

  reveal(info) {
    api.LocateNode(info.start, info.end).then((chain) => this.app.tree.reveal(chain)).catch((e) => toast(errorText(e), 'danger'));
  }

  nodesView(r) {
    const list = h('div', { class: 'list-group shadow-sm query-results' });
    r.items.slice(0, 2000).forEach((it) => {
      const b = h('button', { type: 'button', class: 'list-group-item list-group-item-action py-2 d-flex gap-2 align-items-center' }, [
        icon(KIND_ICONS[it.kind], KIND_CLASS[it.kind]),
        h('span', { class: 'fw-semibold text-nowrap' }, nodeLabel(it)),
        h('span', { class: 'small text-body-secondary text-truncate' }, it.scalar ? it.preview : (it.attrs || []).map((a) => `${a.name}="${a.value}"`).join(' ')),
        h('span', { class: 'ms-auto small font-monospace text-body-secondary' }, `@${formatNumber(it.start)}`),
      ]);
      b.addEventListener('click', () => this.reveal(it));
      list.append(b);
    });
    return list;
  }

  tableView(r) {
    const tb = r.table;
    const cols = tb.columns.map((c) => (c === '' ? t('query.fieldSelf') : c));
    return h('div', { class: 'table-responsive border rounded shadow-sm result-table' }, h('table', { class: 'table table-sm table-striped table-hover mb-0' }, [
      h('thead', { class: 'sticky-top' }, h('tr', {}, [h('th', { class: 'text-body-secondary' }, '#'), ...cols.map((c) => h('th', { class: 'font-monospace' }, c))])),
      h('tbody', {}, (tb.rows || []).slice(0, 5000).map((row, i) => {
        const tr = h('tr', { class: 'clickable' }, [h('td', { class: 'text-body-secondary' }, String(i + 1)), ...row.map((v) => h('td', { class: 'text-truncate', style: 'max-width: 24rem', title: v }, v))]);
        tr.addEventListener('click', () => this.reveal(tb.nodes[i]));
        return tr;
      })),
    ]));
  }

  async exportTable(kind) {
    try {
      const p = await api.ExportTable(kind, this.result.table.columns, this.result.table.rows || []);
      if (p) toast(t('query.exported', { path: p }), 'success');
    } catch (e) { toast(errorText(e), 'danger'); }
  }

  async exportNodes() {
    try {
      const p = await this.app.busy('query', api.ExportMatches(this.expr, Number(this.limitSel.value)));
      if (p) toast(t('query.exported', { path: p }), 'success');
    } catch (e) { if (!isCancelled(e)) toast(errorText(e), 'danger'); }
  }
}
