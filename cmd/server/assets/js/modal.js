// Modal stack + return-path controller.
//
// Every open / switch / close / cancel records the ACTUAL focus source at
// event time. Closing restores focus to the layer's stored opener; when that
// point was removed by content changes, the nearest legal ancestor is
// highlighted instead of scrolling to the top or focusing body.

import {
  createPathState,
  createRecord,
  appendRecord,
  moveCursor as modelMoveCursor,
  selectCursor as modelSelectCursor,
  setBrowseMode as modelSetBrowseMode,
  withResolution,
  buildPathTree,
} from './path-model.js';
import { buildEventPlan } from './animator-core.js';
import {
  captureFocusSource,
  describeElement,
  targetFromSource,
  resolveReturnTarget,
  restoreFocus,
} from './focus.js';
import { flashElement, showAncestorBadge } from './markers.js';

export const LAYER_DEFS = {
  project: {
    overlayId: 'modal-project',
    title: '项目详情 · 极光看板',
    defaultPage: 'overview',
    pages: { overview: '概览', members: '成员', settings: '设置' },
    initialFocus: '#tab-project-overview',
    defaultTrigger: '#trigger-open-project-alpha',
  },
  'member-edit': {
    overlayId: 'modal-member-edit',
    title: '编辑成员',
    defaultPage: 'edit',
    pages: { edit: '编辑' },
    initialFocus: '#member-name-input',
    defaultTrigger: '#edit-member-m-7',
  },
  'confirm-remove': {
    overlayId: 'modal-confirm-remove',
    title: '确认移除成员',
    defaultPage: 'confirm',
    pages: { confirm: '确认' },
    initialFocus: '#btn-confirm-cancel',
    defaultTrigger: '#btn-remove-member',
  },
  report: {
    overlayId: 'modal-report',
    title: '审计报告',
    defaultPage: 'report',
    pages: { report: '报告' },
    initialFocus: '#btn-report-close',
    defaultTrigger: '#btn-open-report',
  },
};

const PROJECT_META = {
  alpha: { name: '极光看板' },
  beta: { name: '北极星报表' },
  gamma: { name: '银河监控' },
};

function projectKeyFromTrigger(el) {
  const explicit = el?.dataset?.projectId || el?.dataset?.project;
  if (explicit) return explicit;
  const fromCard = el?.closest?.('[data-project]')?.dataset?.project;
  if (fromCard) return fromCard;
  const match = String(el?.id || '').match(/project-(alpha|beta|gamma)/);
  return match?.[1] ?? 'alpha';
}

export class ReturnPathController {
  constructor({ doc = globalThis.document, animator, notify = () => {}, onChange = () => {}, isFaultInjected = () => false } = {}) {
    this.doc = doc;
    this.animator = animator;
    this.notify = notify;
    this.onChange = onChange;
    this.isFaultInjected = isFaultInjected;
    this.state = createPathState();
    this.stack = [];
    this.rootOpener = null;
    this.contentVersion = 0;
    this.detachedNodes = new Map();
    this._bindFocusTracking();
    this._bindFocusTrap();
  }

  emitChange() {
    this.onChange();
  }

  _bindFocusTracking() {
    this.doc.addEventListener('focusin', (event) => {
      const el = event.target;
      for (const layer of this.stack) {
        if (layer.overlay.contains(el)) layer.lastFocus = describeElement(el);
      }
      const readout = this.doc.getElementById('focus-readout-label');
      if (readout) readout.textContent = describeElement(el).label;
    });
    this.doc.addEventListener('focusout', () => {
      const readout = this.doc.getElementById('focus-readout-label');
      if (readout && this.doc.activeElement === this.doc.body) readout.textContent = '页面主体';
    });
  }

  _bindFocusTrap() {
    this.doc.addEventListener('keydown', (event) => {
      if (event.key !== 'Tab' || this.stack.length === 0) return;
      const top = this.stack[this.stack.length - 1];
      const active = this.doc.activeElement;
      // Only trap while keyboard focus is inside the top dialog; focus in
      // the always-visible path dock remains freely usable.
      if (!top.overlay.contains(active)) return;
      const selector = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';
      const focusables = [...top.dialog.querySelectorAll(selector)]
        .filter((el) => el.getClientRects().length > 0);
      if (focusables.length === 0) return;
      const first = focusables[0];
      const last = focusables[focusables.length - 1];
      if (event.shiftKey && (active === first || !top.dialog.contains(active))) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && active === last) {
        event.preventDefault();
        first.focus();
      }
    });
  }

  getTree() {
    return buildPathTree(this.stack.map((layer) => ({
      id: layer.id,
      title: layer.def.title,
      depth: layer.depth,
      page: { id: layer.pageId, title: layer.pageTitle },
      opener: layer.opener,
      lastKind: layer.lastKind,
      lastSeq: layer.lastSeq,
      openerValidity: layer.openerValidity,
      openerAncestorLabel: layer.openerAncestorLabel,
    })));
  }

  historyMove(delta) {
    this.state = modelMoveCursor(this.state, delta);
    this.emitChange();
    return this.state.cursor;
  }

  historySelect(index) {
    this.state = modelSelectCursor(this.state, index);
    this.emitChange();
  }

  setBrowseMode(enabled) {
    this.state = modelSetBrowseMode(this.state, enabled);
    this.doc.body.dataset.historyBrowse = enabled ? 'on' : 'off';
    this.emitChange();
  }

  get browseMode() {
    return this.state.browseMode;
  }

  _nextBatchId(kind, layerId, seq) {
    return `batch-${seq}-${kind}-${layerId}`;
  }

  _runAnimation(record, { late = false } = {}) {
    const fault = this.isFaultInjected();
    if (fault) this.isFaultInjected?.consume?.();
    const plan = buildEventPlan({
      batchId: record.batchId,
      trigger: `${record.kind}:${record.layerId}:${record.seq}`,
      faultInject: fault,
      lateLink: late,
    });
    this.animator.runBatch(plan);
    return plan.id;
  }

  // ---------------------------------------------------------------- open
  openLayer(layerId, triggerEl = null) {
    const def = LAYER_DEFS[layerId];
    if (!def) throw new Error(`unknown layer ${layerId}`);
    const overlay = this.doc.getElementById(def.overlayId);
    if (!overlay) throw new Error(`missing overlay ${def.overlayId}`);

    // Capture the actual focus source BEFORE moving focus.
    let source;
    let trigger = triggerEl;
    if (trigger) {
      source = describeElement(trigger);
    } else {
      source = captureFocusSource(this.doc);
      trigger = this.doc.querySelector(def.defaultTrigger);
      if ((!source || source.kind === 'body') && trigger) source = describeElement(trigger);
    }

    // Re-opening an already-open layer just refocuses it.
    const existing = this.stack.find((l) => l.id === layerId);
    if (existing) {
      overlay.hidden = false;
      overlay.classList.add('is-open');
      this._focusInitial(existing);
      return existing;
    }

    const epoch = this.animator.beginEpoch();
    const opener = targetFromSource(source);
    const depth = this.stack.length + 1;
    const pageId = def.defaultPage;
    const layer = {
      id: layerId,
      def,
      overlay,
      dialog: overlay.querySelector('.modal-dialog'),
      opener,
      openerSource: source,
      depth,
      pageId,
      pageTitle: def.pages[pageId] ?? pageId,
      lastFocus: source,
      lastKind: 'open',
      lastSeq: null,
      openerValidity: 'valid',
      openerAncestorLabel: null,
      closeTimer: null,
    };

    if (this.stack.length === 0) this.rootOpener = opener;
    this.stack.push(layer);

    if (layer.closeTimer) clearTimeout(layer.closeTimer);
    this._syncContext(layerId, trigger, layer);
    this._syncPageDom(layer);
    overlay.hidden = false;
    void overlay.offsetWidth;
    overlay.classList.add('is-open');

    const initialEl = overlay.querySelector(def.initialFocus) || layer.dialog;
    const destination = describeElement(initialEl);
    try { initialEl.focus({ preventScroll: true }); } catch { initialEl.focus?.(); }
    layer.lastFocus = destination;

    const record = createRecord({
      kind: 'open', layerId, layerTitle: def.title,
      pageId: layer.pageId, pageTitle: layer.pageTitle,
      source, destination, returnTarget: opener,
      batchId: null, epoch,
    });
    record.batchId = this._nextBatchId('open', layerId, record.seq);
    this.state = appendRecord(this.state, record);
    layer.lastSeq = record.seq;

    // Mark the real source control and the new dialog anchor.
    if (trigger && trigger.isConnected) flashElement(trigger, 'nrpa-mark-source');
    flashElement(initialEl, 'nrpa-mark-target', { duration: 1800 });
    this._guardedCommit(record.epoch, 650, () => {
      this.doc.querySelector(`[data-graph-edge="${layerId}"]`)?.classList.add('flash');
    });
    this._runAnimation(record);

    this.notify(`打开「${def.title}」｜实际来源：${source.label}`, 'ok');
    this.emitChange();
    return layer;
  }

  _focusInitial(layer) {
    const el = layer.overlay.querySelector(layer.def.initialFocus) || layer.dialog;
    try { el.focus({ preventScroll: true }); } catch { el.focus?.(); }
  }

  // Reset tab/panel DOM to the layer's current page (reused overlays must
  // not retain the previous session's selected tab).
  _syncPageDom(layer) {
    layer.overlay.querySelectorAll('[role="tab"]').forEach((tab) => {
      tab.setAttribute('aria-selected', tab.dataset.page === layer.pageId ? 'true' : 'false');
    });
    layer.overlay.querySelectorAll('[data-page-panel]').forEach((panel) => {
      panel.hidden = panel.dataset.pagePanel !== layer.pageId;
    });
  }

  // Reflect the actual trigger context in dialog titles/fields.
  _syncContext(layerId, trigger, layer) {
    if (layerId === 'project') {
      const key = projectKeyFromTrigger(trigger);
      const meta = PROJECT_META[key] ?? PROJECT_META.alpha;
      const title = this.doc.getElementById('modal-project-title');
      if (title) title.textContent = `项目详情 · ${meta.name}`;
      layer.projectName = meta.name;
    } else if (layerId === 'member-edit') {
      const row = trigger?.closest?.('.member-row') || trigger?.closest?.('[data-member]') || trigger;
      const name = row?.querySelector?.('.member-info b')?.textContent?.trim() || '林晚';
      const memberId = row?.dataset?.member || trigger?.dataset?.member || trigger?.dataset?.memberId || 'm-7';
      layer.memberName = name;
      layer.memberId = memberId;
      const title = this.doc.getElementById('modal-member-title');
      if (title) title.textContent = `编辑成员 · ${name}`;
      const input = this.doc.getElementById('member-name-input');
      if (input) input.value = name;
    } else if (layerId === 'confirm-remove') {
      const parent = [...this.stack].reverse().find((l) => l.id === 'member-edit');
      const name = parent?.memberName || '林晚';
      const memberId = parent?.memberId || 'm-7';
      const target = this.doc.getElementById('confirm-member-name');
      if (target) target.textContent = `${name}（${memberId}）`;
    }
  }

  // ------------------------------------------------------------- switch
  switchPage(layerId, pageId, tabEl = null) {
    const layer = this.stack.find((l) => l.id === layerId);
    const def = LAYER_DEFS[layerId];
    if (!layer || !def?.pages[pageId]) return null;
    const source = tabEl ? describeElement(tabEl) : captureFocusSource(this.doc);
    const epoch = this.animator.beginEpoch();

    layer.pageId = pageId;
    layer.pageTitle = def.pages[pageId];
    layer.lastKind = 'switch';
    layer.lastFocus = source;

    this._syncPageDom(layer);
    const panel = layer.overlay.querySelector(`[data-page-panel="${pageId}"]`);
    const destination = describeElement(panel);

    const resolution = resolveReturnTarget(layer.opener, this.doc);
    layer.openerValidity = resolution.status;
    layer.openerAncestorLabel = resolution.ancestor?.label ?? null;

    const record = createRecord({
      kind: 'switch', layerId, layerTitle: def.title,
      pageId, pageTitle: layer.pageTitle,
      source, destination, returnTarget: layer.opener,
      batchId: null, epoch,
    });
    record.batchId = this._nextBatchId('switch', layerId, record.seq);
    this.state = appendRecord(this.state, record);
    layer.lastSeq = record.seq;
    this.state = withResolution(this.state, record.id, resolution);

    if (tabEl && tabEl.isConnected) flashElement(tabEl, 'nrpa-mark-source');
    if (panel) flashElement(panel, 'nrpa-mark-target', { duration: 1600 });
    this._runAnimation(record);

    this.notify(`切页到「${layer.pageTitle}」｜来源：${source.label}`, 'info', { duration: 2600 });
    this.emitChange();
    return record;
  }

  // -------------------------------------------------------------- close
  closeLayer(layerId, reason = 'close', options = {}) {
    const layer = this.stack.find((l) => l.id === layerId);
    if (!layer) return null;
    const { restore = true, sourceOverride = null } = options;
    const def = layer.def;

    // Actual focus source at close/cancel time.
    const activeEl = this.doc.activeElement;
    const liveSource = captureFocusSource(this.doc);
    const activeInside = activeEl && layer.overlay.contains(activeEl) && liveSource.kind !== 'body';
    const source = sourceOverride
      || (activeInside ? liveSource : layer.lastFocus)
      || describeElement(layer.overlay.querySelector('.icon-btn') || layer.dialog);

    const resolution = resolveReturnTarget(layer.opener, this.doc);
    const epoch = this.animator.beginEpoch();
    layer.lastKind = reason;

    const record = createRecord({
      kind: reason, layerId, layerTitle: def.title,
      pageId: layer.pageId, pageTitle: layer.pageTitle,
      source, destination: { label: '返回目标', selector: layer.opener.selector },
      returnTarget: layer.opener, batchId: null, epoch,
    });
    record.batchId = this._nextBatchId(reason, layerId, record.seq);
    this.state = appendRecord(this.state, record);
    layer.lastSeq = record.seq;
    this.state = withResolution(this.state, record.id, resolution);
    layer.openerValidity = resolution.status;
    layer.openerAncestorLabel = resolution.ancestor?.label ?? null;

    // Mark the close/cancel source and resolve the return point.
    const sourceEl = this.doc.querySelector(source.selector) || activeEl;
    if (sourceEl && layer.overlay.contains(sourceEl)) flashElement(sourceEl, 'nrpa-mark-source', { duration: 1400 });

    if (restore) this._applyReturnResolution(resolution, record, reason);

    // Dismiss the overlay with a token-safe timer: a reopen before the timer
    // fires cancels the hide, and a stale timer can never hide a new layer.
    layer.overlay.classList.remove('is-open');
    if (layer.closeTimer) clearTimeout(layer.closeTimer);
    const overlay = layer.overlay;
    layer.closeTimer = setTimeout(() => { overlay.hidden = true; }, 240);

    this.stack = this.stack.filter((l) => l.id !== layerId);

    this._guardedCommit(epoch, 900, () => {
      // Animation end must not touch stack/focus if the user acted again.
      record.animationCommitted = true;
    });
    this._runAnimation(record);

    const verb = reason === 'cancel' ? '取消' : '关闭';
    if (resolution.status === 'ancestor') {
      this.notify(`${verb}「${def.title}」：原返回点已失效，已高亮最近合法祖先「${resolution.ancestor?.label}」（未跳到顶部）`, 'warn', { duration: 5200 });
    } else if (resolution.status === 'missing') {
      this.notify(`${verb}「${def.title}」：返回点与祖先均失效，保持当前位置，未自动跳页顶`, 'error', { duration: 5200 });
    } else {
      this.notify(`${verb}「${def.title}」：焦点返回「${layer.opener.label}」`, 'ok', { duration: 2800 });
    }
    this.emitChange();
    return { record, resolution };
  }

  _applyReturnResolution(resolution, record, reason) {
    if (resolution.status === 'valid') {
      restoreFocus(resolution);
      flashElement(resolution.element, 'nrpa-mark-target');
    } else if (resolution.status === 'ancestor') {
      // The nearest legal ancestor becomes the effective return target:
      // highlight it and move focus there without scrolling to the top.
      const ancestorEl = resolution.element;
      if (ancestorEl && !ancestorEl.hasAttribute?.('tabindex')) {
        ancestorEl.setAttribute('tabindex', '-1');
      }
      restoreFocus(resolution, { preventScroll: true });
      flashElement(resolution.element, 'nrpa-mark-ancestor', { duration: 4200 });
      showAncestorBadge(resolution.element, `返回点失效 → 最近合法祖先：${resolution.ancestor?.label ?? ''}`);
      const item = this.doc.querySelector(`[data-record-id="${record.id}"]`);
      item?.scrollIntoView?.({ block: 'nearest' });
    } else {
      const item = this.doc.querySelector(`[data-record-id="${record.id}"]`);
      item?.classList.add('nrpa-mark-invalid');
      setTimeout(() => item?.classList.remove('nrpa-mark-invalid'), 3200);
    }
  }

  cancelTop() {
    const top = this.stack[this.stack.length - 1];
    if (!top) return false;
    return this.closeLayer(top.id, 'cancel');
  }

  closeAll(options = {}) {
    if (this.stack.length === 0) {
      this.notify('当前没有打开的弹层', 'info');
      return { closed: 0 };
    }
    const operatorSource = options.source ?? captureFocusSource(this.doc);
    const layers = [...this.stack].reverse();
    let lastResolution = null;
    for (const layer of layers) {
      const result = this.closeLayer(layer.id, 'close', {
        restore: false,
        sourceOverride: layer.lastFocus || operatorSource,
      });
      lastResolution = result?.resolution ?? lastResolution;
    }
    // After every layer is gone, restore the ORIGINAL triggering control.
    const rootResolution = this.rootOpener
      ? resolveReturnTarget(this.rootOpener, this.doc)
      : lastResolution;
    if (rootResolution) this._applyReturnResolution(rootResolution, this.state.records[this.state.records.length - 1], 'close-all');
    const closed = layers.length;
    if (rootResolution?.status === 'ancestor') {
      this.notify(`已关闭全部 ${closed} 个弹层；最初触发控件已失效，高亮最近合法祖先「${rootResolution.ancestor?.label}」`, 'warn', { duration: 5600 });
    } else if (rootResolution?.status === 'missing') {
      this.notify(`已关闭全部 ${closed} 个弹层；最初触发控件不可达，未跳转页面顶部`, 'error', { duration: 5600 });
    } else {
      this.notify(`已关闭全部 ${closed} 个弹层，焦点恢复到最初触发控件「${this.rootOpener?.label}」`, 'ok', { duration: 4200 });
    }
    this.emitChange();
    return { closed, rootResolution };
  }

  // ------------------------------------------------------- content change
  mutateRootContent() {
    this.contentVersion += 1;
    const card = this.doc.querySelector('[data-focus-key="card-alpha"]');
    if (card && !this.detachedNodes.has('card-alpha')) {
      this.detachedNodes.set('card-alpha', card);
      card.remove();
    }
    this._afterContentChange('root');
    this.notify('内容变化：Alpha 项目卡片（含根触发按钮）已移除；相关返回点标记为失效', 'warn', { duration: 4600 });
  }

  restoreRootContent() {
    const card = this.detachedNodes.get('card-alpha');
    const list = this.doc.getElementById('project-list');
    if (card && list) {
      list.appendChild(card);
      this.detachedNodes.delete('card-alpha');
    }
    this.contentVersion = Math.max(0, this.contentVersion - 1);
    this._afterContentChange('root');
    this.notify('工作台内容已恢复，原触发控件重新可解析', 'ok');
  }

  mutateMemberRow(memberId = 'm-7') {
    this.contentVersion += 1;
    const row = this.doc.querySelector(`[data-focus-key="member-row-${memberId}"]`);
    if (row && !this.detachedNodes.has(`member-row-${memberId}`)) {
      this.detachedNodes.set(`member-row-${memberId}`, row);
      row.remove();
    }
    this._afterContentChange('member');
    this.notify(`内容变化：成员 ${memberId} 行（含“编辑成员”触发按钮）已移除；嵌套返回点失效并指向成员列表祖先`, 'warn', { duration: 4600 });
  }

  restoreAllContent() {
    for (const [key, node] of this.detachedNodes) {
      if (key.startsWith('member-row-')) {
        this.doc.getElementById('member-list')?.appendChild(node);
      } else {
        this.doc.getElementById('project-list')?.appendChild(node);
      }
    }
    this.detachedNodes.clear();
    this.contentVersion = 0;
    this._afterContentChange('all');
  }

  _afterContentChange(scope) {
    const pill = this.doc.getElementById('content-version-pill');
    if (pill) pill.textContent = `内容版本 v${this.contentVersion}`;
    // Re-evaluate every open layer's return target so invalid points and
    // nearest ancestors light up immediately in the path graph.
    for (const layer of this.stack) {
      const resolution = resolveReturnTarget(layer.opener, this.doc);
      layer.openerValidity = resolution.status;
      layer.openerAncestorLabel = resolution.ancestor?.label ?? null;
      const latest = [...this.state.records].reverse().find((r) => r.layerId === layer.id);
      if (latest) this.state = withResolution(this.state, latest.id, resolution);
      if (resolution.status === 'ancestor') {
        flashElement(resolution.element, 'nrpa-mark-ancestor', { duration: 3600 });
        showAncestorBadge(resolution.element, `内容变化：最近合法祖先「${resolution.ancestor?.label}」`);
      } else if (resolution.status === 'invalid' || resolution.status === 'missing') {
        const node = this.doc.querySelector(`[data-layer-node="${layer.id}"]`);
        node?.classList.add('nrpa-mark-invalid');
      }
    }
    this.emitChange();
  }

  resetDemo() {
    this.restoreAllContent();
    for (const layer of [...this.stack]) {
      layer.overlay.classList.remove('is-open');
      if (layer.closeTimer) clearTimeout(layer.closeTimer);
      layer.overlay.hidden = true;
    }
    this.stack = [];
    this.rootOpener = null;
    this.state = createPathState();
    this.animator.reset?.();
    this.doc.body.dataset.historyBrowse = 'off';
    const trigger = this.doc.querySelector(LAYER_DEFS.project.defaultTrigger);
    if (trigger) { try { trigger.focus({ preventScroll: true }); } catch { /* noop */ } }
    this.notify('演示已重置：内容、弹层、路径历史与动画台账已清空', 'ok');
    this.emitChange();
  }

  _guardedCommit(token, delayMs, commit) {
    setTimeout(() => {
      this.animator.guard.commitIfCurrent(token, commit);
    }, delayMs);
  }

  // Delegated action dispatch used by app.js.
  handleActionEl(actionEl) {
    const action = actionEl.dataset.action;
    const layerId = actionEl.dataset.layer;
    if (action === 'open-layer') return this.openLayer(layerId, actionEl);
    if (action === 'switch-page') return this.switchPage(layerId, actionEl.dataset.page, actionEl);
    if (action === 'close-layer') return this.closeLayer(layerId, 'close');
    if (action === 'cancel-layer') return this.closeLayer(layerId, 'cancel');
    if (action === 'mutate-members') return this.mutateMemberRow(actionEl.dataset.member || 'm-7');
    return undefined;
  }
}
