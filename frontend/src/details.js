// Right-hand "Node" pane: properties, attributes, value, children preview,
// content viewer and edit actions.
import { api, errorText, isCancelled } from './api.js';
import { t } from './i18n.js';
import { h, icon, KIND_ICONS, KIND_CLASS, nodeLabel, formatBytes, formatNumber, copyText, toast } from './util.js';
import { highlight } from './highlight.js';
import { pathString } from './paths.js';
import { openModal, confirmDialog } from './modal.js';

const CHUNK = 256 * 1024;
const PRETTY_MAX = 16 * 1024 * 1024;
const RAW_EDIT_MAX = 4 * 1024 * 1024;

export class Details {
  constructor(pane, app) {
    this.pane = pane;
    this.app = app;
    this.node = null;
    this.seq = 0;
    this.renderEmpty();
  }

  renderEmpty() {
    this.node = null;
    this.pane.replaceChildren(h('div', { class: 'empty-state text-body-secondary' }, [icon('cursor', 'fs-1 d-block mb-2 opacity-50'), t('node.nothing')]));
  }

  refresh() {
    if (this.node) this.show(this.node);
    else this.renderEmpty();
  }

  async show(node) {
    this.node = node;
    const my = ++this.seq;
    const info = node.info;
    let d;
    try {
      d = await api.Details(info.start, info.end, info.index);
    } catch (e) {
      if (my === this.seq) this.pane.replaceChildren(h('div', { class: 'alert alert-danger' }, errorText(e)));
      return;
    }
    if (my !== this.seq) return;
    this.details = d;
    const pending = this.app.changes.some((c) => c.start >= Math.max(info.start, 0) && c.end <= info.end);

    const frag = [];
    frag.push(this.breadcrumb(node));
    frag.push(this.header(node, d));
    if (pending && info.kind !== 'document') {
      frag.push(h('div', { class: 'alert alert-warning py-2 small d-flex align-items-center gap-2' }, [icon('pencil-square'), t('node.hasPending')]));
    }
    frag.push(this.props(node, d));
    if (d.attrs && d.attrs.length) frag.push(this.attrsCard(d.attrs));
    if (d.hasValue && info.kind !== 'document') frag.push(this.valueCard(d));
    if (info.hasChildren) frag.push(this.childrenCard(node));
    frag.push(this.contentCard(node, d, pending));
    this.pane.replaceChildren(...frag);
    this.loadPath(node, my);
  }

  breadcrumb(node) {
    const items = this.app.tree.ancestors(node).map((n, i, arr) => {
      const last = i === arr.length - 1;
      const label = this.app.tree.label(n);
      return h('li', { class: `breadcrumb-item ${last ? 'active' : ''}` }, last ? label
        : h('a', { href: '#', onclick: (e) => { e.preventDefault(); this.app.tree.select(n, true); } }, label));
    });
    return h('nav', { 'aria-label': 'breadcrumb' }, h('ol', { class: 'breadcrumb small mb-2 node-breadcrumb' }, items));
  }

  header(node, d) {
    const info = node.info;
    const caps = d.caps || {};
    const btn = (ic, key, fn, variant = 'outline-secondary', show = true) => (show
      ? h('button', { type: 'button', class: `btn btn-sm btn-${variant}`, title: t(key), onclick: fn }, [icon(ic), h('span', { class: 'd-none d-xl-inline ms-1' }, t(key))])
      : null);
    const editable = this.app.doc.editable;
    const actions = h('div', { class: 'd-flex flex-wrap gap-2 ms-auto' }, [
      h('div', { class: 'btn-group' }, [
        btn('input-cursor-text', 'actions.editValue', () => this.editValue(node, d), 'outline-secondary', editable && caps.setValue),
        btn('fonts', 'actions.rename', () => this.rename(node), 'outline-secondary', editable && caps.rename),
        btn('code-square', 'actions.editRaw', () => this.editRaw(node), 'outline-secondary', editable && caps.editRaw),
        btn('plus-square', 'actions.appendChild', () => this.appendChild(node, d), 'outline-secondary', editable && caps.appendChild),
      ].filter(Boolean)),
      editable && caps.delete ? btn('trash3', 'actions.delete', () => this.remove(node), 'outline-danger') : null,
      h('button', { type: 'button', class: 'btn btn-sm btn-primary', onclick: () => this.app.buildQueryFrom(node) }, [icon('funnel', 'me-1'), t('node.buildQuery')]),
    ]);
    return h('div', { class: 'd-flex align-items-center gap-3 mb-3 flex-wrap' }, [
      h('div', { class: 'node-badge-icon' }, icon(KIND_ICONS[info.kind], KIND_CLASS[info.kind])),
      h('div', {}, [
        h('h5', { class: 'mb-0 node-title text-break' }, this.app.tree.label(node)),
        h('div', { class: 'd-flex gap-2 mt-1' }, [
          h('span', { class: 'badge rounded-pill text-bg-light border' }, t(`kind.${info.kind}`)),
          h('span', { class: 'badge rounded-pill text-bg-light border' }, formatBytes(d.size)),
        ]),
      ]),
      actions,
    ]);
  }

  props(node, d) {
    const info = node.info;
    const pathCode = h('code', { class: 'node-path text-break' }, h('span', { class: 'placeholder-glow' }, h('span', { class: 'placeholder col-6' })));
    this.pathEl = pathCode;
    const rows = [
      [t('node.path'), h('div', { class: 'd-flex align-items-start gap-2' }, [
        pathCode,
        h('button', { class: 'btn btn-sm btn-link p-0 ms-auto', title: t('node.copyPath'), onclick: () => copyText(pathCode.textContent) }, icon('clipboard')),
      ])],
      [t('node.offset'), info.kind === 'document' ? `0 – ${formatNumber(d.size)}` : `${formatNumber(info.start)} – ${formatNumber(info.end)}`],
    ];
    if (info.index >= 0) rows.push([t('node.index'), formatNumber(info.index)]);
    if (info.hasChildren) {
      const cell = h('span', {}, node.total >= 0 ? formatNumber(node.total) : '');
      const btn = h('button', { class: 'btn btn-sm btn-outline-secondary py-0 ms-2', onclick: async () => {
        btn.disabled = true;
        try {
          const n = await this.app.busy('count', api.CountChildren(info.start, info.end));
          node.total = n;
          cell.textContent = formatNumber(n);
          btn.remove();
        } catch (e) {
          if (!isCancelled(e)) toast(errorText(e), 'danger');
          btn.disabled = false;
        }
      } }, [icon('calculator', 'me-1'), t('node.countChildren')]);
      rows.push([t('node.children'), h('span', {}, [cell, node.total >= 0 ? null : btn])]);
    }
    return h('div', { class: 'card shadow-sm mb-3' }, h('div', { class: 'card-body py-2' },
      h('table', { class: 'table table-sm table-borderless mb-0 props-table' }, h('tbody', {},
        rows.map(([k, v]) => h('tr', {}, [h('th', { class: 'text-body-secondary fw-normal' }, k), h('td', {}, v)]))))));
  }

  async loadPath(node, my) {
    try {
      const segs = await api.NodePath(node.info.start, node.info.end);
      if (my !== this.seq || !this.pathEl) return;
      node.segments = segs;
      this.pathEl.textContent = pathString(segs, this.app.doc.queryLanguage);
    } catch (e) {
      if (my === this.seq && this.pathEl) this.pathEl.textContent = '—';
    }
  }

  attrsCard(attrs) {
    return this.card('tags', t('node.attributes'), h('div', { class: 'table-responsive' }, h('table', { class: 'table table-sm table-hover mb-0' }, [
      h('thead', {}, h('tr', {}, [h('th', {}, t('node.attrName')), h('th', {}, t('node.attrValue'))])),
      h('tbody', {}, attrs.map((a) => h('tr', {}, [h('td', { class: 'font-monospace tk-attr' }, a.name), h('td', { class: 'text-break' }, a.value)]))),
    ])), true);
  }

  valueCard(d) {
    const pre = h('pre', { class: 'value-box mb-0' }, d.value);
    return this.card('card-text', t('node.value'), [
      pre,
      d.truncated ? h('div', { class: 'small text-warning mt-1' }, t('node.valueTruncated')) : null,
    ], false, h('button', { class: 'btn btn-sm btn-link p-0', title: t('node.copy'), onclick: () => copyText(d.value) }, icon('clipboard')));
  }

  childrenCard(node) {
    const tbody = h('tbody', {}, h('tr', {}, h('td', { colspan: 4, class: 'text-body-secondary' }, t('tree.loading'))));
    const card = this.card('diagram-3', t('node.childrenPreview', { count: 100 }), h('div', { class: 'table-responsive children-table' }, h('table', { class: 'table table-sm table-hover mb-0 align-middle' }, [
      h('thead', { class: 'sticky-top' }, h('tr', {}, [h('th', {}, t('node.colName')), h('th', {}, t('node.colType')), h('th', {}, t('node.colValue')), h('th', { class: 'text-end' }, t('node.colSize'))])),
      tbody,
    ])), true);
    const my = this.seq;
    api.Children(node.info.start, node.info.end, 0, 100).then((page) => {
      if (my !== this.seq) return;
      tbody.replaceChildren(...page.items.map((c) => {
        const tr = h('tr', { class: 'clickable' }, [
          h('td', { class: 'text-nowrap' }, [icon(KIND_ICONS[c.kind], `${KIND_CLASS[c.kind]} me-2`), nodeLabel(c)]),
          h('td', { class: 'text-body-secondary small' }, t(`kind.${c.kind}`)),
          h('td', { class: 'text-truncate small', style: 'max-width: 28rem' }, c.scalar ? c.preview : (c.attrs || []).map((a) => `${a.name}="${a.value}"`).join(' ')),
          h('td', { class: 'text-end text-body-secondary small text-nowrap' }, formatBytes(c.end - c.start)),
        ]);
        tr.addEventListener('click', () => this.app.tree.revealChild(node, c));
        return tr;
      }));
    }).catch((e) => tbody.replaceChildren(h('tr', {}, h('td', { colspan: 4, class: 'text-danger' }, errorText(e)))));
    return card;
  }

  card(ic, title, body, flush = false, extra = null) {
    return h('div', { class: 'card shadow-sm mb-3' }, [
      h('div', { class: 'card-header d-flex align-items-center gap-2 py-2' }, [icon(ic, 'text-body-secondary'), h('span', { class: 'fw-semibold small' }, title), extra ? h('span', { class: 'ms-auto' }, extra) : null]),
      h('div', { class: flush ? 'card-body p-0' : 'card-body' }, body),
    ]);
  }

  contentCard(node, d, pending) {
    const info = node.info;
    const fmt = this.app.doc.format;
    const size = d.size;
    const pre = h('pre', { class: 'code-view mb-0' });
    const more = h('button', { class: 'btn btn-sm btn-outline-primary m-2 d-none' });
    const note = h('div', { class: 'small text-body-secondary px-3 pt-2 d-none' });
    const canPretty = size <= PRETTY_MAX;
    let mode = canPretty && size <= 2 * 1024 * 1024 ? 'pretty' : 'raw';
    let loaded = 0;
    const my = this.seq;

    const loadRaw = async (append) => {
      if (!append) { loaded = 0; pre.innerHTML = ''; }
      const c = await api.Content(info.start, info.end, loaded, CHUNK);
      if (my !== this.seq) return;
      pre.insertAdjacentHTML('beforeend', highlight(c.text, fmt));
      loaded = c.to;
      if (c.to < c.total) {
        more.textContent = t('node.loadMoreContent', { loaded: formatBytes(c.to), total: formatBytes(c.total) });
        more.classList.remove('d-none');
      } else more.classList.add('d-none');
    };
    const render = async () => {
      group.querySelectorAll('button').forEach((b) => b.classList.toggle('active', b.dataset.mode === mode));
      note.classList.add('d-none');
      more.classList.add('d-none');
      try {
        if (mode === 'raw') return await loadRaw(false);
        const text = mode === 'changes' ? await api.PreviewChanges(info.start, info.end) : await api.Pretty(info.start, info.end);
        if (my !== this.seq) return;
        pre.innerHTML = highlight(text, fmt);
      } catch (e) {
        note.textContent = errorText(e);
        note.classList.remove('d-none');
        mode = 'raw';
        await loadRaw(false);
      }
    };
    more.addEventListener('click', () => loadRaw(true));
    const modeBtn = (m, key, disabled) => h('button', { type: 'button', class: 'btn btn-outline-secondary', 'data-mode': m, disabled, onclick: () => { mode = m; render(); } }, t(key));
    const group = h('div', { class: 'btn-group btn-group-sm' }, [
      modeBtn('raw', 'node.raw', false),
      modeBtn('pretty', 'node.pretty', !canPretty),
      pending && info.kind !== 'document' && size <= RAW_EDIT_MAX ? modeBtn('changes', 'node.withChanges', false) : null,
    ]);
    const copyBtn = h('button', { class: 'btn btn-sm btn-link', title: t('node.copy'), onclick: () => copyText(pre.textContent) }, icon('clipboard'));
    render();
    return this.card('file-earmark-code', t('node.content'), [note, h('div', { class: 'code-wrap' }, pre), more], true, h('div', { class: 'd-flex align-items-center gap-2' }, [group, copyBtn]));
  }

  // ---------- edit actions

  name(node) {
    return this.app.tree.label(node);
  }

  async editValue(node, d) {
    const types = d.caps.valueTypes || ['text'];
    const kindToType = { string: 'string', number: 'number', bool: 'bool', null: 'null' };
    const sel = h('select', { class: 'form-select' }, types.map((ty) => h('option', { value: ty }, t(`edit.type.${ty}`))));
    sel.value = kindToType[node.info.kind] || types[0];
    const ta = h('textarea', { class: 'form-control font-monospace', rows: 6 });
    ta.value = d.hasValue && node.info.kind !== 'null' ? d.value : '';
    const sync = () => { ta.disabled = sel.value === 'null'; };
    sel.addEventListener('change', sync);
    sync();
    const body = h('div', {}, [
      types.length > 1 ? h('div', { class: 'mb-3' }, [h('label', { class: 'form-label' }, t('edit.valueType')), sel]) : null,
      h('label', { class: 'form-label' }, t('edit.value')), ta,
    ]);
    openModal({
      title: t('edit.valueTitle', { name: this.name(node) }), body, okIcon: 'check-lg', size: 'lg',
      onOk: async () => this.app.applyChanges(await api.SetValue(node.info.start, node.info.end, node.info.index, ta.value, sel.value)),
    });
  }

  rename(node) {
    const inp = h('input', { class: 'form-control font-monospace', value: node.info.name });
    openModal({
      title: t('edit.renameTitle', { name: this.name(node) }),
      body: h('div', {}, [h('label', { class: 'form-label' }, t('edit.newName')), inp]),
      okIcon: 'check-lg',
      onOk: async () => this.app.applyChanges(await api.Rename(node.info.start, node.info.end, node.info.index, inp.value)),
    });
  }

  async editRaw(node) {
    const info = node.info;
    if (info.end - info.start > RAW_EDIT_MAX) { toast(t('edit.tooLarge'), 'warning'); return; }
    const c = await api.Content(info.start, info.end, 0, RAW_EDIT_MAX);
    let text = c.text;
    if (this.app.doc.format === 'json' && info.name) {
      // members: edit only the value part
      let i = 1;
      while (i < text.length && text[i] !== '"') i += text[i] === '\\' ? 2 : 1;
      const colon = text.indexOf(':', i + 1);
      text = text.slice(colon + 1).trimStart();
    }
    const ta = h('textarea', { class: 'form-control font-monospace raw-editor', rows: 18, spellcheck: 'false' });
    ta.value = text;
    ta.addEventListener('keydown', (e) => {
      if (e.key === 'Tab') {
        e.preventDefault();
        const s = ta.selectionStart;
        ta.setRangeText('  ', s, ta.selectionEnd, 'end');
      }
    });
    openModal({
      title: t('edit.rawTitle', { name: this.name(node) }), size: 'xl', okIcon: 'check-lg',
      body: h('div', {}, [ta, h('div', { class: 'form-text' }, t('edit.rawHint'))]),
      onOk: async () => this.app.applyChanges(await api.ReplaceRaw(info.start, info.end, info.index, ta.value)),
    });
  }

  appendChild(node, d) {
    const isJson = this.app.doc.format === 'json';
    const needsName = d.caps.childNeedsName;
    const name = h('input', { class: 'form-control font-monospace' });
    const raw = h('textarea', { class: 'form-control font-monospace', rows: 6, spellcheck: 'false', placeholder: isJson ? '"value"' : '<element attr="x">text</element>' });
    if (isJson) raw.value = '""';
    openModal({
      title: t('edit.appendTitle', { name: this.name(node) }), size: 'lg', okIcon: 'plus-lg',
      body: h('div', {}, [
        needsName ? h('div', { class: 'mb-3' }, [h('label', { class: 'form-label' }, t('edit.childName')), name]) : null,
        h('label', { class: 'form-label' }, t(isJson ? 'edit.childRawJson' : 'edit.childRawXml')), raw,
      ]),
      onOk: async () => this.app.applyChanges(await api.AppendChild(node.info.start, node.info.end, node.info.index, name.value, raw.value)),
    });
  }

  async remove(node) {
    const ok = await confirmDialog(t('edit.deleteTitle', { name: this.name(node) }), t('edit.deleteText'), t('actions.delete'));
    if (!ok) return;
    const p = node.parent ? node.parent.info : this.app.doc.root;
    try {
      this.app.applyChanges(await api.DeleteNode(node.info.start, node.info.end, node.info.index, p.start, p.end));
    } catch (e) {
      toast(errorText(e), 'danger');
    }
  }
}
