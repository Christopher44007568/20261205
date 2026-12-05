// GestureCoordinator：页面中唯一的 Pointer Events 入口。
// 所有 [data-gesture-region] 区域只向协调器声明能力，不各自绑定指针监听，
// 从结构上保证同一个指针事件不会被两个区域重复处理。
// 接管前只记录位移；越过移动阈值后由 kernel.arbitrateGesture 按
// “方向 + 最内层优先”协商胜者，胜者才 setPointerCapture。

import {
  GESTURE_CONFIG,
  dominantAxis,
  arbitrateGesture,
  computeDropIndex,
} from './kernel.js';

export class GestureCoordinator {
  constructor(stageEl, options = {}) {
    this.stage = stageEl;
    this.onEvent = options.onEvent || (() => {});
    this.regionByEl = new Map();
    this.sessions = new Map();
    this.decisions = [];
    this.dispatchCounts = new Map();
    this.totalPointerEvents = 0;
    this.totalRoutedMoves = 0;
    this._bound = false;
  }

  // 发现舞台内全部手势区域并建立能力描述。
  discover() {
    this.regionByEl.clear();
    const els = this.stage.querySelectorAll('[data-gesture-region]');
    let autoIndex = 0;
    for (const el of els) {
      const type = el.dataset.gestureRegion;
      const id = el.dataset.regionId || el.id || `${type}-${autoIndex}`;
      autoIndex += 1;
      const region = {
        id,
        type,
        el,
        panX: type === 'h-tabs' || type === 'h-carousel',
        panY: type === 'v-scroll',
        drag: type === 'drag-list',
      };
      el.dataset.regionId = id;
      this.regionByEl.set(el, region);
    }
    return [...this.regionByEl.values()];
  }

  attach() {
    if (this._bound) return;
    this._bound = true;
    this.stage.addEventListener('pointerdown', (e) => this.handleDown(e));
    this.stage.addEventListener('pointermove', (e) => this.handleMove(e));
    this.stage.addEventListener('pointerup', (e) => this.handleUp(e));
    this.stage.addEventListener('pointercancel', (e) => this.handleCancel(e));
    this.stage.addEventListener('lostpointercapture', (e) => this.handleLostCapture(e));
    window.addEventListener('blur', () => this.cancelAll('window-blur'));
    document.addEventListener('visibilitychange', () => {
      if (document.hidden) this.cancelAll('visibility-hidden');
    });
    window.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') this.cancelAll('escape');
    });
  }

  emit(type, payload) {
    this.onEvent({ type, ...payload });
  }

  // 从事件目标向上收集区域链：最内层在前。
  collectChain(target) {
    const chain = [];
    let node = target instanceof Element ? target : target?.parentElement || null;
    while (node && node !== this.stage.parentElement) {
      const region = this.regionByEl.get(node);
      if (region) chain.push(region);
      node = node.parentElement;
    }
    return chain;
  }

  handleDown(event) {
    if (event.pointerType === 'mouse' && event.button !== 0) return;
    if (event.target.closest?.('[data-gesture-ignore]')) return;
    if (this.sessions.has(event.pointerId)) return;

    const chain = this.collectChain(event.target);
    const itemEl = event.target.closest?.('[data-drag-item]') || null;
    const handleEl = event.target.closest?.('[data-drag-handle]') || null;
    const onDragSurface = Boolean(event.target.closest?.('[data-drag-surface]'));

    const session = {
      pointerId: event.pointerId,
      pointerType: event.pointerType,
      startX: event.clientX,
      startY: event.clientY,
      x: event.clientX,
      y: event.clientY,
      dx: 0,
      dy: 0,
      chain,
      itemEl,
      itemId: itemEl?.dataset.id || null,
      handleEl,
      longPressArmed: false,
      longPressTimer: null,
      owner: null,
      mode: null,
      reason: null,
      decision: null,
      captureEl: null,
      releasing: false,
      pan: null,
      drag: null,
      ended: false,
    };
    this.sessions.set(event.pointerId, session);
    this.totalPointerEvents += 1;
    this.emit('gesture:down', { session: this.sessionSnapshot(session) });

    // 仅在条目本体的拖拽热区（标题/元信息）上启动长按计时；
    // 嵌套轮播内的按压交给方向协商，手柄则走“阈值即拖拽”。
    if (itemEl && onDragSurface && !handleEl) {
      session.longPressTimer = window.setTimeout(() => {
        if (session.owner || session.ended) return;
        const displacement = Math.max(Math.abs(session.dx), Math.abs(session.dy));
        if (displacement <= GESTURE_CONFIG.longPressSlopPx) {
          session.longPressArmed = true;
          itemEl.classList.add('is-long-pressing');
          this.emit('gesture:longpress-armed', { itemId: session.itemId });
        }
      }, GESTURE_CONFIG.longPressMs);
    }
  }

  handleMove(event) {
    this.totalPointerEvents += 1;
    const session = this.sessions.get(event.pointerId);
    if (!session || session.ended) return;

    session.dx = event.clientX - session.startX;
    session.dy = event.clientY - session.startY;

    if (!session.owner) {
      const axis = dominantAxis(session.dx, session.dy);
      if (!axis) return; // 未达阈值：继续观察，不接管
      this.clearLongPress(session);
      const decision = arbitrateGesture({
        axis,
        longPressArmed: session.longPressArmed,
        fromHandle: Boolean(session.handleEl),
        pressItemId: session.itemId,
        candidates: session.chain,
      });
      session.decision = decision;
      this.decisions.push({
        at: Date.now(),
        pointerId: event.pointerId,
        axis,
        dx: Math.round(session.dx),
        dy: Math.round(session.dy),
        ...decision,
      });
      if (this.decisions.length > GESTURE_CONFIG.routingLogLimit) this.decisions.shift();
      this.emit('gesture:decision', { decision, session: this.sessionSnapshot(session) });

      if (decision.mode && decision.ownerId) {
        const region = session.chain.find((candidate) => candidate.id === decision.ownerId);
        if (region) this.takeover(session, event, region, decision);
      } else {
        this.emit('gesture:rejected', { decision });
      }
      return;
    }

    this.routeMove(session, event);
  }

  routeMove(session, event) {
    this.totalRoutedMoves += 1;
    const count = (this.dispatchCounts.get(session.owner.id) || 0) + 1;
    this.dispatchCounts.set(session.owner.id, count);
    if (session.mode === 'pan') this.panMove(session, event);
    else if (session.mode === 'drag') this.dragMove(session, event);
    session.x = event.clientX;
    session.y = event.clientY;
    this.emit('gesture:move', {
      ownerId: session.owner.id,
      mode: session.mode,
      count,
      dx: Math.round(session.dx),
      dy: Math.round(session.dy),
    });
  }

  takeover(session, event, region, decision) {
    session.owner = region;
    session.mode = decision.mode;
    session.reason = decision.reason;
    try {
      region.el.setPointerCapture(event.pointerId);
      session.captureEl = region.el;
    } catch (error) {
      this.emit('gesture:capture-error', { ownerId: region.id, error: String(error) });
    }
    this.stage.dataset.gestureActive = region.id;
    this.stage.dataset.gestureMode = decision.mode;
    this.stage.dataset.gestureReason = decision.reason;

    if (decision.mode === 'pan') this.panStart(session);
    else this.dragStart(session, event);

    this.emit('gesture:takeover', {
      ownerId: region.id,
      mode: decision.mode,
      reason: decision.reason,
      decision,
      session: this.sessionSnapshot(session),
    });
    // 接管当次移动立即路由一次，避免首个越阈位移丢失。
    this.routeMove(session, event);
  }

  handleUp(event) {
    const session = this.sessions.get(event.pointerId);
    if (!session) return;
    this.finishSession(session, event, false);
  }

  handleCancel(event) {
    const session = this.sessions.get(event.pointerId);
    if (!session) return;
    this.finishSession(session, event, true);
  }

  handleLostCapture(event) {
    const session = this.sessions.get(event.pointerId);
    if (!session || session.ended || session.releasing) return;
    // 触摸指针在 pointerdown 时会对原始目标建立隐式捕获；胜者随后
    // setPointerCapture 到区域元素时，原始目标会收到 lostpointercapture，
    // 这是正常的捕获转移而非系统抢占。只有“我方显式捕获的元素”丢失捕获，
    // 才按系统抢占处理并恢复原状态。
    if (session.captureEl && event.target !== session.captureEl) return;
    this.finishSession(session, event, true);
  }

  finishSession(session, event, cancelled) {
    if (session.ended) return;
    session.ended = true;
    this.clearLongPress(session);

    let result = null;
    if (session.owner) {
      if (cancelled) result = this.cancelGesture(session);
      else result = this.commitGesture(session, event);

      session.releasing = true;
      try {
        if (session.captureEl && session.captureEl.hasPointerCapture?.(session.pointerId)) {
          session.captureEl.releasePointerCapture(session.pointerId);
        }
      } catch (_) { /* 捕获可能已被系统回收 */ }
      session.releasing = false;
    }

    this.sessions.delete(session.pointerId);
    if (this.sessions.size === 0) {
      delete this.stage.dataset.gestureActive;
      delete this.stage.dataset.gestureMode;
      delete this.stage.dataset.gestureReason;
    }
    this.emit('gesture:end', {
      pointerId: session.pointerId,
      cancelled,
      mode: session.mode,
      ownerId: session.owner?.id || null,
      reason: session.reason,
      result,
    });
  }

  cancelAll(reason) {
    for (const session of [...this.sessions.values()]) {
      this.finishSession(session, { pointerId: session.pointerId }, true);
    }
    this.emit('gesture:cancel-all', { reason });
  }

  clearLongPress(session) {
    if (session.longPressTimer !== null) {
      window.clearTimeout(session.longPressTimer);
      session.longPressTimer = null;
    }
    session.itemEl?.classList.remove('is-long-pressing');
  }

  sessionSnapshot(session) {
    return {
      pointerId: session.pointerId,
      pointerType: session.pointerType,
      itemId: session.itemId,
      chain: session.chain.map((r) => r.id),
      longPressArmed: session.longPressArmed,
      ownerId: session.owner?.id || null,
      mode: session.mode,
      reason: session.reason,
      dx: Math.round(session.dx),
      dy: Math.round(session.dy),
    };
  }

  getDebugState() {
    return {
      regionIds: [...this.regionByEl.keys()].map((el) => el.dataset.regionId),
      activeSessions: [...this.sessions.values()].map((s) => this.sessionSnapshot(s)),
      decisions: this.decisions.slice(-12),
      dispatchCounts: Object.fromEntries(this.dispatchCounts),
      totalPointerEvents: this.totalPointerEvents,
      totalRoutedMoves: this.totalRoutedMoves,
      stageActive: this.stage.dataset.gestureActive || null,
    };
  }

  // ---- 平移控制器：1:1 跟随指针，取消时回滚到手势起点 ----
  panStart(session) {
    const axis = session.decision?.axis || (session.owner.panX ? 'x' : 'y');
    session.pan = {
      axis,
      startScrollLeft: session.owner.el.scrollLeft,
      startScrollTop: session.owner.el.scrollTop,
    };
  }

  panMove(session) {
    const pan = session.pan;
    const el = session.owner.el;
    if (!pan) return;
    if (pan.axis === 'x') el.scrollLeft = pan.startScrollLeft - session.dx;
    else el.scrollTop = pan.startScrollTop - session.dy;
  }

  commitGesture(session) {
    if (session.mode === 'pan') {
      return {
        kind: 'pan',
        axis: session.pan?.axis || null,
        scrollLeft: session.owner.el.scrollLeft,
        scrollTop: session.owner.el.scrollTop,
      };
    }
    return this.commitDrag(session);
  }

  cancelGesture(session) {
    if (session.mode === 'pan') {
      const pan = session.pan;
      const el = session.owner.el;
      if (pan) {
        if (pan.axis === 'x') el.scrollLeft = pan.startScrollLeft;
        else el.scrollTop = pan.startScrollTop;
      }
      return { kind: 'pan-cancelled', restored: true };
    }
    return this.cancelDrag(session);
  }

  // ---- 长按 / 手柄拖拽控制器：占位符 + 固定跟随，提交或快照恢复 ----
  dragStart(session) {
    const list = session.owner.el;
    const item = session.itemEl;
    if (!list || !item) return;
    const originalOrder = [...list.querySelectorAll('[data-drag-item]')].map((li) => li.dataset.id);
    const rect = item.getBoundingClientRect();

    const placeholder = document.createElement('li');
    placeholder.className = 'drag-placeholder';
    placeholder.setAttribute('aria-hidden', 'true');
    placeholder.style.height = `${Math.round(rect.height)}px`;
    list.insertBefore(placeholder, item);

    item.classList.add('is-dragging');
    item.setAttribute('aria-grabbed', 'true');
    item.style.width = `${Math.round(rect.width)}px`;
    item.style.left = `${rect.left}px`;
    item.style.top = `${rect.top}px`;

    session.drag = {
      list,
      item,
      placeholder,
      originalOrder,
      startRect: rect,
      lastDropIndex: -1,
      fromIndex: originalOrder.indexOf(session.itemId),
    };
    list.dataset.draggingId = session.itemId;
  }

  dragMove(session, event) {
    const drag = session.drag;
    if (!drag) return;
    drag.item.style.left = `${drag.startRect.left + session.dx}px`;
    drag.item.style.top = `${drag.startRect.top + session.dy}px`;

    const rest = [...drag.list.querySelectorAll('[data-drag-item]')].filter((li) => li !== drag.item);
    const rects = rest.map((li) => {
      const rect = li.getBoundingClientRect();
      return { id: li.dataset.id, mid: rect.top + rect.height / 2 };
    });
    const pointerY = event?.clientY ?? drag.startRect.top + session.dy + drag.startRect.height / 2;
    const dropIndex = computeDropIndex(rects, pointerY);
    if (dropIndex !== drag.lastDropIndex) {
      const reference = rest[dropIndex] || null;
      drag.list.insertBefore(drag.placeholder, reference);
      drag.lastDropIndex = dropIndex;
    }
  }

  commitDrag(session) {
    const drag = session.drag;
    if (!drag) return null;
    const { list, item, placeholder } = drag;
    list.insertBefore(item, placeholder);
    placeholder.remove();
    this.clearDragVisual(drag);
    delete list.dataset.draggingId;
    const order = [...list.querySelectorAll('[data-drag-item]')].map((li) => li.dataset.id);
    return {
      kind: 'drag',
      id: session.itemId,
      order,
      fromIndex: drag.fromIndex,
      toIndex: order.indexOf(session.itemId),
    };
  }

  cancelDrag(session) {
    const drag = session.drag;
    if (!drag) return null;
    const { list, item, placeholder, originalOrder } = drag;
    placeholder.remove();
    const byId = new Map(
      [...list.querySelectorAll('[data-drag-item]')].map((li) => [li.dataset.id, li]),
    );
    for (const id of originalOrder) {
      const node = byId.get(id);
      if (node) list.appendChild(node);
    }
    this.clearDragVisual(drag);
    delete list.dataset.draggingId;
    return { kind: 'drag-cancelled', id: session.itemId, order: originalOrder.slice(), restored: true };
  }

  clearDragVisual(drag) {
    drag.item.classList.remove('is-dragging', 'is-long-pressing');
    drag.item.setAttribute('aria-grabbed', 'false');
    drag.item.style.left = '';
    drag.item.style.top = '';
    drag.item.style.width = '';
    drag.item.style.transform = '';
  }
}
