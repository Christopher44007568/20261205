// layout-core.js — 纯逻辑内核（无 DOM / 无网络）。
// 负责：Grid 布局模型、grid-template CSS 生成、冲突检测、安全回退配置、
// 几何线位计算、选择暂存。浏览器与 node:test 共用同一实现。

export const SCHEMA = "grid-area-editor/v1";
export const FLOW_ID = "grid-region-flow";

export const DEFAULT_GAP = 12;
export const TRACK_MIN_LIMIT = 40;
export const TRACK_MAX_LIMIT = 1400;

export const CONFLICT_CODES = Object.freeze({
  AREA_OVERLAP: "AREA_OVERLAP",
  SPAN_OUT_OF_BOUNDS: "SPAN_OUT_OF_BOUNDS",
  TRACK_MIN_SIZE: "TRACK_MIN_SIZE",
  AREA_MIN_SIZE: "AREA_MIN_SIZE",
});

let idSequence = 0;
export function nextId(prefix) {
  idSequence += 1;
  return `${prefix}-${Date.now().toString(36)}-${idSequence}`;
}

export function cloneLayout(layout) {
  return JSON.parse(JSON.stringify(layout));
}

export function clamp(value, min, max) {
  return Math.min(max, Math.max(min, value));
}

export function round1(value) {
  return Math.round(value * 10) / 10;
}

// 轨道的 CSS 尺寸片段：px 固定轨道输出 `Npx`；fr 轨道带最小尺寸时输出
// `minmax(minPx, Nfr)`，保证生成的配置自带最小尺寸保护。
export function trackSizeCSS(track) {
  const value = round1(Number(track.value) || 0);
  if (track.unit === "fr") {
    const min = Math.round(Number(track.min) || 0);
    return min > 0 ? `minmax(${min}px, ${value}fr)` : `${value}fr`;
  }
  return `${Math.round(value)}px`;
}

export function gridTemplateColumnsCSS(layout) {
  return layout.columns.map(trackSizeCSS).join(" ");
}

export function gridTemplateRowsCSS(layout) {
  return layout.rows.map(trackSizeCSS).join(" ");
}

export function areaPlacementCSS(area) {
  return [
    `grid-column: ${area.colStart} / ${area.colEnd};`,
    `grid-row: ${area.rowStart} / ${area.rowEnd};`,
  ].map((line) => `  ${line}`).join("\n");
}

export function areaClassName(area) {
  return `area-${String(area.name).replace(/[^a-zA-Z0-9-_]+/g, "-").replace(/^-+|-+$/g, "") || area.id}`;
}

// 生成与预览同源的样式表：画布直接注入这段 CSS，代码面板展示同一段文本，
// 因此“生成的 CSS 与预览一致”由构造保证。
export function generateCSS(layout, options = {}) {
  const rootSelector = options.rootSelector || ".grid-canvas";
  const includeAreasMap = options.includeAreasMap !== false;
  const areaClass = options.areaClass || areaClassName;
  const placement = options.placement === "names" ? "names" : "lines";
  const lines = [];
  lines.push(`/* ${SCHEMA} · 由 Grid 区域编辑器生成 */`);
  lines.push(`${rootSelector} {`);
  lines.push(`  display: grid;`);
  lines.push(`  grid-template-columns: ${gridTemplateColumnsCSS(layout)};`);
  lines.push(`  grid-template-rows: ${gridTemplateRowsCSS(layout)};`);
  lines.push(`  gap: ${Math.round(layout.gap)}px;`);
  if (placement === "names" || (includeAreasMap && isRectangularAreaMap(layout))) {
    lines.push(`  grid-template-areas:`);
    for (let r = 0; r < layout.rows.length; r += 1) {
      lines.push(`    ${areaMapRow(layout, r)};`);
    }
  }
  lines.push(`}`);
  lines.push("");
  for (const area of layout.areas) {
    lines.push(`${rootSelector} > .${areaClass(area)} {`);
    if (placement === "names" && isRectangularAreaMap(layout)) {
      lines.push(`  grid-area: ${cssAreaToken(area.name)};`);
    } else {
      lines.push(areaPlacementCSS(area));
    }
    if (area.minWidth > 0) lines.push(`  min-width: ${Math.round(area.minWidth)}px;`);
    if (area.minHeight > 0) lines.push(`  min-height: ${Math.round(area.minHeight)}px;`);
    lines.push(`}`);
    lines.push("");
  }
  return lines.join("\n");
}

// 仅当每个网格单元格都被恰好一个区域覆盖、且每个区域占矩形时，
// grid-template-areas 命名图才合法。
export function isRectangularAreaMap(layout) {
  const cells = new Map();
  for (const area of layout.areas) {
    if (!spanInBounds(area, layout)) return false;
    for (let c = area.colStart - 1; c < area.colEnd - 1; c += 1) {
      for (let r = area.rowStart - 1; r < area.rowEnd - 1; r += 1) {
        const key = `${c}:${r}`;
        if (cells.has(key)) return false;
        cells.set(key, area);
      }
    }
  }
  const total = layout.columns.length * layout.rows.length;
  return cells.size === total;
}

export function areaMapRow(layout, rowIndex) {
  const tokens = [];
  for (let c = 0; c < layout.columns.length; c += 1) {
    const owner = layout.areas.find(
      (a) => spanInBounds(a, layout) && c + 1 >= a.colStart && c + 1 < a.colEnd &&
        rowIndex + 1 >= a.rowStart && rowIndex + 1 < a.rowEnd,
    );
    tokens.push(owner ? cssAreaToken(owner.name) : ".");
  }
  return `"${tokens.join(" ")}"`;
}

// 区域跨度是否落在轨道线范围内（线号 1 .. 轨道数+1，且起点严格小于终点）。
export function spanInBounds(area, layout) {
  const maxColLine = layout.columns.length + 1;
  const maxRowLine = layout.rows.length + 1;
  return Number.isInteger(area.colStart) && Number.isInteger(area.colEnd) &&
    Number.isInteger(area.rowStart) && Number.isInteger(area.rowEnd) &&
    area.colStart >= 1 && area.colEnd <= maxColLine && area.colStart < area.colEnd &&
    area.rowStart >= 1 && area.rowEnd <= maxRowLine && area.rowStart < area.rowEnd;
}

export function spanCounts(area) {
  return {
    colCount: Math.max(0, area.colEnd - area.colStart),
    rowCount: Math.max(0, area.rowEnd - area.rowStart),
  };
}

// 各轨道“末端边界”的累计位置（CSS 像素，相对于网格内容盒左上角）：
// positions[0] = 0；positions[i+1] = 已累计轨道尺寸与 gap 后的第 i 条轨道末端。
// 视图中的跨度吸附以 DOM 实测为准，此函数供内核测试与无 DOM 场景使用。
export function linePositions(tracks, gap) {
  const positions = [0];
  let cursor = 0;
  for (let i = 0; i < tracks.length; i += 1) {
    cursor += trackPixelSize(tracks[i]);
    positions.push(round1(cursor));
    cursor += gap;
  }
  return positions;
}

// 轨道在预览中的实际像素尺寸：px 轨道取 value；fr 轨道在固定设计宽度下
// 没有容器宽度信息，几何测量一律以 DOM 实测为准，这里仅用于冲突保守估算。
export function trackPixelSize(track) {
  if (track.unit === "fr") return Math.max(Number(track.min) || 0, 1);
  return Math.max(0, Number(track.value) || 0);
}

// 一个区域跨度占用的最小/实际像素尺寸（含跨度内部的 gap）。
export function spanPixelSize(layout, axis, startLine, endLine) {
  const tracks = axis === "column" ? layout.columns : layout.rows;
  const startIndex = startLine - 1;
  const endIndex = endLine - 1; // exclusive cell index
  let total = 0;
  let count = 0;
  for (let i = startIndex; i < endIndex && i < tracks.length; i += 1) {
    total += trackPixelSize(tracks[i]);
    count += 1;
  }
  if (count > 1) total += layout.gap * (count - 1);
  return round1(total);
}

// 初始正式布局：经典五区（页眉 / 侧栏 / 主内容 / 辅助栏 / 页脚），
// 4 列 × 3 行，天然无重叠且满足最小尺寸。与 Go 端种子第 1 轮保持一致。
export function createDefaultLayout() {
  return {
    gap: DEFAULT_GAP,
    columns: [
      { id: "col-1", value: 200, unit: "px", min: 120, max: TRACK_MAX_LIMIT },
      { id: "col-2", value: 168, unit: "px", min: 96, max: TRACK_MAX_LIMIT },
      { id: "col-3", value: 200, unit: "px", min: 120, max: TRACK_MAX_LIMIT },
      { id: "col-4", value: 168, unit: "px", min: 96, max: TRACK_MAX_LIMIT },
    ],
    rows: [
      { id: "row-1", value: 88, unit: "px", min: 64, max: TRACK_MAX_LIMIT },
      { id: "row-2", value: 190, unit: "px", min: 120, max: TRACK_MAX_LIMIT },
      { id: "row-3", value: 84, unit: "px", min: 64, max: TRACK_MAX_LIMIT },
    ],
    areas: [
      {
        id: "area-header", name: "header", label: "页眉 Header", tone: "indigo",
        colStart: 1, colEnd: 5, rowStart: 1, rowEnd: 2,
        minWidth: 480, minHeight: 72,
      },
      {
        id: "area-sidebar", name: "sidebar", label: "侧栏 Sidebar", tone: "teal",
        colStart: 1, colEnd: 2, rowStart: 2, rowEnd: 3,
        minWidth: 160, minHeight: 120,
      },
      {
        id: "area-main", name: "main", label: "主内容 Main", tone: "amber",
        colStart: 2, colEnd: 4, rowStart: 2, rowEnd: 3,
        minWidth: 280, minHeight: 160,
      },
      {
        id: "area-aside", name: "aside", label: "辅助栏 Aside", tone: "rose",
        colStart: 4, colEnd: 5, rowStart: 2, rowEnd: 3,
        minWidth: 140, minHeight: 120,
      },
      {
        id: "area-footer", name: "footer", label: "页脚 Footer", tone: "slate",
        colStart: 1, colEnd: 5, rowStart: 3, rowEnd: 4,
        minWidth: 480, minHeight: 64,
      },
    ],
  };
}

function conflict(kind, payload) {
  return { code: kind, severity: "error", ...payload };
}

// 完整冲突分析：越界跨度、区域重叠（给出具体单元格与区域对）、
// 轨道最小尺寸不足、区域内容最小尺寸不足。
export function analyzeLayout(layout) {
  const conflicts = [];
  const overlapPairs = [];
  const occupancy = new Map();

  for (const area of layout.areas) {
    if (!spanInBounds(area, layout)) {
      conflicts.push(conflict(CONFLICT_CODES.SPAN_OUT_OF_BOUNDS, {
        areaId: area.id, areaName: area.name,
        message: `区域「${area.label || area.name}」跨度越界：列线 ${area.colStart}/${area.colEnd}、行线 ${area.rowStart}/${area.rowEnd}，但网格只有 ${layout.columns.length} 列、${layout.rows.length} 行（合法线号 1–${layout.columns.length + 1} / 1–${layout.rows.length + 1}）。`,
        detail: { colStart: area.colStart, colEnd: area.colEnd, rowStart: area.rowStart, rowEnd: area.rowEnd, columns: layout.columns.length, rows: layout.rows.length },
      }));
      continue;
    }
    for (let c = area.colStart - 1; c < area.colEnd - 1; c += 1) {
      for (let r = area.rowStart - 1; r < area.rowEnd - 1; r += 1) {
        const key = `${c}:${r}`;
        if (!occupancy.has(key)) occupancy.set(key, []);
        occupancy.get(key).push(area);
      }
    }
  }

  const pairIndex = new Map();
  for (const [key, owners] of occupancy) {
    if (owners.length < 2) continue;
    const [c0, r0] = key.split(":").map(Number);
    for (let i = 0; i < owners.length; i += 1) {
      for (let j = i + 1; j < owners.length; j += 1) {
        const a = owners[i];
        const b = owners[j];
        const pairKey = [a.id, b.id].sort().join("|");
        if (!pairIndex.has(pairKey)) {
          const pair = { areaIds: [a.id, b.id], areaNames: [a.name, b.name], cells: [] };
          pairIndex.set(pairKey, pair);
          overlapPairs.push(pair);
        }
        pairIndex.get(pairKey).cells.push({ col: c0 + 1, row: r0 + 1, lineKey: key });
      }
    }
  }
  for (const pair of overlapPairs) {
    const names = pair.areaNames.map((n) => `「${n}」`).join(" 与 ");
    const cellText = pair.cells.slice(0, 4).map((cell) => `第 ${cell.col} 列 / 第 ${cell.row} 行`).join("、");
    conflicts.push(conflict(CONFLICT_CODES.AREA_OVERLAP, {
      areaIds: pair.areaIds, areaNames: pair.areaNames, cells: pair.cells,
      message: `区域重叠：${names} 同时占用 ${cellText}${pair.cells.length > 4 ? ` 等 ${pair.cells.length} 个单元格` : ""}，CSS Grid 中同一单元格不能归属两个命名区域。`,
      detail: pair,
    }));
  }

  layout.columns.forEach((track, index) => {
    if (track.unit === "px" && Number(track.value) < Number(track.min)) {
      conflicts.push(conflict(CONFLICT_CODES.TRACK_MIN_SIZE, {
        axis: "column", trackId: track.id, index: index + 1,
        actual: Math.round(track.value), minimum: Math.round(track.min),
        deficit: Math.round(track.min - track.value),
        message: `第 ${index + 1} 列宽 ${Math.round(track.value)}px 小于最小列宽 ${Math.round(track.min)}px（缺口 ${Math.round(track.min - track.value)}px）。`,
        detail: { axis: "column", trackId: track.id, actual: track.value, minimum: track.min },
      }));
    }
  });
  layout.rows.forEach((track, index) => {
    if (track.unit === "px" && Number(track.value) < Number(track.min)) {
      conflicts.push(conflict(CONFLICT_CODES.TRACK_MIN_SIZE, {
        axis: "row", trackId: track.id, index: index + 1,
        actual: Math.round(track.value), minimum: Math.round(track.min),
        deficit: Math.round(track.min - track.value),
        message: `第 ${index + 1} 行高 ${Math.round(track.value)}px 小于最小行高 ${Math.round(track.min)}px（缺口 ${Math.round(track.min - track.value)}px）。`,
        detail: { axis: "row", trackId: track.id, actual: track.value, minimum: track.min },
      }));
    }
  });

  for (const area of layout.areas) {
    if (!spanInBounds(area, layout)) continue;
    const width = spanPixelSize(layout, "column", area.colStart, area.colEnd);
    const height = spanPixelSize(layout, "row", area.rowStart, area.rowEnd);
    if (area.minWidth > 0 && width < area.minWidth) {
      conflicts.push(conflict(CONFLICT_CODES.AREA_MIN_SIZE, {
        areaId: area.id, areaName: area.name, axis: "column",
        actual: Math.round(width), required: Math.round(area.minWidth),
        deficit: Math.round(area.minWidth - width),
        message: `区域「${area.label || area.name}」跨度实际宽 ${Math.round(width)}px，低于内容最小宽 ${Math.round(area.minWidth)}px（缺口 ${Math.round(area.minWidth - width)}px）。`,
        detail: { areaId: area.id, axis: "column", actual: width, required: area.minWidth },
      }));
    }
    if (area.minHeight > 0 && height < area.minHeight) {
      conflicts.push(conflict(CONFLICT_CODES.AREA_MIN_SIZE, {
        areaId: area.id, areaName: area.name, axis: "row",
        actual: Math.round(height), required: Math.round(area.minHeight),
        deficit: Math.round(area.minHeight - height),
        message: `区域「${area.label || area.name}」跨度实际高 ${Math.round(height)}px，低于内容最小高 ${Math.round(area.minHeight)}px（缺口 ${Math.round(area.minHeight - height)}px）。`,
        detail: { areaId: area.id, axis: "row", actual: height, required: area.minHeight },
      }));
    }
  }

  return { valid: conflicts.length === 0, conflicts, overlapPairs, occupancy };
}

// 安全回退 A：单列堆叠。任何重叠 / 越界场景都能被它彻底消除，
// 每个区域独占一行并满足自身最小尺寸，是“清晰可用”的兜底配置。
export function buildStackedFallback(layout) {
  const areas = layout.areas.map((area, index) => ({
    ...area,
    colStart: 1,
    colEnd: 2,
    rowStart: index + 1,
    rowEnd: index + 2,
  }));
  const columnMin = Math.max(240, ...layout.areas.map((a) => Number(a.minWidth) || 0));
  const fallback = {
    gap: layout.gap,
    columns: [{ id: "fallback-column", value: 1, unit: "fr", min: Math.round(columnMin), max: 1600 }],
    rows: layout.areas.map((area, index) => ({
      id: `fallback-row-${area.id}`,
      value: Math.max(96, Math.round(Number(area.minHeight) || 96)),
      unit: "px",
      min: Math.max(64, Math.round(Number(area.minHeight) || 96)),
      max: TRACK_MAX_LIMIT,
    })),
    areas,
    fallbackMeta: {
      strategy: "stacked-safe",
      reason: "检测到区域重叠或跨度越界，回退为单列堆叠：每个区域独占一行，保证无重叠且满足最小尺寸。",
    },
  };
  return fallback;
}

// 安全回退 B：保留原有轨道与区域排布，仅把不足的轨道夹紧到最小值，
// 并把区域最小尺寸缺口补到其横跨的第一条轨道上。
export function buildClampedFallback(layout, analysis) {
  const next = cloneLayout(layout);
  const actions = [];
  for (const track of [...next.columns, ...next.rows]) {
    if (track.unit === "px" && Number(track.value) < Number(track.min)) {
      actions.push(`${track.id} ${Math.round(track.value)}px → ${Math.round(track.min)}px（夹紧最小尺寸）`);
      track.value = Math.round(track.min);
    }
  }
  for (const conflict of analysis.conflicts) {
    if (conflict.code !== CONFLICT_CODES.AREA_MIN_SIZE) continue;
    const area = next.areas.find((a) => a.id === conflict.areaId);
    if (!area) continue;
    const tracks = conflict.axis === "column" ? next.columns : next.rows;
    const lineStart = conflict.axis === "column" ? area.colStart : area.rowStart;
    const firstTrack = tracks[lineStart - 1];
    if (firstTrack && firstTrack.unit === "px") {
      firstTrack.value = Math.round((Number(firstTrack.value) || 0) + conflict.deficit + 2);
      actions.push(`${area.name} 的${conflict.axis === "column" ? "列" : "行"}缺口 ${conflict.deficit}px 补入 ${firstTrack.id}`);
    }
  }
  next.fallbackMeta = {
    strategy: "clamp-min",
    reason: "仅存在最小尺寸不足：保留原区域排布，将轨道夹紧/补宽到满足最小尺寸。",
    actions,
  };
  return next;
}

// 统一回退入口：重叠/越界 → 堆叠；仅最小尺寸 → 夹紧。
// 返回的配置必须通过 analyzeLayout(...).valid。
export function buildFallback(layout, analysis = analyzeLayout(layout)) {
  const hasStructural = analysis.conflicts.some(
    (c) => c.code === CONFLICT_CODES.AREA_OVERLAP || c.code === CONFLICT_CODES.SPAN_OUT_OF_BOUNDS,
  );
  const fallback = hasStructural
    ? buildStackedFallback(layout)
    : buildClampedFallback(layout, analysis);
  const recheck = analyzeLayout(fallback);
  return { layout: fallback, analysis: recheck, strategy: fallback.fallbackMeta.strategy };
}

// 浏览器能力探测：CSS Grid（含 grid-template-areas）与指针事件。
// forceUnsupported 用于演示/验收“浏览器不支持时的清晰静态方案”；
// env 可注入（node 测试用），默认读取真实全局对象。
export function detectCapability(options = {}) {
  const forceUnsupported = options.forceUnsupported === true;
  const env = options.env || globalThis;
  const CSS = env.CSS;
  const hasCSS = Boolean(CSS && typeof CSS.supports === "function");
  const supportsGridDisplay = hasCSS && (
    CSS.supports("display", "grid") || CSS.supports("display: grid")
  );
  const supportsGridAreas = hasCSS && (
    CSS.supports("grid-template-areas", '"a a"') ||
    CSS.supports('grid-template-areas: "a a"')
  );
  const supportsPointer = typeof env.PointerEvent !== "undefined";
  const reasons = [];
  if (forceUnsupported) reasons.push("已通过能力模拟开关强制进入不支持模式");
  if (!supportsGridDisplay) reasons.push("浏览器不支持 `display: grid`");
  if (!supportsGridAreas) reasons.push("浏览器不支持 `grid-template-areas`");
  if (!supportsPointer) reasons.push("浏览器不支持 Pointer Events（拖拽将改用键盘/按钮）");
  const gridSupported = !forceUnsupported && supportsGridDisplay && supportsGridAreas;
  return {
    gridSupported,
    pointerSupported: supportsPointer,
    supportsGridDisplay: Boolean(supportsGridDisplay),
    supportsGridAreas: Boolean(supportsGridAreas),
    reasons,
    mode: gridSupported ? "grid" : "static",
  };
}

// 不支持 Grid 时的清晰静态方案：语义化区域卡片 + 轨道表 + 完整 CSS，
// 是可阅读、可复制、可打印的真实布局，而不是一张不可用的示意图。
export function buildStaticDocument(layout, capability) {
  const css = generateCSS(layout);
  const regionRows = layout.areas.map((area, index) => ({
    index: index + 1,
    id: area.id,
    name: area.name,
    label: area.label || area.name,
    position: `列线 ${area.colStart}–${area.colEnd}，行线 ${area.rowStart}–${area.rowEnd}`,
    span: `跨 ${area.colEnd - area.colStart} 列 × ${area.rowEnd - area.rowStart} 行`,
    minSize: `${Math.round(area.minWidth)}px × ${Math.round(area.minHeight)}px`,
  }));
  const trackRows = [
    ...layout.columns.map((track, i) => ({ axis: "列", index: i + 1, id: track.id, size: trackSizeCSS(track), min: `${Math.round(track.min)}px` })),
    ...layout.rows.map((track, i) => ({ axis: "行", index: i + 1, id: track.id, size: trackSizeCSS(track), min: `${Math.round(track.min)}px` })),
  ];
  return { css, regionRows, trackRows, capability };
}

// 选择暂存：Grid 区域恢复可见后、新一轮数据进入前调用。
export function stashSelection(selection, meta = {}) {
  return {
    areaId: selection?.areaId || null,
    trackId: selection?.trackId || null,
    areaName: selection?.areaName || null,
    stashedAt: meta.at || new Date().toISOString(),
    reason: meta.reason || "before-round",
    round: meta.round ?? null,
    requestId: meta.requestId || null,
  };
}

export function restoreSelectionFromStash(stash, layout) {
  if (stash?.areaId) {
    const area = layout.areas.find((a) => a.id === stash.areaId || a.name === stash.areaName);
    if (area) return { areaId: area.id, trackId: null, areaName: area.name, restored: true };
  }
  return { areaId: layout.areas[0]?.id || null, trackId: null, areaName: layout.areas[0]?.name || null, restored: false };
}

// 冲突演练预设：确定性地制造“区域重叠”和“最小尺寸不足”，
// 供验收与用户快速看到冲突面板与回退配置。
export function createOverlapDemoLayout() {
  const layout = createDefaultLayout();
  const main = layout.areas.find((a) => a.id === "area-main");
  main.colEnd = 5; // 主内容向右扩展，覆盖辅助栏所在的第 4 列
  main.label = "主内容 Main（已扩跨）";
  return layout;
}

export function createMinSizeDemoLayout() {
  const layout = createDefaultLayout();
  const col2 = layout.columns[1];
  col2.value = 48; // 低于 col-2 的 min 96，且侧栏/主内容跨度宽度不足
  const row2 = layout.rows[1];
  row2.value = 96; // 低于 row-2 min 120
  return layout;
}

export function cssAreaToken(name) {
  return String(name).replace(/[^a-zA-Z0-9-_]+/g, "_");
}
