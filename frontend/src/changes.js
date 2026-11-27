// "Changes" pane: pending modifications.
import { api, errorText } from './api.js';
import { t } from './i18n.js';
import { h, icon, formatNumber, toast } from './util.js';

const OP_ICONS = { setValue: 'input-cursor-text', rename: 'fonts', delete: 'trash3', editRaw: 'code-square', appendChild: 'plus-square' };

export class ChangesPane {
  constructor(pane, app) {
    this.pane = pane;
    this.app = app;
    this.render();
  }

  render() {
    const changes = this.app.changes;
    const head = h('div', { class: 'd-flex align-items-center gap-2 mb-3 flex-wrap' }, [
      h('h6', { class: 'mb-0' }, t('changes.title')),
      h('div', { class: 'ms-auto d-flex gap-2' }, [
        h('button', { class: 'btn btn-sm btn-outline-danger', disabled: !changes.length, onclick: async () => this.app.setChanges(await api.RevertAll()) }, [icon('arrow-counterclockwise', 'me-1'), t('changes.revertAll')]),
        h('button', { class: 'btn btn-sm btn-outline-primary', disabled: !changes.length, onclick: () => this.app.saveAs() }, [icon('save2', 'me-1'), t('changes.saveAs')]),
        h('button', { class: 'btn btn-sm btn-primary', disabled: !changes.length, onclick: () => this.app.save() }, [icon('save', 'me-1'), t('changes.save')]),
      ]),
    ]);
    if (!changes.length) {
      this.pane.replaceChildren(head, h('div', { class: 'empty-state text-body-secondary' }, [icon('check2-circle', 'fs-1 d-block mb-2 opacity-50'), t('changes.empty')]));
      return;
    }
    const list = h('div', { class: 'list-group shadow-sm' }, changes.map((c) => {
      const item = h('div', { class: 'list-group-item d-flex align-items-center gap-3' }, [
        h('span', { class: 'badge text-bg-light border' }, `#${c.id}`),
        icon(OP_ICONS[c.op] || 'pencil', c.op === 'delete' ? 'text-danger' : 'text-primary'),
        h('div', { class: 'flex-grow-1' }, [
          h('div', {}, t(`changes.op.${c.op}`, { target: c.target || '—' })),
          h('div', { class: 'small text-body-secondary font-monospace' }, t('changes.at', { offset: formatNumber(c.start) })),
        ]),
        h('button', { class: 'btn btn-sm btn-outline-secondary', title: t('changes.revert'), onclick: async () => this.app.setChanges(await api.RevertChange(c.id)) }, [icon('arrow-counterclockwise', 'me-1'), t('changes.revert')]),
      ]);
      item.addEventListener('dblclick', () => {
        api.LocateNode(c.start, c.end).then((chain) => this.app.tree.reveal(chain)).catch((e) => toast(errorText(e), 'danger'));
      });
      return item;
    }));
    this.pane.replaceChildren(head, h('div', { class: 'alert alert-info small py-2 d-flex gap-2' }, [icon('info-circle'), t('changes.note')]), list);
  }
}
