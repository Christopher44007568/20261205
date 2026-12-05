// 装配层：渲染样例、连接协调器事件到 UI、维护稳定顺序状态、
// 提供键盘动作与 window.__gestureApp 检视/驱动接口。

import { renderItems, SEED_ITEMS, scrollCarouselTo } from './seed.js';
import { GestureCoordinator } from './coordinator.js';
import { installKeyboard } from './keyboard.js';
import { createCoordinationLab } from './lab.js';
import { moveItemById, moveItemByDelta, clamp } from './kernel.js';

const stage = document.querySelector('[data-gesture-stage]');
const listEl = document.getElementById('drag-list');
const scroller = document.getElementById('vertical-scroller');
const statusBadge = document.querySelector('[data-gesture-status]');
const readout = document.querySelector('[data-negotiation-readout]');
const countersEl = document.querySelector('[data-routing-counters]');
const announcer = document.getElementById('aria-announcer');

const SEED_IDS = SEED_ITEMS.map((item) => item.id);
const state = { orderIds: SEED_IDS.slice(), kbd: null };

function announce(message) {
  announcer.textContent = '';
  window.setTimeout(() => { announcer.textContent = message; }, 0);
}

function setStatus(kind, text) {
  statusBadge.className = `badge badge-${kind}`;
  statusBadge.textContent = text;
}

function itemElements() {
  return [...listEl.querySelectorAll('[data-drag-item]')];
}

function getItemEl(id) {
  return listEl.querySelector(`[data-id="${CSS.escape(id)}"]`);
}

function updateMoveButtons() {
  state.orderIds.forEach((id, index) => {
    const li = getItemEl(id);
    if (!li) return;
    const up = li.querySelector('[data-move-up]');
    const down = li.querySelector('[data-move-down]');
    if (up) up.disabled = index === 0;
    if (down) down.disabled = index === state.orderIds.length - 1;
  });
}

function applyOrder(ids) {
  state.orderIds = ids.slice();
  const byId = new Map(itemElements().map((li) => [li.dataset.id, li]));
  for (const id of ids) {
    const node = byId.get(id);
    if (node) listEl.appendChild(node);
  }
  updateMoveButtons();
}

function renderReadout(decision) {
  const chain = (decision.trace || []).map((t) => {
    const caps = [t.panX ? 'X' : '', t.panY ? 'Y' : '', t.drag ? '拖' : ''].filter(Boolean).join('/') || '?';
    return `${t.id}[${caps}]`;
  }).join(' → ');
  const winner = decision.ownerId ? `<b>${decision.ownerId}</b>` : '无';
  readout.innerHTML = `轴=<strong>${decision.axis || '—'}</strong> · 候选（内→外）${chain} · 胜者=${winner} · 依据=${decision.reason}`;
}

function renderCounters() {
  const debug = coordinator.getDebugState();
  countersEl.innerHTML = Object.entries(debug.dispatchCounts)
    .map(([id, count]) => `<span class="route-chip">${id} <b>${count}</b></span>`)
    .join('');
}

const coordinator = new GestureCoordinator(stage, { onEvent: handleGestureEvent });

renderItems(listEl);
coordinator.discover();
coordinator.attach();
updateMoveButtons();

function handleGestureEvent(event) {
  switch (event.type) {
    case 'gesture:down':
      setStatus('pending', `按下 ${event.session.itemId || event.session.chain[0] || '舞台'} · 未达阈值`);
      break;
    case 'gesture:longpress-armed':
      setStatus('drag', `长按已武装 ${event.itemId} · 越 8px 即接管`);
      readout.textContent = `长按计时达成（420ms 内位移 ≤10px）：${event.itemId} 已武装，等待移动阈值后拖拽接管。`;
      break;
    case 'gesture:decision':
      renderReadout(event.decision);
      if (!event.decision.mode) setStatus('idle', '该方向无匹配区域，手势不接管');
      break;
    case 'gesture:takeover':
      renderReadout(event.decision);
      if (event.mode === 'pan' && event.decision.axis === 'x') {
        setStatus('pan-x', `横向接管 · ${event.ownerId}`);
      } else if (event.mode === 'pan') {
        setStatus('pan-y', `纵向接管 · ${event.ownerId}`);
      } else {
        setStatus('drag', `拖拽接管 · ${event.session.itemId}（${event.reason}）`);
        announce(`开始拖拽 ${event.session.itemId}`);
      }
      break;
    case 'gesture:move':
      renderCounters();
      break;
    case 'gesture:end':
      renderCounters();
      handleGestureEnd(event);
      break;
    case 'gesture:cancel-all':
      setStatus('cancel', `全部手势取消：${event.reason}`);
      break;
    default:
      break;
  }
}

function handleGestureEnd(event) {
  const result = event.result;
  if (result?.kind === 'drag') {
    applyOrder(result.order);
    setStatus('idle', `拖拽提交 · ${result.id} → 第 ${result.toIndex + 1} 位`);
    announce(`拖拽结束，${result.id} 位于第 ${result.toIndex + 1} 位，捕获已清理`);
  } else if (result?.kind === 'drag-cancelled') {
    applyOrder(result.order);
    setStatus('cancel', '拖拽已取消 · 顺序恢复');
    announce('指针取消或被系统抢占，列表顺序已恢复');
  } else if (result?.kind === 'pan-cancelled') {
    setStatus('cancel', '平移被取消 · 滚动位置恢复');
    announce('指针被取消，滚动位置已恢复到手势起点');
  } else if (result?.kind === 'pan') {
    setStatus('idle', `${result.axis === 'x' ? '横向滑动' : '纵向滚动'}结束 · 捕获已释放`);
  } else {
    setStatus('idle', '空闲');
  }
}

// 鼠标 / 键盘等价的上移、下移按钮。
listEl.addEventListener('click', (event) => {
  const up = event.target.closest('[data-move-up]');
  const down = event.target.closest('[data-move-down]');
  if (up) {
    applyOrder(moveItemByDelta(state.orderIds, up.dataset.moveUp, -1));
    announce(`${up.dataset.moveUp} 已上移一位`);
  } else if (down) {
    applyOrder(moveItemByDelta(state.orderIds, down.dataset.moveDown, 1));
    announce(`${down.dataset.moveDown} 已下移一位`);
  }
});

// 顶部标签条选择与 roving tabindex。
const tabStrip = document.getElementById('tab-strip');
function selectTab(tab, focus = false) {
  tabStrip.querySelectorAll('.tab').forEach((candidate) => {
    const selected = candidate === tab;
    candidate.classList.toggle('is-selected', selected);
    candidate.setAttribute('aria-selected', String(selected));
    candidate.tabIndex = selected ? 0 : -1;
  });
  if (focus) {
    tab.focus();
    tab.scrollIntoView({ inline: 'nearest', block: 'nearest' });
  }
}
tabStrip.addEventListener('click', (event) => {
  const tab = event.target.closest('.tab');
  if (tab) selectTab(tab);
});
tabStrip.querySelectorAll('.tab').forEach((tab) => {
  tab.tabIndex = tab.classList.contains('is-selected') ? 0 : -1;
});
const actions = {
  keyboardDragActive: () => Boolean(state.kbd),
  kbdBegin(itemEl) {
    const id = itemEl.dataset.id;
    state.kbd = { id, originalOrder: state.orderIds.slice(), el: itemEl };
    itemEl.classList.add('is-kbd-dragging');
    itemEl.setAttribute('aria-grabbed', 'true');
    setStatus('drag', `键盘拖拽 ${id} · ↑↓ 移动`);
    announce(`已拾起 ${id}：方向键移动，Home/End 到首尾，回车放下，Esc 取消`);
  },
  kbdMove(delta) {
    const kbd = state.kbd;
    if (!kbd) return;
    applyOrder(moveItemByDelta(state.orderIds, kbd.id, delta));
    getItemEl(kbd.id)?.focus();
    announce(`${kbd.id} 现在位于第 ${state.orderIds.indexOf(kbd.id) + 1} 位`);
  },
  kbdJump(where) {
    const kbd = state.kbd;
    if (!kbd) return;
    const target = where === 'end' ? state.orderIds.length - 1 : 0;
    applyOrder(moveItemById(state.orderIds, kbd.id, target));
    getItemEl(kbd.id)?.focus();
    announce(`${kbd.id} 现在位于第 ${state.orderIds.indexOf(kbd.id) + 1} 位`);
  },
  kbdCommit() {
    const kbd = state.kbd;
    if (!kbd) return;
    const el = getItemEl(kbd.id);
    el?.classList.remove('is-kbd-dragging');
    el?.setAttribute('aria-grabbed', 'false');
    state.kbd = null;
    el?.focus();
    setStatus('idle', `键盘拖拽提交 · ${kbd.id}`);
    announce(`已放下 ${kbd.id}，排序完成`);
  },
  kbdCancel() {
    const kbd = state.kbd;
    if (!kbd) return;
    applyOrder(kbd.originalOrder);
    const el = getItemEl(kbd.id);
    el?.classList.remove('is-kbd-dragging');
    el?.setAttribute('aria-grabbed', 'false');
    state.kbd = null;
    setStatus('cancel', '键盘拖拽取消 · 顺序恢复');
    announce('已取消键盘拖拽，顺序恢复');
    el?.focus();
  },
  focusNeighborItem(item, delta) {
    const index = state.orderIds.indexOf(item.dataset.id);
    this.focusItemIndex(clamp(index + delta, 0, state.orderIds.length - 1));
  },
  focusItemIndex(index) {
    const id = state.orderIds[clamp(index, 0, state.orderIds.length - 1)];
    const el = getItemEl(id);
    if (!el) return;
    itemElements().forEach((li) => { li.tabIndex = li === el ? 0 : -1; });
    el.focus();
    el.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
  },
  itemCount: () => state.orderIds.length,
  moveItemImmediate(id, delta) {
    applyOrder(moveItemByDelta(state.orderIds, id, delta));
    announce(`${id} 已${delta < 0 ? '上' : '下'}移一位`);
  },
  carouselKey(track, key) {
    if (key === 'ArrowLeft') scrollCarouselTo(track, -1);
    else if (key === 'ArrowRight') scrollCarouselTo(track, 1);
    else if (key === 'Home') scrollCarouselTo(track, 'start');
    else scrollCarouselTo(track, 'end');
  },
  tabKey(tab, key) {
    const tabs = [...tabStrip.querySelectorAll('.tab')];
    let index = tabs.indexOf(tab);
    if (key === 'Home') index = 0;
    else if (key === 'End') index = tabs.length - 1;
    else index = clamp(index + (key === 'ArrowRight' ? 1 : -1), 0, tabs.length - 1);
    selectTab(tabs[index], true);
  },
  scrollerKey(key) {
    if (key === 'ArrowUp') scroller.scrollBy({ top: -120, behavior: 'smooth' });
    else if (key === 'ArrowDown') scroller.scrollBy({ top: 120, behavior: 'smooth' });
    else if (key === 'PageUp') scroller.scrollBy({ top: -scroller.clientHeight * 0.9, behavior: 'smooth' });
    else if (key === 'PageDown' || key === ' ') scroller.scrollBy({ top: scroller.clientHeight * 0.9, behavior: 'smooth' });
    else if (key === 'Home') scroller.scrollTo({ top: 0, behavior: 'smooth' });
    else if (key === 'End') scroller.scrollTo({ top: scroller.scrollHeight, behavior: 'smooth' });
  },
};

installKeyboard(stage, actions);

function resetStage() {
  coordinator.cancelAll('reset');
  state.kbd = null;
  listEl.querySelectorAll('.drag-placeholder').forEach((node) => node.remove());
  listEl.querySelectorAll('.drag-item').forEach((li) => {
    li.classList.remove('is-dragging', 'is-kbd-dragging', 'is-long-pressing');
    li.setAttribute('aria-grabbed', 'false');
    li.style.left = '';
    li.style.top = '';
    li.style.width = '';
    li.style.transform = '';
    li.tabIndex = li.dataset.id === SEED_IDS[0] ? 0 : -1;
  });
  applyOrder(SEED_IDS.slice());
  stage.querySelectorAll('[data-gesture-region]').forEach((el) => {
    el.scrollLeft = 0;
    el.scrollTop = 0;
  });
  coordinator.decisions.length = 0;
  coordinator.dispatchCounts.clear();
  coordinator.totalRoutedMoves = 0;
  countersEl.innerHTML = '';
  readout.innerHTML = '尚未发生手势协商：pointerdown 仅记录起点，位移超过 <strong>8px</strong> 后才仲裁。';
  setStatus('idle', '空闲');
}

const lab = createCoordinationLab({
  announce,
  resetStage,
  onCoordinatorClosed: ({ reason }) => setStatus('cancel', `协调器关闭 · ${reason}`),
});
lab.init();

window.__gestureApp = {
  version: '1.0.0',
  kernel: window.GestureKernel,
  coordinator,
  lab,
  state,
  SEED_IDS: SEED_IDS.slice(),
  getOrder: () => state.orderIds.slice(),
  resetStage,
  focusItemIndex: actions.focusItemIndex.bind(actions),
  selectTab,
  runScenario: (options) => lab.start(options),
  sendLatePacket: (options) => lab.sendLatePacket(options),
};
window.PointerGesture = window.__gestureApp;

setStatus('idle', '空闲');
