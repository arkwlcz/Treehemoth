// "Search" pane: full-text search over the raw file.
import { api, errorText, isCancelled } from './api.js';
import { t } from './i18n.js';
import { h, icon, formatNumber, toast } from './util.js';

export class SearchPane {
  constructor(pane, app) {
    this.pane = pane;
    this.app = app;
    this.last = null;
    this.render();
  }

  render() {
    const q = h('input', { class: 'form-control', type: 'search', placeholder: t('search.placeholder'), id: 'searchInput' });
    const chk = (id, key) => h('div', { class: 'form-check form-check-inline mb-0' }, [
      h('input', { class: 'form-check-input', type: 'checkbox', id }),
      h('label', { class: 'form-check-label small', for: id }, t(key)),
    ]);
    const limit = h('select', { class: 'form-select form-select-sm w-auto' }, [100, 1000, 10000, 100000].map((n) => h('option', { value: n }, formatNumber(n))));
    limit.value = '1000';
    const run = h('button', { class: 'btn btn-primary', type: 'submit' }, [icon('search', 'me-1'), t('search.run')]);
    this.results = h('div', { class: 'mt-3' }, h('p', { class: 'text-body-secondary small' }, t('search.hint')));
    const form = h('form', { class: 'card shadow-sm' }, h('div', { class: 'card-body' }, [
      h('div', { class: 'input-group mb-2' }, [h('span', { class: 'input-group-text' }, icon('search')), q, run]),
      h('div', { class: 'd-flex flex-wrap align-items-center gap-2' }, [
        chk('sCase', 'search.caseSensitive'), chk('sWord', 'search.wholeWord'), chk('sRegex', 'search.regex'),
        h('div', { class: 'ms-auto d-flex align-items-center gap-2' }, [h('label', { class: 'small text-body-secondary' }, t('search.limit')), limit]),
      ]),
    ]));
    form.addEventListener('submit', (e) => { e.preventDefault(); this.run(); });
    this.input = q;
    this.limit = limit;
    this.pane.replaceChildren(form, this.results);
    if (this.last) this.showResults(this.last);
  }

  focus(text) {
    if (text) this.input.value = text;
    this.input.focus();
    this.input.select();
  }

  async run() {
    const opt = {
      text: this.input.value,
      caseSensitive: this.pane.querySelector('#sCase').checked,
      wholeWord: this.pane.querySelector('#sWord').checked,
      regex: this.pane.querySelector('#sRegex').checked,
      limit: Number(this.limit.value),
      from: 0,
      to: 0,
    };
    this.results.replaceChildren(h('div', { class: 'text-body-secondary small' }, [h('span', { class: 'spinner-border spinner-border-sm me-2' }), t('status.op.search')]));
    try {
      const r = await this.app.busy('search', api.Search(opt));
      this.last = r;
      this.showResults(r);
    } catch (e) {
      this.results.replaceChildren(h('div', { class: isCancelled(e) ? 'alert alert-secondary' : 'alert alert-danger' }, errorText(e)));
    }
  }

  showResults(r) {
    const hits = r.hits || [];
    const head = h('div', { class: 'd-flex align-items-center gap-2 mb-2 small' }, [
      h('span', { class: 'fw-semibold' }, t('search.results', { count: formatNumber(hits.length), ms: formatNumber(r.millis) })),
      r.truncated ? h('span', { class: 'badge text-bg-warning' }, t('search.truncated')) : null,
    ]);
    if (!hits.length) {
      this.results.replaceChildren(head, h('p', { class: 'text-body-secondary' }, t('search.none')));
      return;
    }
    const list = h('div', { class: 'list-group shadow-sm search-results' });
    const MAXR = 2000;
    hits.slice(0, MAXR).forEach((hit) => {
      const item = h('button', { type: 'button', class: 'list-group-item list-group-item-action py-2' }, [
        h('div', { class: 'd-flex justify-content-between small text-body-secondary mb-1' }, [
          h('span', {}, t('search.line', { line: formatNumber(hit.line) })),
          h('span', { class: 'font-monospace' }, `@${formatNumber(hit.offset)}`),
        ]),
        h('div', { class: 'font-monospace small snippet' }, [hit.before, h('mark', {}, hit.match), hit.after]),
      ]);
      item.addEventListener('click', async () => {
        list.querySelectorAll('.active').forEach((a) => a.classList.remove('active'));
        item.classList.add('active');
        try {
          const chain = await api.Locate(hit.offset);
          await this.app.tree.reveal(chain);
        } catch (e) { toast(errorText(e), 'danger'); }
      });
      list.append(item);
    });
    this.results.replaceChildren(head, list);
  }
}
