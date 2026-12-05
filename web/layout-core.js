// 容器查询卡片编排器的纯逻辑内核。
// 这里只使用容器自身宽度；仓库中不允许出现 window.matchMedia / 全局断点。

export const LAYOUT_POLICY = Object.freeze({
  compactMaxWidth: 560,
  standardMaxWidth: 920,
  modes: Object.freeze(["compact", "standard", "multi"]),
  columns: Object.freeze({ compact: 1, standard: 2, multi: 3 }),
});

export const DENSITIES = Object.freeze({
  spacious: Object.freeze({ label: "宽松", gap: 22, padding: 22, title: 21, radius: 22 }),
  comfortable: Object.freeze({ label: "舒适", gap: 16, padding: 18, title: 19, radius: 18 }),
  dense: Object.freeze({ label: "密集", gap: 10, padding: 13, title: 17, radius: 14 }),
});

export function clamp(value, min, max) {
  return Math.min(max, Math.max(min, value));
}

export function resolveLayout(containerWidth, policy = LAYOUT_POLICY) {
  const width = Number.isFinite(Number(containerWidth)) ? Number(containerWidth) : 0;
  if (width < policy.compactMaxWidth) return "compact";
  if (width < policy.standardMaxWidth) return "standard";
  return "multi";
}

export function columnsForLayout(layout, policy = LAYOUT_POLICY) {
  return policy.columns[layout] ?? 1;
}

export function isLayout(value) {
  return LAYOUT_POLICY.modes.includes(value);
}

// 单调代际门：迟到的尺寸回调、字体/图片重测或旧目标响应都必须先校验代际。
export class GenerationGate {
  constructor(initial = 0) {
    this.seq = initial;
    this.current = initial;
  }

  next() {
    this.current = ++this.seq;
    return this.current;
  }

  isCurrent(token) {
    return token === this.current;
  }

  stale(token) {
    return !this.isCurrent(token);
  }
}

export function deepFreeze(value) {
  if (value && typeof value === "object" && !Object.isFrozen(value)) {
    Object.freeze(value);
    for (const key of Object.keys(value)) {
      deepFreeze(value[key]);
    }
  }
  return value;
}

// 在切换列数前选择距离滚动视口顶部最近的可见卡片。
// rects 使用 getBoundingClientRect 的视口坐标，viewport 是滚动容器的视口矩形。
export function findNearestVisibleCard(rects, viewport, preferredTopInset = 16) {
  if (!Array.isArray(rects) || rects.length === 0) return null;
  const anchorLine = viewport.top + preferredTopInset;
  let best = null;
  let bestScore = Number.POSITIVE_INFINITY;

  for (const rect of rects) {
    const visible = rect.bottom > viewport.top && rect.top < viewport.bottom;
    const distanceToLine = Math.abs(rect.top - anchorLine);
    const outsideDistance = Math.max(0, viewport.top - rect.bottom, rect.top - viewport.bottom);
    const score = visible ? distanceToLine : 100000 + outsideDistance;
    if (score < bestScore) {
      bestScore = score;
      best = rect;
    }
  }
  return best;
}

// 用同一稳定卡片在新旧布局中的相对视口偏移计算新的 scrollTop。
export function computeScrollRestore({
  anchorDeltaTop,
  cardRect,
  scrollerRect,
  currentScrollTop,
  maxScrollTop = Number.MAX_SAFE_INTEGER,
}) {
  const currentDeltaTop = cardRect.top - scrollerRect.top;
  const next = currentScrollTop + (currentDeltaTop - anchorDeltaTop);
  return clamp(Math.round(next), 0, Math.max(0, Math.floor(maxScrollTop)));
}

// 网格键盘导航：DOM 顺序即业务顺序，列数来自当前容器布局。
export function nextKeyboardCardId(cardIds, currentId, key, columns) {
  if (!Array.isArray(cardIds) || cardIds.length === 0) return null;
  const columnsCount = Math.max(1, Math.floor(Number(columns) || 1));
  const index = Math.max(0, cardIds.indexOf(currentId));
  let nextIndex = index;

  switch (key) {
    case "ArrowRight":
      nextIndex = Math.min(cardIds.length - 1, index + 1);
      break;
    case "ArrowLeft":
      nextIndex = Math.max(0, index - 1);
      break;
    case "ArrowDown":
      nextIndex = Math.min(cardIds.length - 1, index + columnsCount);
      break;
    case "ArrowUp":
      nextIndex = Math.max(0, index - columnsCount);
      break;
    case "Home":
      nextIndex = 0;
      break;
    case "End":
      nextIndex = cardIds.length - 1;
      break;
    default:
      return currentId;
  }
  return cardIds[nextIndex] ?? currentId;
}

export function sameCardIdentity(a, b) {
  return Boolean(a) && Boolean(b) && String(a) === String(b);
}
