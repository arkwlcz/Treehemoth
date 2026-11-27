import 'bootstrap/dist/css/bootstrap.min.css';
import 'bootstrap-icons/font/bootstrap-icons.css';
import './style.css';
import { Tab } from 'bootstrap';

import { EventsOn, OnFileDrop, BrowserOpenURL } from '../wailsjs/runtime/runtime';
import { api, errorText, isCancelled } from './api.js';
import { t, apply, setLang, lang, onLangChange, LANGUAGES, nativeStrings } from './i18n.js';
import { h, icon, formatBytes, formatNumber, toast, madeWith, AUTHOR, AUTHOR_URL } from './util.js';
import { Tree } from './tree.js';
import { Details } from './details.js';
import { SearchPane } from './search.js';
import { QueryPane } from './query.js';
import { ChangesPane } from './changes.js';
import { confirmDialog, openModal } from './modal.js';
import { ToolsWindow } from './tools.js';

const $ = (id) => document.getElementById(id);

class App {
  constructor() {
    this.doc = null;
    this.changes = [];
    this.busyCount = 0;
    this.tree = new Tree($('tree'), { onSelect: (n) => this.details.show(n) });
    this.details = new Details($('paneNode'), this);
    this.search = new SearchPane($('paneSearch'), this);
    this.query = new QueryPane($('paneQuery'), this);
    this.changesPane = new ChangesPane($('paneChanges'), this);
    this.tools = new ToolsWindow(this);
    this.initChrome();
  }

  // ---------- chrome: navbar, theme, language, splitter, shortcuts

  initChrome() {
    apply();
    this.initTheme();
    this.initLang();
    this.initSplitter();
    $('btnOpen').addEventListener('click', () => this.openDialog());
    $('btnOpenWelcome').addEventListener('click', () => this.openDialog());
    $('btnPaste').addEventListener('click', () => this.openClipboard());
    $('btnPasteWelcome').addEventListener('click', () => this.openClipboard());
    $('btnAbout').addEventListener('click', () => this.about());
    $('authorLink').addEventListener('click', (e) => { e.preventDefault(); this.openUrl(AUTHOR_URL); });
    this.renderAuthor();
    document.querySelectorAll('[data-tool]').forEach((b) => b.addEventListener('click', () => this.tools.open(b.dataset.tool)));
    $('btnSave').addEventListener('click', () => this.save());
    $('btnSaveAs').addEventListener('click', () => this.saveAs());
    $('btnClose').addEventListener('click', () => this.closeDoc());
    $('btnCollapse').addEventListener('click', () => this.tree.collapseAll());
    $('btnCancel').addEventListener('click', () => api.Cancel());
    $('btnClearRecent').addEventListener('click', () => { this.saveRecent([]); this.renderRecent(); });
    $('brand').addEventListener('click', (e) => e.preventDefault());
    // Open / Save / clipboard / tools shortcuts are accelerators of the native menu.
    document.addEventListener('keydown', (e) => {
      const mod = e.metaKey || e.ctrlKey;
      if (!mod) return;
      const k = e.key.toLowerCase();
      if (k === 'f' && this.doc) { e.preventDefault(); Tab.getOrCreateInstance($('tabSearch')).show(); this.search.focus(); }
    });
    EventsOn('progress', (p) => this.onProgress(p));
    EventsOn('menu', (id) => this.onMenu(id));
    try {
      OnFileDrop((x, y, paths) => {
        $('dropOverlay').classList.add('d-none');
        if (paths && paths.length) this.open(paths[0]);
      }, false);
    } catch { /* older runtime */ }
    ['dragenter', 'dragover'].forEach((ev) => document.addEventListener(ev, (e) => { e.preventDefault(); $('dropOverlay').classList.remove('d-none'); }));
    ['dragleave', 'drop'].forEach((ev) => document.addEventListener(ev, (e) => {
      if (ev === 'drop' || e.relatedTarget === null) $('dropOverlay').classList.add('d-none');
    }));
    this.renderRecent();
    api.Formats().then((fs) => { $('formatList').textContent = fs.map((f) => f.name).join(', '); });
    api.Version().then((v) => { $('statusVersion').textContent = `v${v}`; });
    api.GetStartupFile().then((p) => { if (p) this.open(p); });
  }

  initTheme() {
    const saved = localStorage.getItem('tmh.theme')
      || (window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
    const setTheme = (th) => {
      document.documentElement.setAttribute('data-bs-theme', th);
      localStorage.setItem('tmh.theme', th);
      $('btnTheme').replaceChildren(icon(th === 'dark' ? 'sun' : 'moon-stars'));
    };
    setTheme(saved);
    $('btnTheme').addEventListener('click', () => setTheme(document.documentElement.getAttribute('data-bs-theme') === 'dark' ? 'light' : 'dark'));
  }

  initLang() {
    const menu = $('langMenu');
    const render = () => {
      $('langLabel').textContent = lang().toUpperCase();
      menu.replaceChildren(...LANGUAGES.map((l) => h('li', {}, h('button', {
        class: `dropdown-item d-flex align-items-center ${l.code === lang() ? 'active' : ''}`,
        onclick: () => setLang(l.code),
      }, [l.label, l.code === lang() ? icon('check2', 'ms-auto') : null]))));
    };
    render();
    api.SetUIStrings(nativeStrings());
    onLangChange(() => {
      render();
      api.SetUIStrings(nativeStrings());
      this.renderRecent();
      this.search.render();
      this.query.render();
      this.changesPane.render();
      this.details.refresh();
      this.updateFileChip();
      this.renderAuthor();
    });
  }

  initSplitter() {
    const sb = $('sidebar');
    const w = Number(localStorage.getItem('tmh.sidebar')) || 380;
    sb.style.width = `${w}px`;
    const sp = $('splitter');
    sp.addEventListener('mousedown', (e) => {
      e.preventDefault();
      const startX = e.clientX;
      const startW = sb.offsetWidth;
      document.body.classList.add('resizing');
      const move = (ev) => { sb.style.width = `${Math.min(Math.max(220, startW + ev.clientX - startX), window.innerWidth - 420)}px`; };
      const up = () => {
        document.body.classList.remove('resizing');
        localStorage.setItem('tmh.sidebar', String(sb.offsetWidth));
        window.removeEventListener('mousemove', move);
        window.removeEventListener('mouseup', up);
      };
      window.addEventListener('mousemove', move);
      window.addEventListener('mouseup', up);
    });
  }

  onMenu(id) {
    if (id.startsWith('tool:')) { this.tools.open(id.slice(5)); return; }
    const actions = {
      open: () => this.openDialog(),
      openClipboard: () => this.openClipboard(),
      save: () => this.doc && this.save(),
      saveAs: () => this.doc && this.saveAs(),
      close: () => this.doc && this.closeDoc(),
      about: () => this.about(),
    };
    if (actions[id]) actions[id]();
  }

  openUrl(url) {
    try { BrowserOpenURL(url); } catch { window.open(url, '_blank'); }
  }

  renderAuthor() {
    $('authorLink').replaceChildren(...madeWith());
    $('authorLink').title = AUTHOR_URL;
  }

  async about() {
    const v = await api.Version();
    const link = h('a', { href: AUTHOR_URL, onclick: (e) => { e.preventDefault(); this.openUrl(AUTHOR_URL); } }, AUTHOR);
    const gh = h('a', { href: AUTHOR_URL, onclick: (e) => { e.preventDefault(); this.openUrl(AUTHOR_URL); } }, AUTHOR_URL.replace('https://', ''));
    openModal({
      title: t('about.title'),
      noCancel: true,
      okText: t('about.close'),
      body: h('div', { class: 'd-flex gap-3 align-items-start' }, [
        h('span', { class: 'welcome-mark flex-shrink-0' }, icon('tree-fill')),
        h('div', {}, [
          h('h5', { class: 'mb-1' }, t('app.fullName')),
          h('div', { class: 'text-body-secondary mb-2' }, t('about.version', { version: v })),
          h('p', { class: 'mb-3' }, t('about.text')),
          h('div', { class: 'about-author' }, madeWith(link)),
          h('div', { class: 'small mt-1' }, [icon('github', 'me-1'), gh]),
        ]),
      ]),
      onOk: () => true,
    });
  }

  // ---------- busy / progress

  async busy(op, promise) {
    this.busyCount++;
    $('busyBox').classList.remove('d-none');
    $('busyText').textContent = t(`status.op.${op}`);
    const bar = $('busyBar');
    bar.style.width = '100%';
    bar.classList.add('progress-bar-animated', 'progress-bar-striped');
    try {
      return await promise;
    } finally {
      this.busyCount--;
      if (this.busyCount <= 0) {
        this.busyCount = 0;
        $('busyBox').classList.add('d-none');
      }
    }
  }

  onProgress(p) {
    if (!this.busyCount) return;
    const bar = $('busyBar');
    bar.classList.remove('progress-bar-animated', 'progress-bar-striped');
    bar.style.width = `${Math.max(2, Math.min(100, p.value * 100)).toFixed(1)}%`;
  }

  status(text) {
    $('statusText').textContent = text;
  }

  // ---------- recent files

  recent() {
    try { return JSON.parse(localStorage.getItem('tmh.recent') || '[]'); } catch { return []; }
  }

  saveRecent(list) {
    localStorage.setItem('tmh.recent', JSON.stringify(list.slice(0, 10)));
  }

  pushRecent(doc) {
    const list = this.recent().filter((r) => r.path !== doc.path);
    list.unshift({ path: doc.path, name: doc.name, size: doc.size, format: doc.formatName });
    this.saveRecent(list);
  }

  renderRecent() {
    const list = this.recent();
    const el = $('recentList');
    $('btnClearRecent').classList.toggle('d-none', !list.length);
    if (!list.length) {
      el.replaceChildren(h('div', { class: 'text-body-secondary small' }, t('welcome.noRecent')));
      return;
    }
    el.replaceChildren(...list.map((r) => {
      const b = h('button', { type: 'button', class: 'list-group-item list-group-item-action d-flex align-items-center gap-2' }, [
        icon('file-earmark-code', 'text-primary'),
        h('div', { class: 'text-truncate' }, [h('div', { class: 'fw-semibold' }, r.name), h('div', { class: 'small text-body-secondary text-truncate' }, r.path)]),
        h('span', { class: 'ms-auto badge text-bg-light border' }, r.format),
        h('span', { class: 'small text-body-secondary text-nowrap' }, formatBytes(r.size)),
      ]);
      b.addEventListener('click', () => this.open(r.path));
      return b;
    }));
  }

  // ---------- document

  async confirmDiscard() {
    if (!this.changes.length) return true;
    return confirmDialog(t('dialog.unsaved.title'), t('dialog.unsaved.openOther'), t('actions.apply'), 'warning');
  }

  async openDialog() {
    try {
      const p = await api.OpenFileDialog();
      if (p) await this.open(p);
    } catch (e) { toast(errorText(e), 'danger'); }
  }

  async openClipboard() {
    if (!(await this.confirmDiscard())) return;
    const t0 = performance.now();
    try {
      const doc = await api.OpenClipboard(t('clipboard.docName'));
      await this.loaded(doc);
      this.status(t('status.opened', { name: doc.name, ms: formatNumber(Math.round(performance.now() - t0)) }));
    } catch (e) {
      toast(errorText(e), 'danger', 6000);
    }
  }

  async open(path) {
    if (!(await this.confirmDiscard())) return;
    const name = path.split(/[\\/]/).pop();
    this.status(t('status.opening', { name }));
    const t0 = performance.now();
    try {
      const doc = await api.Open(path, '');
      await this.loaded(doc);
      this.pushRecent(doc);
      this.status(t('status.opened', { name: doc.name, ms: formatNumber(Math.round(performance.now() - t0)) }));
    } catch (e) {
      this.status(t('status.ready'));
      toast(errorText(e), 'danger', 8000);
    }
  }

  async loaded(doc) {
    this.doc = doc;
    this.changes = [];
    $('welcome').classList.add('d-none');
    $('btnSaveAs').disabled = false;
    $('btnClose').disabled = false;
    this.updateFileChip();
    this.updateChangeUi();
    this.query.reset();
    this.search.last = null;
    this.search.render();
    Tab.getOrCreateInstance($('tabNode')).show();
    await this.tree.setDocument(doc);
    $('tree').focus();
  }

  updateFileChip() {
    const d = this.doc;
    $('fileChip').classList.toggle('d-none', !d);
    if (!d) return;
    $('fileFormat').textContent = d.formatName;
    $('fileName').replaceChildren(d.temporary ? icon('clipboard', 'me-1') : '', d.name);
    $('fileName').title = d.temporary ? t('clipboard.chip') : d.path;
    $('fileSize').textContent = d.temporary ? `${formatBytes(d.size)} · ${t('clipboard.chip')}` : formatBytes(d.size);
  }

  async closeDoc() {
    if (!(await this.confirmDiscard())) return;
    await api.Close();
    this.doc = null;
    this.changes = [];
    this.tree.clear();
    this.details.renderEmpty();
    this.query.reset();
    this.updateFileChip();
    this.updateChangeUi();
    $('btnSaveAs').disabled = true;
    $('btnClose').disabled = true;
    $('welcome').classList.remove('d-none');
    this.renderRecent();
    this.status(t('status.ready'));
  }

  // ---------- changes

  applyChanges(changes) {
    this.setChanges(changes);
    toast(t('actions.queued'), 'success', 2500);
    return true;
  }

  setChanges(changes) {
    this.changes = changes || [];
    this.updateChangeUi();
    this.tree.setDirty(this.changes);
    this.changesPane.render();
    this.details.refresh();
  }

  updateChangeUi() {
    const n = this.changes.length;
    $('btnSave').disabled = !this.doc || (!n && !this.doc.temporary);
    for (const id of ['saveBadge', 'changesBadge']) {
      $(id).textContent = String(n);
      $(id).classList.toggle('d-none', !n);
    }
    this.changesPane.render();
  }

  async save() {
    if (!this.changes.length && !(this.doc && this.doc.temporary)) return;
    try {
      const doc = await this.busy('save', api.Save());
      if (!doc) return;
      await this.loaded(doc);
      this.pushRecent(doc);
      toast(t('changes.saved'), 'success');
    } catch (e) { if (!isCancelled(e)) toast(errorText(e), 'danger', 8000); }
  }

  async saveAs() {
    try {
      const doc = await this.busy('save', api.SaveAs());
      if (!doc) return;
      await this.loaded(doc);
      this.pushRecent(doc);
      toast(t('changes.saved'), 'success');
    } catch (e) { if (!isCancelled(e)) toast(errorText(e), 'danger', 8000); }
  }

  // ---------- query builder integration

  async buildQueryFrom(node, switchTab = true) {
    if (!node) return;
    try {
      const segs = node.segments || await api.NodePath(node.info.start, node.info.end);
      node.segments = segs;
      this.query.setFromSegments(segs);
      if (switchTab) Tab.getOrCreateInstance($('tabQuery')).show();
    } catch (e) { toast(errorText(e), 'danger'); }
  }
}

window.addEventListener('DOMContentLoaded', () => {
  window.treehemoth = new App();
});
