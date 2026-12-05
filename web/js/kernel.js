// 指针手势冲突协调器 —— 纯逻辑内核（无 DOM 依赖，可被 node:test 直接导入）。
// 浏览器中通过 ES module 加载，并挂到 window.GestureKernel 供调试。

export const GESTURE_CONFIG = Object.freeze({
  moveThresholdPx: 8,      // 移动阈值：越过之后才允许接管手势
  longPressMs: 420,        // 长按判定时长
  longPressSlopPx: 10,     // 长按等待期间允许的最大位移
  routingLogLimit: 40,
  coordLogLimit: 80,
});

export function clamp(value, min, max) {
  if (Number.isNaN(value)) return min;
  return Math.min(max, Math.max(min, value));
}

// 根据累计位移判断主导轴；未达到移动阈值时返回 null（此时不接管）。
export function dominantAxis(dx, dy, threshold = GESTURE_CONFIG.moveThresholdPx) {
  const ax = Math.abs(dx);
  const ay = Math.abs(dy);
  if (Math.max(ax, ay) < threshold) return null;
  return ax >= ay ? 'x' : 'y';
}

// 方向协商：candidates 必须按“最内层 -> 最外层”排序。
// 仅声明 panX / panY 的区域可作为平移接管者；drag 区域不参与普通平移仲裁。
export function negotiatePan(candidates, axis) {
  for (const candidate of candidates) {
    if (axis === 'x' && candidate.panX) return candidate;
    if (axis === 'y' && candidate.panY) return candidate;
  }
  return null;
}

// 统一接管仲裁。返回 { mode, ownerId, reason, axis, trace }。
// 优先级：已触发的长按拖拽 > 显式拖拽手柄 > 方向+层级平移协商。
export function arbitrateGesture({ axis, longPressArmed = false, fromHandle = false, pressItemId = null, candidates = [] }) {
  const trace = candidates.map((candidate) => ({
    id: candidate.id,
    type: candidate.type || null,
    panX: Boolean(candidate.panX),
    panY: Boolean(candidate.panY),
    drag: Boolean(candidate.drag),
  }));

  if (longPressArmed && pressItemId) {
    const owner = candidates.find((candidate) => candidate.drag);
    if (owner) {
      return { mode: 'drag', ownerId: owner.id, reason: 'long-press', axis: axis || 'y', trace };
    }
  }

  if (fromHandle && pressItemId) {
    const owner = candidates.find((candidate) => candidate.drag);
    if (owner) {
      return { mode: 'drag', ownerId: owner.id, reason: 'drag-handle', axis: 'y', trace };
    }
  }

  const panOwner = negotiatePan(candidates, axis);
  if (panOwner) {
    return { mode: 'pan', ownerId: panOwner.id, reason: 'axis-hierarchy', axis, trace };
  }

  return { mode: null, ownerId: null, reason: 'no-capable-region', axis, trace };
}

// 稳定身份排序：把 id 移动到目标下标（基于移动前的 ids 数组）。
export function moveItemById(ids, id, targetIndex) {
  const from = ids.indexOf(id);
  if (from < 0) return ids.slice();
  const next = ids.slice();
  const [moved] = next.splice(from, 1);
  const target = clamp(targetIndex, 0, next.length);
  next.splice(target, 0, moved);
  return next;
}

export function moveItemByDelta(ids, id, delta) {
  const from = ids.indexOf(id);
  if (from < 0) return ids.slice();
  return moveItemById(ids, id, from + delta);
}

// 根据指针纵坐标与各项矩形（含 mid）计算插入位置 0..n。
export function computeDropIndex(rects, pointerY) {
  for (let index = 0; index < rects.length; index += 1) {
    if (pointerY < rects[index].mid) return index;
  }
  return rects.length;
}

// 关闭安全的会话代际门：协调器关闭或代际过期后，任何回包都必须被忽略。
export class SessionGate {
  constructor() {
    this.runId = 0;
    this.closed = true;
    this.reason = 'not-started';
    this.accepted = 0;
    this.ignored = 0;
  }

  open(reason = 'started') {
    this.runId += 1;
    this.closed = false;
    this.reason = reason;
    return this.runId;
  }

  close(reason = 'closed') {
    this.closed = true;
    this.reason = reason;
    return this.runId;
  }

  isCurrent(runId) {
    return runId === this.runId;
  }

  // 返回 true 表示回包仍属于当前未关闭的会话；否则调用方必须丢弃。
  accept(runId) {
    const accepted = !this.closed && runId === this.runId;
    if (accepted) this.accepted += 1;
    else this.ignored += 1;
    return accepted;
  }

  snapshot() {
    return {
      runId: this.runId,
      closed: this.closed,
      reason: this.reason,
      accepted: this.accepted,
      ignored: this.ignored,
    };
  }
}

export function formatProxyMeta(meta) {
  if (!meta) return '无代理记录';
  const lines = [
    `proxy: max=${meta.maxAttempts} attempts=${meta.attempts} retried=${meta.retried} upstream=${meta.upstream}`,
    ...(meta.attemptLog || []).map((a) =>
      `  #${a.attempt} -> ${a.status || 'NETWORK'} ${a.ms}ms${a.error ? ` ${a.error}` : ''}`),
  ];
  return lines.join('\n');
}

if (typeof window !== 'undefined') {
  window.GestureKernel = {
    GESTURE_CONFIG,
    clamp,
    dominantAxis,
    negotiatePan,
    arbitrateGesture,
    moveItemById,
    moveItemByDelta,
    computeDropIndex,
    SessionGate,
    formatProxyMeta,
  };
}
