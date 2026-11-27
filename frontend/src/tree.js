// Lazy, paged tree explorer. Only loaded pages exist in the DOM; children are
// fetched from the backend when a node is expanded.
import { api, errorText } from './api.js';
import { t } from './i18n.js';
import { h, icon, KIND_ICONS, KIND_CLASS, nodeLabel, attrSummary, formatBytes, formatNumber, spanKey, toast } from './util.js';

export const PAGE = 200;

export class Tree {
  constructor(container, { onSelect }) {
    this.el = container;
    this.onSelect = onSelect;
    this.root = null;
    this.selected = null;
    this.doc = null;
    this.nodes = new Map();
    this.dirty = new Set();
    this.el.addEventListener('keydown', (e) => this.onKey(e));
  }

  clear() {
    this.el.replaceChildren();
    this.root = null;
    this.selected = null;
    this.nodes.clear();
  }

  async setDocument(doc) {
    this.clear();
    this.doc = doc;
    const ul = h('ul', { class: 'tree list-unstyled mb-0', role: 'tree' });
    this.el.append(ul);
    this.root = this.makeNode(doc.root, null);
    ul.append(this.root.li);
    await this.expand(this.root);
    this.select(this.root);
    // a single top-level value is expanded too, for convenience
    if (this.root.children.length === 1 && this.root.children[0].info.hasChildren) {
      await this.expand(this.root.children[0]);
    }
  }

  makeNode(info, parent) {
    const node = { info, parent, children: [], expanded: false, loaded: false, first: 0, next: 0, hasMore: false, total: -1 };
    const toggle = h('span', { class: 'tree-toggle' }, info.hasChildren ? icon('chevron-right') : null);
    const label = h('span', { class: 'tree-label' }, nodeLabel(info, this.doc && this.doc.name, !!parent && parent.info.kind === 'document'));
    const parts = [toggle, icon(KIND_ICONS[info.kind] || 'dot', `tree-icon ${KIND_CLASS[info.kind] || ''}`), label];
    if (info.kind === 'element') {
      const s = attrSummary(info);
      if (s) parts.push(h('span', { class: 'tree-attrs' }, s));
    }
    if (info.scalar && info.preview !== '') {
      parts.push(h('span', { class: `tree-preview tk-${info.kind === 'string' ? 'str' : info.kind === 'number' ? 'num' : info.kind === 'element' ? 'text' : 'bool'}` }, info.preview));
    } else if (!info.scalar) {
      const size = info.kind === 'document' ? this.doc.size : info.end - info.start;
      parts.push(h('span', { class: 'tree-size' }, formatBytes(size)));
    }
    const row = h('div', { class: 'tree-row', tabindex: '-1', role: 'treeitem' }, parts);
    const ul = h('ul', { class: 'list-unstyled tree-children', role: 'group', hidden: true });
    const li = h('li', {}, [row, ul]);
    Object.assign(node, { li, row, ul, toggle });
    row.addEventListener('click', (e) => {
      if (e.target.closest('.tree-toggle')) this.toggle(node);
      else this.select(node);
    });
    row.addEventListener('dblclick', () => this.toggle(node));
    this.nodes.set(spanKey(info), node);
    if (this.dirty.has(spanKey(info))) row.classList.add('dirty');
    return node;
  }

  setChevron(node, state) {
    if (!node.info.hasChildren) return;
    node.toggle.replaceChildren(state === 'loading'
      ? h('span', { class: 'spinner-border spinner-border-sm', role: 'status' })
      : icon(state === 'open' ? 'chevron-down' : 'chevron-right'));
  }

  async toggle(node) {
    if (node.expanded) this.collapse(node);
    else await this.expand(node);
  }

  collapse(node) {
    node.expanded = false;
    node.ul.hidden = true;
    this.setChevron(node, 'closed');
  }

  async expand(node) {
    if (!node.info.hasChildren) return;
    if (!node.loaded) {
      const ok = await this.loadPage(node, 0, false);
      if (!ok) return;
    }
    node.expanded = true;
    node.ul.hidden = false;
    this.setChevron(node, 'open');
  }

  forget(node) {
    for (const c of node.children) {
      this.forget(c);
      this.nodes.delete(spanKey(c.info));
    }
  }

  /** Load a page of children. append=false replaces the visible window. */
  async loadPage(node, offset, append = true) {
    this.setChevron(node, 'loading');
    let page;
    try {
      page = await api.Children(node.info.start, node.info.end, offset, PAGE);
    } catch (e) {
      toast(errorText(e), 'danger');
      this.setChevron(node, node.expanded ? 'open' : 'closed');
      return false;
    }
    node.ul.querySelectorAll(':scope > .tree-more').forEach((m) => m.remove());
    if (!append) {
      this.forget(node);
      node.children = [];
      node.ul.replaceChildren();
      node.first = offset;
      if (offset > 0) {
        node.ul.append(this.moreRow(t('tree.loadEarlier'), 'arrow-up', () => this.loadPage(node, Math.max(0, offset - PAGE), false)));
      }
    }
    for (const it of page.items) {
      const c = this.makeNode(it, node);
      node.children.push(c);
      node.ul.append(c.li);
    }
    if (!page.items.length && offset === 0) {
      node.ul.append(h('li', { class: 'tree-empty' }, t('tree.empty')));
    }
    node.loaded = true;
    node.next = offset + page.items.length;
    node.hasMore = page.hasMore;
    node.total = page.total;
    if (page.hasMore) {
      const label = page.total >= 0
        ? t('tree.loadMoreOf', { count: PAGE, remaining: formatNumber(page.total - node.next) })
        : t('tree.loadMore', { count: PAGE });
      node.ul.append(this.moreRow(label, 'three-dots', () => this.loadPage(node, node.next, true)));
    }
    this.setChevron(node, node.expanded || !append ? 'open' : 'closed');
    return true;
  }

  moreRow(text, ic, fn) {
    const row = h('div', { class: 'tree-row tree-more-row', tabindex: '-1' }, [h('span', { class: 'tree-toggle' }), icon(ic, 'tree-icon text-secondary'), h('span', { class: 'text-primary' }, text)]);
    row.addEventListener('click', (e) => { e.stopPropagation(); row.classList.add('disabled'); fn(); });
    return h('li', { class: 'tree-more' }, row);
  }

  select(node, scroll = false) {
    if (this.selected) this.selected.row.classList.remove('active');
    this.selected = node;
    node.row.classList.add('active');
    node.row.focus({ preventScroll: !scroll });
    if (scroll) node.row.scrollIntoView({ block: 'center' });
    this.onSelect(node);
  }

  label(node) {
    return nodeLabel(node.info, this.doc && this.doc.name, !!node.parent && node.parent.info.kind === 'document');
  }

  ancestors(node) {
    const out = [];
    for (let n = node; n; n = n.parent) out.unshift(n);
    return out;
  }

  /** Reveal a chain of NodeInfo (top level → target) returned by Locate. */
  async reveal(chain) {
    if (!this.root || !chain || !chain.length) return null;
    let cur = this.root;
    await this.expand(cur);
    for (let i = 0; i < chain.length; i++) {
      const info = chain[i];
      const find = () => cur.children.find((c) => c.info.start === info.start && c.info.end === info.end);
      let child = find();
      if (!child) {
        const offset = Math.floor(info.index / PAGE) * PAGE;
        if (!(await this.loadPage(cur, offset, false))) break;
        cur.expanded = true;
        cur.ul.hidden = false;
        this.setChevron(cur, 'open');
        child = find();
      }
      if (!child) break;
      if (i < chain.length - 1) await this.expand(child);
      cur = child;
    }
    this.select(cur, true);
    return cur;
  }

  /** Reveal a direct child of node by its info. */
  async revealChild(node, info) {
    const chain = this.ancestors(node).slice(1).map((n) => n.info);
    chain.push(info);
    return this.reveal(chain);
  }

  collapseAll() {
    if (!this.root) return;
    const walk = (n) => { n.children.forEach(walk); if (n !== this.root) this.collapse(n); };
    walk(this.root);
    this.select(this.root, true);
  }

  setDirty(changes) {
    this.dirty = new Set(changes.map((c) => `${c.start}:${c.end}`));
    for (const [k, n] of this.nodes) n.row.classList.toggle('dirty', this.dirty.has(k));
  }

  visibleRows() {
    return [...this.el.querySelectorAll('.tree-row')].filter((r) => r.offsetParent !== null);
  }

  nodeOfRow(row) {
    for (const n of this.nodes.values()) if (n.row === row) return n;
    return null;
  }

  onKey(e) {
    if (!this.selected) return;
    const n = this.selected;
    const move = (d) => {
      const rows = this.visibleRows();
      const i = rows.indexOf(document.activeElement && document.activeElement.classList.contains('tree-row') ? document.activeElement : n.row);
      const r = rows[i + d];
      if (!r) return;
      if (r.classList.contains('tree-more-row')) { r.focus(); return; }
      const nn = this.nodeOfRow(r);
      if (nn) this.select(nn, false), r.scrollIntoView({ block: 'nearest' });
    };
    switch (e.key) {
      case 'ArrowDown': e.preventDefault(); move(1); break;
      case 'ArrowUp': e.preventDefault(); move(-1); break;
      case 'ArrowRight':
        e.preventDefault();
        if (n.info.hasChildren && !n.expanded) this.expand(n);
        else if (n.children[0]) this.select(n.children[0]);
        break;
      case 'ArrowLeft':
        e.preventDefault();
        if (n.expanded) this.collapse(n);
        else if (n.parent) this.select(n.parent);
        break;
      case 'Enter':
        if (document.activeElement && document.activeElement.classList.contains('tree-more-row')) document.activeElement.click();
        else this.toggle(n);
        break;
      default:
    }
  }
}
