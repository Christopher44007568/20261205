// Debugger panel rendered inside a closed shadow root on a top-layer host.
// The panel never writes into page elements (except user-confirmed z-index
// edits through the controller), and its own node is marked owned so the
// collector excludes it.

import { PANEL_STYLES, panelSkeleton } from './panel-template.js';
import { isStackingContext, stackingReasons } from './stackutil.js';
import { markOwned } from './collector.js';

export class DebuggerPanel extends EventTarget {
  constructor({ analyzer, drafts, serverVersion }) {
    super();
    this.analyzer = analyzer;
    this.drafts = drafts;
    this.serverVersion = serverVersion || 'unknown';
    this.selectedId = null;
    this.hideHidden = false;
    this.filterText = '';
    this.pickMode = false;
    this._build();
  }

  _build() {
    this.host = document.createElement('div');
    this.host.setAttribute('popover', 'manual');
    markOwned(this.host);
    const root = this.host.attachShadow({ mode: 'closed' });
    const style = document.createElement('style');
    style.textContent = PANEL_STYLES;
    const wrap = document.createElement('div');
    wrap.innerHTML = panelSkeleton();
    root.append(style, wrap);
    document.documentElement.appendChild(this.host);
    try {
      this.host.showPopover?.();
    } catch {
      this.host.style.zIndex = '2147483647';
    }
    this.$ = (sel) => root.querySelector(sel);
    this._bind();
    this.render();
  }

  _emit(type, detail) {
    this.dispatchEvent(new CustomEvent(type, { detail }));
  }

  _bind() {
    this.$('#closeBtn').addEventListener('click', () => this._emit('close'));
    this.$('#pickBtn').addEventListener('click', () => this.setPickMode(!this.pickMode));
    this.$('#hideHidden').addEventListener('change', (e) => {
      this.hideHidden = e.target.checked;
      this.render();
    });
    this.$('#filterInput').addEventListener('input', (e) => {
      this.filterText = e.target.value.trim();
      this.renderNodeList();
    });
    this.$('#remeasureBtn').addEventListener('click', () => this._emit('remeasure'));
  }

  setPickMode(on) {
    this.pickMode = on;
    this.$('#pickBtn').classList.toggle('active', on);
    this._emit('pickmode', { on });
  }

  select(id) {
    this.selectedId = id;
    if (this.pickMode) this.setPickMode(false);
    this.render();
    this._emit('select', { id });
  }

  render() {
    this.$('#serverInfo').textContent = `server: ${this.serverVersion} · 面板位于 top layer，不参与页面层叠`;
    this.$('#stats').textContent = JSON.stringify(this.analyzer.stats());
    this.renderNodeList();
    this.renderDetail();
    this.renderChain();
    this.renderOcclusion();
    this.renderDrafts();
  }

  renderNodeList() {
    const list = this.$('#nodeList');
    list.replaceChildren();
    for (const d of this.analyzer.descriptors) {
      if (this.hideHidden && d.hidden) continue;
      if (this.filterText && !d.label.includes(this.filterText)) continue;
      const li = document.createElement('li');
      li.className = 'node' +
        (d.id === this.selectedId ? ' selected' : '') +
        (d.hidden ? ' hidden-node' : '');
      const name = document.createElement('span');
      name.className = 'grow';
      name.textContent = d.label;
      li.append(name);
      if (isStackingContext(d)) li.append(this._badge('sc', 'SC'));
      if (d.clipsContent) li.append(this._badge('clip', '裁剪'));
      if (d.scrollable) li.append(this._badge('scroll', '滚动'));
      if (d.hidden) li.append(this._badge('hidden', '隐藏'));
      li.addEventListener('click', () => this.select(d.id));
      list.appendChild(li);
    }
  }

  _badge(cls, text) {
    const span = document.createElement('span');
    span.className = `badge ${cls}`;
    span.textContent = text;
    return span;
  }

  renderDetail() {
    const host = this.$('#detail');
    host.replaceChildren();
    const d = this.selectedId ? this.analyzer.get(this.selectedId) : null;
    if (!d) {
      host.innerHTML = '<span class="muted">未选择元素</span>';
      return;
    }
    const table = document.createElement('table');
    const rows = [
      ['对象', d.label],
      ['id', d.id],
      ['position', d.position],
      ['z-index', d.zIndex === null ? 'auto' : String(d.zIndex)],
      ['层叠上下文', isStackingContext(d) ? stackingReasons(d).join('；') : '否'],
      ['裁剪祖先', d.clipsContent ? '自身裁剪' : '沿祖先链见下'],
      ['滚动容器', d.scrollable ? '是' : '否'],
      ['可见性', d.hidden ? '隐藏（关系仍保留）' : '可见'],
      ['矩形', `${Math.round(d.rect.x)},${Math.round(d.y)} ${Math.round(d.rect.width)}×${Math.round(d.rect.height)}`],
    ];
    for (const [key, value] of rows) {
      const tr = document.createElement('tr');
      tr.innerHTML = `<td></td><td></td>`;
      tr.children[0].textContent = key;
      tr.children[1].textContent = value;
      table.appendChild(tr);
    }
    host.append(table, this._zIndexEditor(d));
  }

  _zIndexEditor(d) {
    const wrap = document.createElement('div');
    wrap.className = 'row';
    wrap.style.marginTop = '8px';
    const input = document.createElement('input');
    input.className = 'grow';
    input.type = 'number';
    input.placeholder = 'z-index';
    input.value = d.zIndex === null ? '' : String(d.zIndex);
    const apply = document.createElement('button');
    apply.textContent = '应用';
    apply.addEventListener('click', () => {
      this._emit('zindex', { id: d.id, value: input.value === '' ? null : Number(input.value) });
    });
    const cancel = document.createElement('button');
    cancel.textContent = '取消并暂存';
    cancel.className = 'danger';
    cancel.addEventListener('click', () => {
      this._emit('canceltask', {
        taskId: `zindex-${d.id}`,
        ownerId: d.id,
        ownerLabel: d.label,
        kind: 'z-index-change',
        payload: { requested: input.value === '' ? null : Number(input.value), current: d.zIndex },
      });
      input.value = d.zIndex === null ? '' : String(d.zIndex);
    });
    wrap.append(input, apply, cancel);
    return wrap;
  }

  renderChain() {
    const list = this.$('#chainList');
    list.replaceChildren();
    if (!this.selectedId) return;
    for (const item of this.analyzer.ancestorChain(this.selectedId)) {
      const li = document.createElement('li');
      const tags = [
        item.isStackingContext ? '[SC]' : '',
        item.clips ? '[裁剪]' : '',
        item.scrollable ? '[滚动]' : '',
      ].filter(Boolean).join(' ');
      li.textContent = `${item.label} · ${item.position} · z:${item.zIndex ?? 'auto'} ${tags}`;
      li.style.cursor = 'pointer';
      li.addEventListener('click', () => this.select(item.id));
      list.appendChild(li);
    }
  }

  renderOcclusion() {
    const list = this.$('#occludeList');
    list.replaceChildren();
    if (!this.selectedId) {
      list.innerHTML = '<li class="muted">选择元素后展示遮挡</li>';
      return;
    }
    const { covers, coveredBy } = this.analyzer.occlusionFor(this.selectedId, {
      includeHidden: !this.hideHidden,
    });
    const add = (pair, direction) => {
      const otherId = direction === 'upper' ? pair.upperId : pair.lowerId;
      const other = this.analyzer.get(otherId);
      const li = document.createElement('li');
      const hidden = pair.lowerHidden || pair.upperHidden;
      li.innerHTML = hidden ? '<span class="badge hidden">含隐藏</span> ' : '';
      const text = document.createElement('span');
      text.textContent = `${direction === 'upper' ? '被遮挡于' : '遮挡'} ${other?.label || otherId} · 覆盖 ${(pair.coveredRatio * 100).toFixed(0)}%`;
      li.append(text);
      li.style.cursor = 'pointer';
      li.addEventListener('click', () => this.select(otherId));
      list.appendChild(li);
    };
    if (!coveredBy.length && !covers.length) {
      list.innerHTML = '<li class="ok">无几何相交的遮挡关系</li>';
    }
    coveredBy.forEach((pair) => add(pair, 'upper'));
    covers.forEach((pair) => add(pair, 'lower'));
  }

  renderDrafts() {
    const list = this.$('#draftList');
    list.replaceChildren();
    const drafts = this.drafts.listAll();
    if (!drafts.length) {
      list.innerHTML = '<li class="muted">暂无取消的任务</li>';
      return;
    }
    for (const draft of drafts) {
      const li = document.createElement('li');
      li.className = 'draft';
      li.textContent = `[${draft.status}] 所属对象 ${draft.ownerLabel} · ${draft.kind} · 请求值 ${draft.payload.requested ?? 'auto'}`;
      li.title = `ownerId=${draft.ownerId} task=${draft.taskId} at=${draft.createdAt}`;
      const owner = this.analyzer.get(draft.ownerId);
      if (owner) {
        li.style.cursor = 'pointer';
        li.addEventListener('click', () => this.select(draft.ownerId));
      }
      list.appendChild(li);
    }
  }

  destroy() {
    try {
      this.host.hidePopover?.();
    } catch {
      /* fallback host was never in the top layer */
    }
    this.host.remove();
  }
}
