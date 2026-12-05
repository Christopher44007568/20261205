import { edgeGeometry, pointerDeltaToLogical, visualRect, visualX } from './geometry.js';
import {
  captureLayout,
  cloneState,
  createState,
  edgesForNode,
  moveNode,
  moveNodeTo,
  nodeById,
  restoreLayout,
  selectNode,
  selectedNode,
  setDirection,
  setView,
  statusForNode,
} from './model.js';
import { canRedo, canUndo, createHistory, recordHistory, redoHistory, undoHistory } from './history.js';
import { confirmView, confirmationLabel, syncViews } from './sync.js';

const $ = (id) => document.getElementById(id);
const SVG_NS = 'http://www.w3.org/2000/svg';
const ARROW_ID = 'flow-arrowhead';

let state = null;
let basePayload = null;
let history = createHistory();
let dragSession = null;
let loadSequence = 0;
let toastTimer = null;

init();

async function init() {
  bindEvents();
  applyDirectionAttribute(document.documentElement.dir);
  await loadSkeleton(false);
  exposeDebugApi();
}

function bindEvents() {
  $('dir-ltr').addEventListener('click', () => changeDirection('ltr'));
  $('dir-rtl').addEventListener('click', () => changeDirection('rtl'));
  $('undo').addEventListener('click', undo);
  $('redo').addEventListener('click', redo);
  $('view-canvas').addEventListener('click', () => changeView('canvas'));
  $('view-structure').addEventListener('click', () => changeView('structure'));
  $('confirm-view').addEventListener('click', confirmCurrentView);
  $('sync-views').addEventListener('click', runSync);

  $('menu-toggle').addEventListener('click', (event) => {
    event.stopPropagation();
    toggleMenu('canvas-menu-wrap');
  });
  $('node-menu-toggle').addEventListener('click', (event) => {
    event.stopPropagation();
    toggleMenu('node-menu-wrap');
  });
  document.addEventListener('click', (event) => {
    if (!event.target.closest('.menu-wrap')) closeMenus();
  });
  document.addEventListener('keydown', onGlobalKeydown);

  $('canvas-menu').addEventListener('click', onMenuAction);
  $('node-menu').addEventListener('click', onNodeMenuAction);
  $('nodes-layer').addEventListener('pointerdown', onNodePointerDown);
  $('nodes-layer').addEventListener('keydown', onNodeKeydown);
  $('structure-body').addEventListener('click', onStructureClick);
  $('structure-body').addEventListener('keydown', onStructureKeydown);
  $('inspector').addEventListener('click', onInspectorClick);
  window.addEventListener('pointermove', onPointerMove);
  window.addEventListener('pointerup', endDrag);
  window.addEventListener('pointercancel', endDrag);
}

async function loadSkeleton(slow = false) {
  const sequence = ++loadSequence;
  const pill = $('mock-pill');
  pill.textContent = slow ? 'mock 请求 120ms…' : 'mock 请求中…';
  pill.classList.remove('is-error');
  try {
    const url = `/api/flow-skeleton${slow ? '?delayMs=120' : ''}`;
    const response = await fetch(url, { cache: 'no-store', headers: { Accept: 'application/json' } });
    const payload = await response.json();
    if (!response.ok) throw new Error(payload.error || `HTTP ${response.status}`);
    if (sequence !== loadSequence) {
      if (state) {
        state = {
          ...state,
          archive: [{
            view: 'mock',
            revision: 0,
            confirmedAt: Date.now(),
            archivedAt: Date.now(),
            reason: 'stale-skeleton-response-archived',
            requestId: payload.requestId,
            responseTimeMs: payload.responseTimeMs,
          }, ...state.archive].slice(0, 40),
        };
        renderSyncPanel();
      }
      return;
    }
    basePayload = payload;
    const previousArchive = state ? archiveConfirmationsOnReload(state, Date.now()) : [];
    state = createState(payload);
    state.archive = previousArchive;
    history = createHistory();
    applyDirectionAttribute(state.direction);
    renderAll();
    announce(`已加载固定骨架，响应时间 ${formatMs(payload.responseTimeMs)}，方向 ${state.direction.toUpperCase()}`);
    if (slow) showToast(`慢响应完成：服务端保留响应时间 ${formatMs(payload.responseTimeMs)}`);
  } catch (error) {
    if (sequence !== loadSequence) return;
    pill.textContent = 'mock 连接失败';
    pill.classList.add('is-error');
    if (!state) {
      $('response-time').textContent = '--';
      showToast(`无法连接本地骨架服务：${error.message}`);
    }
  }
}

function archiveConfirmationsOnReload(current, now) {
  const archived = [];
  for (const view of ['canvas', 'structure']) {
    const confirmation = current.confirmations[view];
    if (!confirmation) continue;
    archived.push({
      view,
      revision: confirmation.revision,
      confirmedAt: confirmation.confirmedAt,
      archivedAt: now,
      reason: 'reload-invalidated-conclusion',
      layout: {
        ...confirmation.layout,
        nodes: confirmation.layout.nodes.map((node) => ({ ...node })),
        edges: confirmation.layout.edges.map((edge) => ({ ...edge })),
        selectionIds: [...confirmation.layout.selectionIds],
      },
    });
  }
  return [...archived, ...current.archive].slice(0, 40);
}

function changeDirection(direction, options = {}) {
  if (!state) return;
  const next = direction === 'rtl' ? 'rtl' : 'ltr';
  if (next === state.direction) return;
  const activeFocus = focusInfoFromActive();
  if (options.record !== false) recordCurrentLayout();
  state = setDirection(state, next);
  applyDirectionAttribute(next);
  renderAll();
  if (activeFocus) restoreFocus(activeFocus);
  $('direction-announcer').textContent = `文档方向已切换为 ${next.toUpperCase()}。逻辑坐标与标识符未改变。`;
  showToast(next === 'rtl'
    ? '已切换 RTL：画布、面板和菜单镜像；逻辑坐标与代码标识保持原样。'
    : '已切换 LTR：布局恢复为从左到右显示；逻辑数据未改变。');
}

function applyDirectionAttribute(direction) {
  const dir = direction === 'rtl' ? 'rtl' : 'ltr';
  document.documentElement.dir = dir;
  document.documentElement.dataset.direction = dir;
  document.body.dataset.direction = dir;
  $('stage').dataset.direction = dir;
  for (const button of [$('dir-ltr'), $('dir-rtl')]) {
    const active = button.dataset.direction === dir;
    button.classList.toggle('is-active', active);
    button.setAttribute('aria-pressed', String(active));
  }
}

function changeView(view) {
  if (!state) return;
  const focus = captureFocusForHistory();
  const nodeId = state.selectionIds[0] || (focus && focus.id) || null;
  if (state.view === view) return;
  state = setView(state, view);
  renderAll();
  if (nodeId) restoreFocus({ kind: 'node', id: nodeId });
}

function recordCurrentLayout() {
  if (!state) return;
  const focus = captureFocusForHistory();
  history = recordHistory(history, captureLayout(state, focus));
  renderHistoryButtons();
}

function undo() {
  if (!state) return;
  const focus = captureFocusForHistory();
  const result = undoHistory(history, captureLayout(state, focus));
  if (!result.snapshot) return showToast('没有可撤销的操作。');
  history = result.history;
  state = restoreLayout(state, result.snapshot);
  applyDirectionAttribute(state.direction);
  renderAll();
  restoreFocus(result.snapshot.focus);
  renderHistoryButtons();
  showToast('已撤销：方向、布局、选择与焦点均已恢复。');
}

function redo() {
  if (!state) return;
  const focus = captureFocusForHistory();
  const result = redoHistory(history, captureLayout(state, focus));
  if (!result.snapshot) return showToast('没有可重做的操作。');
  history = result.history;
  state = restoreLayout(state, result.snapshot);
  applyDirectionAttribute(state.direction);
  renderAll();
  restoreFocus(result.snapshot.focus);
  renderHistoryButtons();
  showToast('已重做布局快照。');
}

function renderHistoryButtons() {
  $('undo').disabled = !canUndo(history);
  $('redo').disabled = !canRedo(history);
}

function toggleMenu(wrapId) {
  const wrap = $(wrapId);
  const popover = wrap.querySelector('.menu-popover');
  const trigger = wrap.querySelector('button[aria-haspopup]');
  const shouldOpen = popover.hidden;
  closeMenus();
  if (!shouldOpen) return;
  popover.hidden = false;
  trigger.setAttribute('aria-expanded', 'true');
  const first = popover.querySelector('button');
  if (first) first.focus();
}

function closeMenus() {
  for (const popover of document.querySelectorAll('.menu-popover')) popover.hidden = true;
  for (const trigger of document.querySelectorAll('[aria-haspopup="true"]')) trigger.setAttribute('aria-expanded', 'false');
}

function onMenuAction(event) {
  const button = event.target.closest('button[data-action]');
  if (!button) return;
  closeMenus();
  const action = button.dataset.action;
  if (action === 'reload') loadSkeleton(false);
  if (action === 'slow-reload') loadSkeleton(true);
  if (action === 'reset') resetLayout();
  if (action === 'confirm') confirmCurrentView();
  if (action === 'sync') runSync();
}

function onNodeMenuAction(event) {
  const button = event.target.closest('button[data-node-action]');
  if (!button || !state) return;
  closeMenus();
  const node = selectedNode(state);
  if (!node) return showToast('请先选择一个节点。');
  const action = button.dataset.nodeAction;
  const delta = { right: [24, 0], left: [-24, 0], up: [0, -24], down: [0, 24] }[action];
  if (!delta) return;
  recordCurrentLayout();
  state = moveNode(state, node.id, delta[0], delta[1]);
  renderAll();
  restoreFocus({ kind: 'node', id: node.id });
  showToast(`节点 ${node.id} 已按逻辑方向移动。`);
}

function resetLayout() {
  if (!state || !basePayload) return;
  recordCurrentLayout();
  const nodes = basePayload.nodes.map((node) => ({ ...node }));
  const fresh = createState(basePayload);
  state = {
    ...state,
    nodes,
    edges: fresh.edges,
    selectionIds: fresh.selectionIds,
    focusedNodeId: fresh.focusedNodeId,
    lastContentFocus: fresh.lastContentFocus,
    revision: state.revision + 1,
  };
  renderAll();
  showToast('布局已按固定骨架重置；方向留档在撤销历史中。');
}

function onGlobalKeydown(event) {
  if (event.key === 'Escape') closeMenus();
  const modifier = event.ctrlKey || event.metaKey;
  if (modifier && event.key.toLowerCase() === 'z') {
    event.preventDefault();
    if (event.shiftKey) redo(); else undo();
  }
  if (modifier && event.key.toLowerCase() === 'y') {
    event.preventDefault();
    redo();
  }
  if (modifier && event.shiftKey && event.key.toLowerCase() === 'l') {
    event.preventDefault();
    if (state) changeDirection(state.direction === 'ltr' ? 'rtl' : 'ltr');
  }
}

function captureFocusForHistory() {
  const activeFocus = focusInfoFromActive();
  if (activeFocus) return activeFocus;
  return state && state.lastContentFocus ? { ...state.lastContentFocus } : null;
}

function focusInfoFromActive() {
  const active = document.activeElement;
  if (!active) return null;
  const node = active.closest && active.closest('.flow-node');
  if (node) return { kind: 'node', id: node.dataset.nodeId };
  const row = active.closest && active.closest('[data-structure-id]');
  if (row) return { kind: 'structure-row', id: row.dataset.structureId };
  if (active.matches && active.matches('input, textarea, select')) return { kind: 'control', id: active.id };
  return null;
}

function restoreFocus(focus) {
  if (!focus || !focus.id) return;
  let target = null;
  if (focus.kind === 'node') {
    target = state.view === 'canvas'
      ? document.querySelector(`.flow-node[data-node-id="${cssEscape(focus.id)}"]`)
      : document.querySelector(`[data-structure-id="${cssEscape(focus.id)}"]`);
  }
  if (focus.kind === 'structure-row') {
    target = document.querySelector(`[data-structure-id="${cssEscape(focus.id)}"]`);
  }
  if (!target && focus.kind === 'control') target = document.getElementById(focus.id);
  if (!target && focus.kind !== 'control') target = document.getElementById(focus.id);
  if (target && typeof target.focus === 'function') target.focus({ preventScroll: true });
}

function cssEscape(value) {
  if (window.CSS && typeof window.CSS.escape === 'function') return window.CSS.escape(value);
  return String(value).replace(/[^a-zA-Z0-9_-]/g, '\\$&');
}

function showToast(message) {
  const toast = $('toast');
  toast.textContent = message;
  toast.classList.add('is-visible');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => toast.classList.remove('is-visible'), 3600);
}

function announce(message) {
  $('direction-announcer').textContent = message;
}

function formatMs(value) {
  const number = Number(value);
  if (!Number.isFinite(number)) return '--';
  if (number < 1) return `${number.toFixed(3)} ms`;
  return `${number.toFixed(number >= 10 ? 1 : 2)} ms`;
}

function renderAll() {
  if (!state) return;
  applyDirectionAttribute(state.direction);
  $('canvas-view').hidden = state.view !== 'canvas';
  $('structure-view').hidden = state.view !== 'structure';
  $('view-canvas').classList.toggle('is-active', state.view === 'canvas');
  $('view-structure').classList.toggle('is-active', state.view === 'structure');
  $('view-canvas').setAttribute('aria-selected', String(state.view === 'canvas'));
  $('view-structure').setAttribute('aria-selected', String(state.view === 'structure'));
  renderNodes();
  renderEdges();
  renderStructure();
  renderInspector();
  renderSyncPanel();
  renderServicePanel();
  renderHistoryButtons();
}

function renderNodes() {
  const layer = $('nodes-layer');
  layer.innerHTML = '';
  for (const node of state.nodes) {
    const article = document.createElement('article');
    const rect = visualRect(node, state.canvas, state.direction);
    const status = statusForNode(state, node.id);
    const selected = state.selectionIds.includes(node.id);
    article.className = `flow-node kind-${node.kind}${selected ? ' is-selected' : ''}`;
    article.dataset.nodeId = node.id;
    article.dataset.testid = `node-${node.id}`;
    article.dataset.logicalX = String(node.x);
    article.dataset.logicalY = String(node.y);
    article.dataset.visualX = String(Math.round(rect.x));
    article.style.left = `${rect.x}px`;
    article.style.top = `${rect.y}px`;
    article.style.width = `${node.width}px`;
    article.style.height = `${node.height}px`;
    article.tabIndex = 0;
    article.setAttribute('role', 'option');
    article.setAttribute('aria-selected', String(selected));
    article.setAttribute('aria-label', `${node.label}，状态 ${node.status}，逻辑坐标 ${node.x}, ${node.y}`);

    const top = document.createElement('div');
    top.className = 'node-top';
    const kind = document.createElement('span');
    kind.className = 'node-kind';
    kind.textContent = node.kind;
    const statusToken = document.createElement('span');
    statusToken.className = `status-token tone-${status ? status.tone : 'neutral'}`;
    statusToken.dir = 'ltr';
    statusToken.dataset.testid = `status-${node.id}`;
    statusToken.textContent = node.status;
    top.append(kind, statusToken);

    const label = document.createElement('h3');
    label.className = 'node-label';
    label.textContent = node.label;
    const code = document.createElement('code');
    code.className = 'node-code';
    code.dir = 'ltr';
    code.dataset.testid = `code-${node.id}`;
    code.textContent = node.code;

    const meta = document.createElement('div');
    meta.className = 'node-meta';
    const coord = document.createElement('span');
    coord.className = 'node-coord';
    coord.textContent = `X ${node.x} · Y ${node.y}`;
    const grip = document.createElement('span');
    grip.className = 'node-coord';
    grip.textContent = state.direction === 'rtl' ? '↔ RTL' : '↔ LTR';
    meta.append(coord, grip);
    article.append(top, label, code, meta);
    layer.append(article);
  }
}

function positionNodeElements() {
  for (const node of state.nodes) {
    const element = document.querySelector(`.flow-node[data-node-id="${cssEscape(node.id)}"]`);
    if (!element) continue;
    const rect = visualRect(node, state.canvas, state.direction);
    element.style.left = `${rect.x}px`;
    element.style.top = `${rect.y}px`;
    element.dataset.logicalX = String(node.x);
    element.dataset.logicalY = String(node.y);
    element.dataset.visualX = String(Math.round(rect.x));
    element.setAttribute('aria-label', `${node.label}，状态 ${node.status}，逻辑坐标 ${node.x}, ${node.y}`);
  }
}

function renderEdges() {
  const layer = $('edges-layer');
  layer.innerHTML = '';
  const defs = svgEl('defs');
  defs.append(arrowMarker(ARROW_ID, '#a8b6cc'), arrowMarker(`${ARROW_ID}-active`, '#3559d9'));
  layer.append(defs);

  for (const edge of state.edges) {
    const source = nodeById(state, edge.source);
    const target = nodeById(state, edge.target);
    if (!source || !target) continue;
    const geometry = edgeGeometry(source, target, state.canvas, state.direction);
    const active = state.selectionIds.includes(edge.source) || state.selectionIds.includes(edge.target);
    const path = svgEl('path', {
      d: geometry.d,
      class: `edge-path${active ? ' is-active' : ''}`,
      'marker-end': `url(#${active ? `${ARROW_ID}-active` : ARROW_ID})`,
      'data-edge-id': edge.id,
    });
    layer.append(path);

    const labelWidth = Math.max(26, edge.label.length * 13 + 12);
    const bg = svgEl('rect', {
      x: geometry.midpoint.x - labelWidth / 2,
      y: geometry.midpoint.y - 9,
      width: labelWidth,
      height: 18,
      rx: 6,
      class: 'edge-label-bg',
    });
    const text = svgEl('text', {
      x: geometry.midpoint.x,
      y: geometry.midpoint.y,
      class: `edge-label${active ? ' is-active' : ''}`,
    });
    text.textContent = edge.label;
    layer.append(bg, text);
  }
}

function arrowMarker(id, color) {
  const marker = svgEl('marker', {
    id,
    viewBox: '0 0 10 10',
    refX: '9',
    refY: '5',
    markerWidth: '7',
    markerHeight: '7',
    orient: 'auto',
    markerUnits: 'userSpaceOnUse',
  });
  const path = svgEl('path', { d: 'M 0 0 L 10 5 L 0 10 z', fill: color });
  marker.append(path);
  return marker;
}

function svgEl(name, attributes = {}) {
  const element = document.createElementNS(SVG_NS, name);
  for (const [key, value] of Object.entries(attributes)) element.setAttribute(key, value);
  return element;
}

function renderStructure() {
  const body = $('structure-body');
  body.innerHTML = '';
  const nodes = [...state.nodes].sort((left, right) => left.x - right.x || left.y - right.y);
  for (const [index, node] of nodes.entries()) {
    const status = statusForNode(state, node.id);
    const row = document.createElement('tr');
    row.className = `structure-row${state.selectionIds.includes(node.id) ? ' is-selected' : ''}`;
    row.dataset.structureId = node.id;
    row.dataset.testid = `structure-row-${node.id}`;
    row.tabIndex = 0;
    row.setAttribute('aria-selected', String(state.selectionIds.includes(node.id)));

    const indexCell = document.createElement('td');
    indexCell.className = 'coord-cell';
    indexCell.textContent = String(index + 1).padStart(2, '0');
    const nodeCell = document.createElement('td');
    const label = document.createElement('span');
    label.className = 'structure-label';
    label.textContent = node.label;
    const description = document.createElement('span');
    description.className = 'structure-desc';
    description.textContent = node.kind;
    nodeCell.append(label, description);
    const xCell = document.createElement('td');
    xCell.className = 'coord-cell';
    xCell.textContent = String(node.x);
    const yCell = document.createElement('td');
    yCell.className = 'coord-cell';
    yCell.textContent = String(node.y);
    const statusCell = document.createElement('td');
    const statusToken = document.createElement('span');
    statusToken.className = `status-token tone-${status ? status.tone : 'neutral'}`;
    statusToken.dir = 'ltr';
    statusToken.textContent = node.status;
    statusCell.append(statusToken);
    const codeCell = document.createElement('td');
    const code = document.createElement('code');
    code.className = 'code-token';
    code.dir = 'ltr';
    code.textContent = node.code;
    codeCell.append(code);
    row.append(indexCell, nodeCell, xCell, yCell, statusCell, codeCell);
    body.append(row);
  }
}

function renderInspector() {
  const node = selectedNode(state);
  $('inspector-empty').hidden = Boolean(node);
  $('node-detail').hidden = !node;
  if (!node) {
    $('selection-summary').textContent = '未选择节点';
    return;
  }
  const status = statusForNode(state, node.id);
  $('detail-kind').textContent = node.kind;
  const statusToken = $('detail-status');
  statusToken.textContent = node.status;
  statusToken.dir = 'ltr';
  statusToken.className = `status-token tone-${status ? status.tone : 'neutral'}`;
  $('detail-label').textContent = node.label;
  $('detail-description').textContent = node.description;
  $('detail-id').textContent = node.id;
  $('detail-code').textContent = node.code;
  $('detail-position').textContent = `X ${node.x} · Y ${node.y}`;
  const visual = visualRect(node, state.canvas, state.direction);
  $('detail-visual').textContent = `X ${Math.round(visual.x)} · Y ${Math.round(visual.y)}`;
  $('detail-edges').textContent = edgesForNode(state, node.id)
    .map((edge) => `${edge.source} → ${edge.target}`)
    .join(' · ');
  $('detail-direction').textContent = state.direction.toUpperCase();
  $('selection-summary').textContent = `已选择 ${node.label} · 逻辑 X ${node.x} · 逻辑 Y ${node.y}`;
}

function renderSyncPanel() {
  const canvas = state.confirmations.canvas;
  const structure = state.confirmations.structure;
  $('sync-canvas-meta').textContent = confirmationLabel(canvas);
  $('sync-structure-meta').textContent = confirmationLabel(structure);
  $('sync-card-canvas').classList.toggle('is-confirmed', Boolean(canvas));
  $('sync-card-structure').classList.toggle('is-confirmed', Boolean(structure));
  $('sync-card-canvas').classList.toggle('is-winner', Boolean(state.winner && state.winner.view === 'canvas'));
  $('sync-card-structure').classList.toggle('is-winner', Boolean(state.winner && state.winner.view === 'structure'));
  const ready = Boolean(canvas && structure);
  $('sync-status').textContent = ready ? '可同步' : '待确认';
  $('sync-status').classList.toggle('is-ready', ready);
  $('sync-views').disabled = !ready;
  $('sync-winner').hidden = !state.winner;
  if (state.winner) {
    $('sync-winner-text').textContent = `${state.winner.view} · rev ${state.winner.revision}`;
  }
  const list = $('archive-list');
  list.innerHTML = '';
  $('archive-count').textContent = String(state.archive.length);
  if (!state.archive.length) {
    const empty = document.createElement('li');
    empty.className = 'archive-empty';
    empty.textContent = '暂无旧结论';
    list.append(empty);
    return;
  }
  for (const entry of state.archive.slice(0, 8)) {
    const item = document.createElement('li');
    const title = document.createElement('div');
    title.className = 'archive-title';
    const view = document.createElement('strong');
    view.textContent = archiveViewLabel(entry.view);
    const revision = document.createElement('span');
    revision.textContent = `rev ${entry.revision}`;
    title.append(view, revision);
    const note = document.createElement('span');
    note.className = 'archive-note';
    note.textContent = archiveReason(entry.reason);
    item.append(title, note);
    list.append(item);
  }
}

function archiveViewLabel(view) {
  if (view === 'canvas') return '画布视图';
  if (view === 'structure') return '结构视图';
  return '骨架响应';
}

function archiveReason(reason) {
  const labels = {
    'superseded-by-sync': '同步时被最近确认结论取代，仅留档',
    'superseded-by-latest-confirmed-conclusion': '同步时被最近确认结论取代，仅留档',
    'superseded-by-newer-confirmation': '被同视图的新确认替代，仅留档',
    'stale-skeleton-response-archived': '迟到响应，未写入当前结果',
    'reload-invalidated-conclusion': '骨架重载后失效，仅留档',
  };
  return labels[reason] || reason;
}

function renderServicePanel() {
  $('service-schema').textContent = state.schemaVersion;
  $('service-request').textContent = state.requestId;
  $('service-time').textContent = formatMs(state.responseTimeMs);
  $('response-time').textContent = formatMs(state.responseTimeMs);
  $('service-counts').textContent = `${state.nodes.length} / ${state.edges.length}`;
  $('mock-pill').textContent = `mock ${formatMs(state.responseTimeMs)}`;
  $('mock-pill').classList.remove('is-error');
}

function onNodePointerDown(event) {
  if (!state || dragSession || event.button !== 0) return;
  const element = event.target.closest('.flow-node');
  if (!element) return;
  const node = nodeById(state, element.dataset.nodeId);
  if (!node) return;
  event.preventDefault();
  const focus = { kind: 'node', id: node.id };
  dragSession = {
    id: node.id,
    pointerId: event.pointerId,
    startClientX: event.clientX,
    startClientY: event.clientY,
    startX: node.x,
    startY: node.y,
    before: captureLayout(state, focus),
    moved: false,
    element,
  };
  if (element.setPointerCapture) element.setPointerCapture(event.pointerId);
  state = selectNode(state, node.id, true);
  element.classList.add('is-dragging');
  for (const candidate of document.querySelectorAll('.flow-node')) {
    candidate.classList.toggle('is-selected', candidate.dataset.nodeId === node.id);
    candidate.setAttribute('aria-selected', String(candidate.dataset.nodeId === node.id));
  }
  renderEdges();
  renderInspector();
  element.focus({ preventScroll: true });
}

function onPointerMove(event) {
  if (!dragSession) return;
  const dx = event.clientX - dragSession.startClientX;
  const dy = event.clientY - dragSession.startClientY;
  const logical = pointerDeltaToLogical(dx, dy, state.direction);
  const next = moveNodeTo(state, dragSession.id, dragSession.startX + logical.x, dragSession.startY + logical.y);
  if (next === state) return;
  state = next;
  dragSession.moved = true;
  positionNodeElements();
  renderEdges();
  renderInspector();
}

function endDrag(event) {
  if (!dragSession) return;
  if (event && event.pointerId !== undefined && event.pointerId !== dragSession.pointerId) return;
  const session = dragSession;
  dragSession = null;
  if (session.element && session.element.releasePointerCapture) {
    try { session.element.releasePointerCapture(session.pointerId); } catch (_) { /* already released */ }
  }
  session.element.classList.remove('is-dragging');
  if (session.moved) {
    history = recordHistory(history, session.before);
    renderHistoryButtons();
  }
  const node = state ? nodeById(state, session.id) : null;
  renderAll();
  restoreFocus({ kind: 'node', id: session.id });
  if (session.moved && node) {
    showToast(`节点 ${node.id} 已移动：逻辑 X ${node.x}，视觉 X ${Math.round(visualX(node, state.canvas, state.direction))}（${state.direction.toUpperCase()}）。`);
  }
}

function onNodeKeydown(event) {
  if (!state) return;
  const element = event.target.closest('.flow-node');
  if (!element) return;
  const node = nodeById(state, element.dataset.nodeId);
  if (!node) return;

  if (event.key === 'Enter' || event.key === ' ') {
    event.preventDefault();
    state = selectNode(state, node.id, true);
    renderAll();
    restoreFocus({ kind: 'node', id: node.id });
    return;
  }
  const physical = {
    ArrowLeft: [-24, 0],
    ArrowRight: [24, 0],
    ArrowUp: [0, -24],
    ArrowDown: [0, 24],
  }[event.key];
  if (!physical) return;
  event.preventDefault();
  recordCurrentLayout();
  const logical = pointerDeltaToLogical(physical[0], physical[1], state.direction);
  state = moveNode(state, node.id, logical.x, logical.y);
  renderAll();
  restoreFocus({ kind: 'node', id: node.id });
}

function onStructureClick(event) {
  const row = event.target.closest('[data-structure-id]');
  if (!row || !state) return;
  const id = row.dataset.structureId;
  state = selectNode(state, id, true);
  renderAll();
  restoreFocus({ kind: 'node', id });
}

function onStructureKeydown(event) {
  if (event.key !== 'Enter' && event.key !== ' ') return;
  const row = event.target.closest('[data-structure-id]');
  if (!row) return;
  event.preventDefault();
  onStructureClick(event);
}

function onInspectorClick(event) {
  const nudge = event.target.closest('[data-nudge]');
  if (!nudge || !state) return;
  const node = selectedNode(state);
  if (!node) return;
  const delta = Number(nudge.dataset.nudge);
  if (!Number.isFinite(delta)) return;
  recordCurrentLayout();
  state = moveNode(state, node.id, delta, 0);
  renderAll();
  restoreFocus({ kind: 'node', id: node.id });
}

function confirmCurrentView() {
  if (!state) return;
  const focus = captureFocusForHistory();
  const view = state.view;
  state = confirmView(state, view, { now: Date.now(), focus });
  renderAll();
  restoreFocus(focus);
  showToast(`${archiveViewLabel(view)}已确认 rev ${state.confirmations[view].revision}；另一视图确认后可同步。`);
}

function runSync() {
  if (!state) return;
  const result = syncViews(state);
  if (!result.ok) {
    showToast('需要先在画布视图和结构视图中各确认一次结论。');
    return;
  }
  const loser = result.archived[0];
  state = result.state;
  applyDirectionAttribute(state.direction);
  renderAll();
  restoreFocus(state.lastContentFocus);
  showToast(`已同步：${archiveViewLabel(result.winner.view)} rev ${result.winner.revision} 胜出；${archiveViewLabel(loser.view)} rev ${loser.revision} 仅留档。`);
}

function exposeDebugApi() {
  Object.defineProperty(window, 'flowDesigner', {
    configurable: true,
    value: {
      getState: () => (state ? cloneState(state) : null),
      getSkeleton: () => (basePayload ? JSON.parse(JSON.stringify(basePayload)) : null),
      getDirection: () => (state ? state.direction : null),
      setDirection: (direction) => changeDirection(direction),
      toggleDirection: () => {
        if (state) changeDirection(state.direction === 'ltr' ? 'rtl' : 'ltr');
      },
      selectNode: (id) => {
        if (!state) return;
        state = selectNode(state, id, true);
        renderAll();
        restoreFocus({ kind: 'node', id });
      },
      moveNodeBy: (id, logicalDx, logicalDy = 0) => {
        if (!state) return;
        recordCurrentLayout();
        state = moveNode(state, id, logicalDx, logicalDy);
        renderAll();
        restoreFocus({ kind: 'node', id });
        return state ? cloneState(state) : null;
      },
      moveNodeTo: (id, x, y) => {
        if (!state) return;
        recordCurrentLayout();
        state = moveNodeTo(state, id, x, y);
        renderAll();
        restoreFocus({ kind: 'node', id });
        return cloneState(state);
      },
      setView: (view) => changeView(view),
      confirmView: (view) => {
        if (!state) return;
        state = confirmView(state, view || state.view, { now: Date.now(), focus: captureFocusForHistory() });
        renderAll();
        return cloneState(state);
      },
      syncViews: () => {
        if (!state) return { ok: false, reason: 'not-ready' };
        const result = syncViews(state);
        if (result.ok) {
          state = result.state;
          applyDirectionAttribute(state.direction);
          renderAll();
        }
        return {
          ok: result.ok,
          reason: result.reason,
          winner: result.winner,
          archived: result.archived,
          state: cloneState(state),
        };
      },
      undo,
      redo,
      reload: (slow = false) => loadSkeleton(Boolean(slow)),
      logicalRect: (id) => {
        const node = state ? nodeById(state, id) : null;
        return node ? { x: node.x, y: node.y, width: node.width, height: node.height } : null;
      },
      visualRect: (id) => {
        const node = state ? nodeById(state, id) : null;
        return node ? visualRect(node, state.canvas, state.direction) : null;
      },
    },
  });
  document.documentElement.dataset.flowReady = 'true';
}
