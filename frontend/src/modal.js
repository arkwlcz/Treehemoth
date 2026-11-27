import { Modal } from 'bootstrap';
import { h, icon } from './util.js';
import { t } from './i18n.js';
import { errorText } from './api.js';

/**
 * Generic modal dialog.
 * opts: {title, body: Node, okText, okVariant, okIcon, size, onOk: async () => bool|void}
 * onOk may throw — the error is shown inside the dialog.
 */
export function openModal(opts) {
  const el = document.getElementById('appModal');
  const dlg = el.querySelector('.modal-dialog');
  dlg.className = `modal-dialog modal-dialog-centered modal-dialog-scrollable ${opts.size ? `modal-${opts.size}` : ''}`;
  el.querySelector('.modal-title').textContent = opts.title;
  const body = el.querySelector('.modal-body');
  body.replaceChildren();
  const alert = h('div', { class: 'alert alert-danger py-2 small d-none mb-3' });
  body.append(alert, opts.body);
  const footer = el.querySelector('.modal-footer');
  footer.replaceChildren();
  const modal = Modal.getOrCreateInstance(el);
  const cancel = h('button', { type: 'button', class: 'btn btn-outline-secondary', 'data-bs-dismiss': 'modal' }, t('actions.cancel'));
  const ok = h('button', { type: 'button', class: `btn btn-${opts.okVariant || 'primary'}` }, [
    opts.okIcon ? icon(opts.okIcon, 'me-1') : null, opts.okText || t('actions.apply'),
  ]);
  const run = async () => {
    alert.classList.add('d-none');
    ok.disabled = true;
    try {
      const r = await opts.onOk();
      if (r !== false) modal.hide();
    } catch (e) {
      alert.textContent = errorText(e);
      alert.classList.remove('d-none');
    } finally {
      ok.disabled = false;
    }
  };
  ok.addEventListener('click', run);
  if (opts.noCancel) footer.append(ok);
  else footer.append(cancel, ok);
  el.addEventListener('shown.bs.modal', () => {
    const f = body.querySelector('input:not([type=checkbox]),textarea,select');
    if (f) f.focus();
  }, { once: true });
  body.onkeydown = (ev) => {
    if (ev.key === 'Enter' && (ev.target.tagName === 'INPUT' || ((ev.metaKey || ev.ctrlKey) && ev.target.tagName === 'TEXTAREA'))) {
      ev.preventDefault();
      run();
    }
  };
  modal.show();
  return modal;
}

export function confirmDialog(title, text, okText, okVariant = 'danger') {
  return new Promise((resolve) => {
    let done = false;
    openModal({
      title,
      body: h('p', { class: 'mb-0', text }),
      okText,
      okVariant,
      onOk: () => { done = true; resolve(true); },
    });
    document.getElementById('appModal').addEventListener('hidden.bs.modal', () => { if (!done) resolve(false); }, { once: true });
  });
}
