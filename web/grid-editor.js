// grid-editor.js — 可视化 Grid 编辑器控制器（DOM / 指针 / 键盘 / 历史）。
// 正式布局 this.layout 只有在“有效调整提交”后才改变；拖拽中的几何变化保存在
// this.drag.preview，无效松手则落入 this.pendingDraft，绝不覆盖正式布局。

import {
  SCHEMA,
  clamp,
  round1,
  cloneLayout,
  createDefaultLayout,
  analyzeLayout,
  buildFallback,
  generateCSS,
  gridTemplateColumnsCSS,
  gridTemplateRowsCSS,
  isRectangularAreaMap,
  areaClassName,
  detectCapability,
  createOverlapDemoLayout,
  createMinSizeDemoLayout,
  TRACK_MIN_LIMIT,
  TRACK_MAX_LIMIT,
} from "./layout-core.js";

const HISTORY_LIMIT = 60;
const SNAP_THRESHOLD_PX = 22;

export class GridEditor {
  constructor({ onEvent = () => {} } = {}) {
    this.onEvent = onEvent;
    this.$ = (id) => document.getElementById(id);

    this.ui = {
      canvas: this.$("grid-canvas"),
      colRuler: this.$("col-ruler"),
      rowRuler: this.$("row-ruler"),
      cssCode: this.$("css-code"),
      generatedStyle: this.$("generated-css-style"),
      cssLineTab: this.$("css-mode-line"),
      cssAreasTab: this.$("css-mode-areas"),
      copyCssBtn: this.$("copy-css-btn"),
      copyStatus: this.$("copy-css-status"),
      stateChip: this.$("layout-state-chip"),
      draftBar: this.$("draft-bar"),
      draftBarText: this.$("draft-bar-text"),
      pendingBar: this.$("pending-bar"),
      pendingBarText: this.$("pending-bar-text"),
      cancelDraftBtn: this.$("cancel-draft-btn"),
      pendingFallbackBtn: this.$("pending-apply-fallback-btn"),
      undoBtn: this.$("undo-btn"),
      redoBtn: this.$("redo-btn"),
      resetBtn: this.$("reset-btn"),
      areaList: this.$("area-list"),
      inspector: this.$("inspector"),
      inspectorEmpty: this.$("inspector-empty"),
      selectionReadout: this.$("selection-readout"),
      inspectorName: this.$("inspector-name"),
      inspectorId: this.$("inspector-id"),
      inspectorSwatch: this.$("inspector-swatch"),
      inputs: {
        colStart: this.$("area-col-start"),
        colEnd: this.$("area-col-end"),
        rowStart: this.$("area-row-start"),
        rowEnd: this.$("area-row-end"),
        minWidth: this.$("area-min-width"),
        minHeight: this.$("area-min-height"),
      },
      conflictCount: this.$("conflict-count"),
      conflictEmpty: this.$("conflict-empty"),
      conflictList: this.$("conflict-list"),
      fallbackBlock: this.$("fallback-block"),
      fallbackStrategy: this.$("fallback-strategy"),
      fallbackReason: this.$("fallback-reason"),
      fallbackCss: this.$("fallback-css"),
      fallbackStyle: this.$("fallback-css-style"),
      fallbackGrid: this.$("fallback-grid"),
      applyFallbackBtn: this.$("apply-fallback-btn"),
      demoOverlapBtn: this.$("demo-overlap-btn"),
      demoMinSizeBtn: this.$("demo-min-size-btn"),
    };

    this.layout = createDefaultLayout();
    this.selectedAreaId = "area-main";
    this.selectedTrackId = null;
    this.history = [];
    this.future = [];
    this.drag = null;
    this.pendingDraft = null;
    this.cssMode = "lines";
    this.capability = detectCapability();
    this.areaEls = new Map();
    this.snapLines = [];
    this._lastAnalysis = analyzeLayout(this.layout);

    this.bindPointerAndKeys();
    this.bindInspector();
    this.bindToolbar();
    this.renderAll();
    this.emit("editor-ready", { schema: SCHEMA, areas: this.layout.areas.length });
  }

  // ---------- 状态访问 ----------
  getLayout() {
    return cloneLayout(this.layout);
  }

  getSelection() {
    const area = this.layout.areas.find((a) => a.id === this.selectedAreaId) || null;
    return {
      areaId: this.selectedAreaId,
      trackId: this.selectedTrackId,
      areaName: area ? area.name : null,
    };
  }

  activeLayout() {
    return this.drag?.preview || this.pendingDraft || this.layout;
  }

  emit(type, payload = {}) {
    this.onEvent({ type, at: new Date().toISOString(), ...payload });
  }

  // ---------- 历史 ----------
  pushHistory(label) {
    this.history.push({
      label,
      layout: cloneLayout(this.layout),
      selectedAreaId: this.selectedAreaId,
      selectedTrackId: this.selectedTrackId,
    });
    if (this.history.length > HISTORY_LIMIT) this.history.shift();
    this.future = [];
  }

  commitLayout(next, { label = "调整布局", selection = undefined } = {}) {
    this.pushHistory(label);
    this.layout = next;
    this.pendingDraft = null;
    this.drag = null;
    if (selection !== undefined) this.selectedAreaId = selection;
    this.renderAll();
    this.emit("layout-committed", { label, undoDepth: this.history.length });
  }

  undo() {
    if (this.drag) return;
    if (this.pendingDraft) {
      this.pendingDraft = null;
      this.renderAll();
      this.emit("preview-discarded", { reason: "undo-pending" });
      return;
    }
    const snapshot = this.history.pop();
    if (!snapshot) return false;
    this.future.push({
      label: snapshot.label,
      layout: cloneLayout(this.layout),
      selectedAreaId: this.selectedAreaId,
      selectedTrackId: this.selectedTrackId,
    });
    this.layout = snapshot.layout;
    this.selectedAreaId = snapshot.selectedAreaId;
    this.selectedTrackId = snapshot.selectedTrackId;
    this.pendingDraft = null;
    this.renderAll();
    this.emit("undo", { label: snapshot.label, selection: this.getSelection() });
    return true;
  }

  redo() {
    if (this.drag || this.pendingDraft) return false;
    const snapshot = this.future.pop();
    if (!snapshot) return false;
    this.history.push({
      label: snapshot.label,
      layout: cloneLayout(this.layout),
      selectedAreaId: this.selectedAreaId,
      selectedTrackId: this.selectedTrackId,
    });
    this.layout = snapshot.layout;
    this.selectedAreaId = snapshot.selectedAreaId;
    this.selectedTrackId = snapshot.selectedTrackId;
    this.renderAll();
    this.emit("redo", { label: snapshot.label });
    return true;
  }

  resetLayout() {
    this.commitLayout(createDefaultLayout(), { label: "恢复默认布局", selection: "area-main" });
  }

  // 载入 Go 流程返回的轮次布局；fr 轨道在编辑态像素化以保证标尺/画布严格对齐。
  applyRoundLayout(roundLayout, { selection = null, label = "载入新一轮数据" } = {}) {
    const normalized = normalizeToPixelTracks(roundLayout);
    this.commitLayout(normalized, { label, selection: selection ?? this.selectedAreaId });
  }

  applyFallback() {
    const active = this.activeLayout();
    const analysis = analyzeLayout(active);
    const { layout: fallback, strategy } = buildFallback(active, analysis);
    const keepSelection = fallback.areas.some((a) => a.id === this.selectedAreaId)
      ? this.selectedAreaId
      : fallback.areas[0]?.id || null;
    this.commitLayout(fallback, { label: `应用回退配置（${strategy}）`, selection: keepSelection });
    this.emit("fallback-applied", { strategy });
  }

  cancelPending() {
    if (!this.pendingDraft) return;
    this.pendingDraft = null;
    this.renderAll();
    this.emit("preview-discarded", { reason: "cancel-button" });
  }

  loadDemo(kind) {
    const next = kind === "overlap" ? createOverlapDemoLayout() : createMinSizeDemoLayout();
    this.commitLayout(next, { label: kind === "overlap" ? "演练：区域重叠" : "演练：最小尺寸不足" });
  }

  setCssMode(mode) {
    this.cssMode = mode;
    this.ui.cssLineTab.classList.toggle("is-active", mode === "lines");
    this.ui.cssAreasTab.classList.toggle("is-active", mode === "areas");
    this.ui.cssLineTab.setAttribute("aria-selected", String(mode === "lines"));
    this.ui.cssAreasTab.setAttribute("aria-selected", String(mode === "areas"));
    this.renderCss();
  }

  setCapabilityMode(mode) {
    this.capability = detectCapability(mode === "force-grid-unsupported" ? { forceUnsupported: true } : {});
    return this.capability;
  }

  selectArea(areaId) {
    if (!this.layout.areas.some((a) => a.id === areaId)) return;
    this.selectedAreaId = areaId;
    this.renderSelection();
    this.renderCanvasSelection();
    this.emit("selection-changed", { selection: this.getSelection() });
  }

  // ---------- 渲染 ----------
  currentCssText(layout) {
    if (this.cssMode === "areas") {
      if (isRectangularAreaMap(layout)) {
        return generateCSS(layout, { placement: "names" });
      }
      return `/* 当前布局存在冲突或越界，grid-template-areas 命名图不合法；\n   以下为与画布一致的线位 CSS。请在「冲突与回退」中应用回退配置。 */\n` +
        generateCSS(layout, { placement: "lines", includeAreasMap: false });
    }
    return generateCSS(layout, { placement: "lines", includeAreasMap: false });
  }

  renderAll() {
    const active = this.activeLayout();
    this._lastAnalysis = analyzeLayout(active);
    const cssText = this.currentCssText(active);
    this.ui.cssCode.textContent = cssText;
    this.ui.generatedStyle.textContent = cssText;
    this.renderRulers(active);
    this.renderCanvas(active);
    this.ensureSnapLines();
    this.renderAreaList(active);
    this.renderInspector(active);
    this.renderConflicts(active, this._lastAnalysis);
    this.updateChrome();
  }

  renderCss() {
    const active = this.activeLayout();
    const cssText = this.currentCssText(active);
    this.ui.cssCode.textContent = cssText;
    this.ui.generatedStyle.textContent = cssText;
  }

  renderDragFrame() {
    const layout = this.drag.preview;
    this._lastAnalysis = analyzeLayout(layout);
    const cssText = this.currentCssText(layout);
    this.ui.cssCode.textContent = cssText;
    this.ui.generatedStyle.textContent = cssText;
    this.syncRulerGeometry(layout);
    this.updateCanvasConflictClasses();
    this.renderConflicts(layout, this._lastAnalysis);
    this.updateChrome();
    this.updateSnapLine();
  }

  allPxWidth(layout, axis) {
    const tracks = axis === "column" ? layout.columns : layout.rows;
    if (!tracks.every((t) => t.unit === "px")) return null;
    return Math.round(tracks.reduce((sum, t) => sum + (Number(t.value) || 0), 0) + layout.gap * Math.max(0, tracks.length - 1));
  }

  renderRulers(layout) {
    this.ui.colRuler.style.gridTemplateColumns = gridTemplateColumnsCSS(layout);
    this.ui.colRuler.style.gap = `${layout.gap}px`;
    const colWidth = this.allPxWidth(layout, "column");
    if (colWidth != null) this.ui.colRuler.style.width = `${colWidth}px`;
    this.ui.rowRuler.style.gridTemplateRows = gridTemplateRowsCSS(layout);
    this.ui.rowRuler.style.gap = `${layout.gap}px`;
    const rowHeight = this.allPxWidth(layout, "row");
    if (rowHeight != null) this.ui.rowRuler.style.height = `${rowHeight}px`;

    this.ui.colRuler.replaceChildren();
    layout.columns.forEach((track, index) => {
      const cell = document.createElement("div");
      cell.className = "ruler-cell";
      const label = document.createElement("span");
      label.className = "ruler-value";
      label.textContent = `${Math.round(track.value)}`;
      const handle = this.createTrackHandle("column", track, index + 1);
      cell.append(label, handle);
      this.ui.colRuler.appendChild(cell);
    });
    this.ui.rowRuler.replaceChildren();
    layout.rows.forEach((track, index) => {
      const cell = document.createElement("div");
      cell.className = "ruler-cell";
      const label = document.createElement("span");
      label.className = "ruler-value";
      label.textContent = `${Math.round(track.value)}`;
      const handle = this.createTrackHandle("row", track, index + 1);
      cell.append(label, handle);
      this.ui.rowRuler.appendChild(cell);
    });
  }

  createTrackHandle(axis, track, ordinal) {
    const handle = document.createElement("button");
    handle.type = "button";
    handle.className = "ruler-handle";
    handle.dataset.axis = axis;
    handle.dataset.trackId = track.id;
    handle.setAttribute("role", "slider");
    handle.setAttribute("aria-orientation", axis === "column" ? "horizontal" : "vertical");
    handle.setAttribute("aria-label", axis === "column"
      ? `第 ${ordinal} 列宽，当前 ${Math.round(track.value)} 像素，拖动或用方向键调整`
      : `第 ${ordinal} 行高，当前 ${Math.round(track.value)} 像素，拖动或用方向键调整`);
    handle.setAttribute("aria-valuemin", String(Math.round(track.min) || TRACK_MIN_LIMIT));
    handle.setAttribute("aria-valuemax", String(Math.round(track.max) || TRACK_MAX_LIMIT));
    handle.setAttribute("aria-valuenow", String(Math.round(track.value)));
    handle.title = `${axis === "column" ? "列宽" : "行高"}：${Math.round(track.value)}px（拖动调整）`;
    return handle;
  }

  syncRulerGeometry(layout) {
    this.ui.colRuler.style.gridTemplateColumns = gridTemplateColumnsCSS(layout);
    this.ui.colRuler.style.gap = `${layout.gap}px`;
    const colWidth = this.allPxWidth(layout, "column");
    if (colWidth != null) this.ui.colRuler.style.width = `${colWidth}px`;
    this.ui.rowRuler.style.gridTemplateRows = gridTemplateRowsCSS(layout);
    this.ui.rowRuler.style.gap = `${layout.gap}px`;
    const rowHeight = this.allPxWidth(layout, "row");
    if (rowHeight != null) this.ui.rowRuler.style.height = `${rowHeight}px`;
    const sync = (ruler, tracks) => {
      [...ruler.children].forEach((cell, i) => {
        const track = tracks[i];
        if (!track) return;
        const label = cell.querySelector(".ruler-value");
        if (label) label.textContent = `${Math.round(track.value)}`;
        const handle = cell.querySelector(".ruler-handle");
        if (handle) {
          handle.setAttribute("aria-valuenow", String(Math.round(track.value)));
          handle.setAttribute("aria-label", handle.getAttribute("aria-label").replace(/当前 \d+ 像素/, `当前 ${Math.round(track.value)} 像素`));
        }
      });
    };
    sync(this.ui.colRuler, layout.columns);
    sync(this.ui.rowRuler, layout.rows);
  }

  renderCanvas(layout) {
    this.ui.canvas.replaceChildren();
    this.areaEls.clear();
    const width = this.allPxWidth(layout, "column");
    this.ui.canvas.style.width = width != null ? `${width}px` : "";

    for (const area of layout.areas) {
      const el = document.createElement("div");
      el.className = `grid-area ${areaClassName(area)}`;
      el.dataset.areaId = area.id;
      el.dataset.tone = area.tone || "slate";
      el.tabIndex = 0;
      el.setAttribute("role", "button");
      el.setAttribute("aria-pressed", String(area.id === this.selectedAreaId));
      el.setAttribute("aria-label", `${area.label || area.name}，列线 ${area.colStart} 到 ${area.colEnd}，行线 ${area.rowStart} 到 ${area.rowEnd}`);
      el.title = `${area.name} · grid-column ${area.colStart}/${area.colEnd} · grid-row ${area.rowStart}/${area.rowEnd}`;

      const title = document.createElement("span");
      title.className = "area-title";
      title.textContent = area.label || area.name;
      const meta = document.createElement("span");
      meta.className = "area-meta";
      meta.dataset.areaMeta = area.id;
      meta.textContent = `${area.name} · ${area.colStart}/${area.colEnd} · ${area.rowStart}/${area.rowEnd}`;
      const overlay = document.createElement("span");
      overlay.className = "conflict-overlay";
      overlay.hidden = true;

      const colHandle = document.createElement("button");
      colHandle.type = "button";
      colHandle.className = "area-span-handle";
      colHandle.dataset.spanAxis = "column";
      colHandle.dataset.areaId = area.id;
      colHandle.setAttribute("aria-label", `拖动调整「${area.label || area.name}」的列跨度（右边界）`);
      colHandle.title = "拖动调整列跨度（吸附网格线）";
      const rowHandle = document.createElement("button");
      rowHandle.type = "button";
      rowHandle.className = "area-span-handle";
      rowHandle.dataset.spanAxis = "row";
      rowHandle.dataset.areaId = area.id;
      rowHandle.setAttribute("aria-label", `拖动调整「${area.label || area.name}」的行跨度（下边界）`);
      rowHandle.title = "拖动调整行跨度（吸附网格线）";

      el.append(title, meta, overlay, colHandle, rowHandle);
      this.ui.canvas.appendChild(el);
      this.areaEls.set(area.id, el);
    }
    this.renderCanvasSelection();
    this.updateCanvasConflictClasses();
  }

  ensureSnapLines() {
    this.ui.canvas.querySelectorAll(".snap-line").forEach((n) => n.remove());
    this.snapLines = [];
    for (const axis of ["column", "row"]) {
      const line = document.createElement("div");
      line.className = "snap-line";
      line.dataset.axis = axis;
      line.hidden = true;
      this.ui.canvas.appendChild(line);
      this.snapLines.push(line);
    }
  }

  renderAreaList(layout) {
    this.ui.areaList.replaceChildren();
    const tones = { indigo: "#6366f1", teal: "#14b8a6", amber: "#f59e0b", rose: "#f43f5e", slate: "#64748b" };
    for (const area of layout.areas) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.dataset.areaId = area.id;
      btn.setAttribute("role", "option");
      btn.setAttribute("aria-selected", String(area.id === this.selectedAreaId));
      const dot = document.createElement("span");
      dot.className = "dot";
      dot.style.background = tones[area.tone] || "#64748b";
      btn.append(dot, document.createTextNode(area.label || area.name));
      btn.addEventListener("click", () => this.selectArea(area.id));
      this.ui.areaList.appendChild(btn);
    }
  }

  renderInspector(layout) {
    const area = layout.areas.find((a) => a.id === this.selectedAreaId);
    if (!area) {
      this.ui.inspector.hidden = true;
      this.ui.inspectorEmpty.hidden = false;
      this.ui.selectionReadout.textContent = "未选择";
      return;
    }
    this.ui.inspector.hidden = false;
    this.ui.inspectorEmpty.hidden = true;
    this.ui.selectionReadout.textContent = `已选择：${area.name}`;
    this.ui.inspectorName.textContent = area.label || area.name;
    this.ui.inspectorId.textContent = area.id;
    const tones = { indigo: "#a5b4fc", teal: "#5eead4", amber: "#fcd34d", rose: "#fda4af", slate: "#94a3b8" };
    this.ui.inspectorSwatch.style.background = tones[area.tone] || "#cbd5e1";
    const values = {
      colStart: area.colStart, colEnd: area.colEnd,
      rowStart: area.rowStart, rowEnd: area.rowEnd,
      minWidth: area.minWidth, minHeight: area.minHeight,
    };
    for (const [key, value] of Object.entries(values)) {
      const input = this.ui.inputs[key];
      if (input && document.activeElement !== input) input.value = String(Math.round(value));
    }
  }

  renderSelection() {
    for (const btn of this.ui.areaList.querySelectorAll("button")) {
      btn.setAttribute("aria-selected", String(btn.dataset.areaId === this.selectedAreaId));
    }
    this.renderInspector(this.activeLayout());
  }

  renderCanvasSelection() {
    for (const [id, el] of this.areaEls) {
      const selected = id === this.selectedAreaId;
      el.classList.toggle("is-selected", selected);
      el.setAttribute("aria-pressed", String(selected));
      const handles = el.querySelectorAll(".area-span-handle");
      handles.forEach((h) => { h.tabIndex = selected ? 0 : -1; });
    }
  }

  updateCanvasConflictClasses() {
    const analysis = this._lastAnalysis || analyzeLayout(this.activeLayout());
    const conflictingIds = new Set();
    for (const conflict of analysis.conflicts) {
      (conflict.areaIds || (conflict.areaId ? [conflict.areaId] : [])).forEach((id) => conflictingIds.add(id));
    }
    for (const [id, el] of this.areaEls) {
      const conflict = conflictingIds.has(id);
      el.classList.toggle("is-conflict", conflict);
      const overlay = el.querySelector(".conflict-overlay");
      if (overlay) overlay.hidden = !conflict;
      const area = this.activeLayout().areas.find((a) => a.id === id);
      const meta = el.querySelector("[data-area-meta]");
      if (area && meta) {
        meta.textContent = `${area.name} · ${area.colStart}/${area.colEnd} · ${area.rowStart}/${area.rowEnd}`;
      }
    }
  }

  formatConflictDetail(conflict) {
    const d = conflict.detail || {};
    const lines = [];
    if (conflict.code === "AREA_OVERLAP" && d.cells) {
      lines.push(`冲突单元格：${d.cells.map((c) => `C${c.col}R${c.row}`).join(", ")}`);
    }
    if (conflict.code === "SPAN_OUT_OF_BOUNDS") {
      lines.push(`请求线位：列 ${d.colStart}/${d.colEnd}，行 ${d.rowStart}/${d.rowEnd}；网格 ${d.columns} 列 × ${d.rows} 行`);
    }
    if (conflict.code === "TRACK_MIN_SIZE") {
      lines.push(`${d.axis === "column" ? "列" : "行"}轨道 ${d.trackId}：实际 ${Math.round(d.actual)}px / 最小 ${Math.round(d.minimum)}px`);
    }
    if (conflict.code === "AREA_MIN_SIZE") {
      lines.push(`区域 ${d.areaId} 的${d.axis === "column" ? "宽" : "高"}：实际 ${Math.round(d.actual)}px / 要求 ${Math.round(d.required)}px`);
    }
    return lines.join("\n");
  }

  renderConflicts(layout, analysis) {
    const count = analysis.conflicts.length;
    this.ui.conflictCount.textContent = `${count} 个冲突`;
    this.ui.conflictCount.dataset.conflictCount = String(count);
    this.ui.conflictEmpty.hidden = count > 0;
    this.ui.conflictList.replaceChildren();
    for (const conflict of analysis.conflicts) {
      const li = document.createElement("li");
      li.className = "conflict-item";
      li.dataset.conflictCode = conflict.code;
      const code = document.createElement("span");
      code.className = "conflict-code";
      code.textContent = conflict.code;
      li.append(code, document.createTextNode(conflict.message));
      const detail = this.formatConflictDetail(conflict);
      if (detail) {
        const pre = document.createElement("div");
        pre.className = "conflict-meta";
        pre.textContent = detail;
        li.appendChild(pre);
      }
      this.ui.conflictList.appendChild(li);
    }

    if (count === 0) {
      this.ui.fallbackBlock.hidden = true;
      this.fallback = null;
      return;
    }
    const { layout: fallback, strategy } = buildFallback(layout, analysis);
    this.fallback = { layout: fallback, strategy };
    this.ui.fallbackBlock.hidden = false;
    this.ui.fallbackStrategy.textContent = strategy === "stacked-safe" ? "单列堆叠（消除重叠/越界）" : "夹紧最小尺寸（保留排布）";
    this.ui.fallbackReason.textContent = fallback.fallbackMeta?.reason || "";
    const fallbackCss = generateCSS(fallback, {
      rootSelector: "#fallback-grid",
      areaClass: (area) => `fb-area-${area.id.replace(/[^a-zA-Z0-9]+/g, "-")}`,
    });
    this.ui.fallbackCss.textContent = fallbackCss;
    this.ui.fallbackStyle.textContent = fallbackCss;
    this.ui.fallbackGrid.replaceChildren();
    for (const area of fallback.areas) {
      const chip = document.createElement("div");
      chip.className = `fb-area fb-area-${area.id.replace(/[^a-zA-Z0-9]+/g, "-")}`;
      const name = document.createElement("span");
      name.textContent = area.label || area.name;
      const span = document.createElement("small");
      span.textContent = `${area.colEnd - area.colStart}列 × ${area.rowEnd - area.rowStart}行 · min ${Math.round(area.minWidth)}×${Math.round(area.minHeight)}`;
      chip.append(name, span);
      this.ui.fallbackGrid.appendChild(chip);
    }
  }

  updateChrome() {
    this.ui.undoBtn.disabled = this.history.length === 0 && !this.pendingDraft;
    this.ui.redoBtn.disabled = this.future.length === 0 || Boolean(this.drag) || Boolean(this.pendingDraft);
    if (this.drag) {
      this.ui.stateChip.textContent = "拖动预览（未提交）";
      this.ui.stateChip.dataset.state = "preview";
      this.ui.stateChip.className = "state-chip state-preview";
      this.ui.draftBar.hidden = false;
    } else if (this.pendingDraft) {
      this.ui.stateChip.textContent = "预览有冲突 · 未覆盖正式布局";
      this.ui.stateChip.dataset.state = "conflict";
      this.ui.stateChip.className = "state-chip state-conflict";
      this.ui.draftBar.hidden = true;
      this.ui.pendingBar.hidden = false;
      const n = this._lastAnalysis?.conflicts.length || 0;
      this.ui.pendingBarText.textContent = `检测到 ${n} 个实际冲突；正式布局保持不变。可应用下方回退配置，或放弃预览继续调整。`;
    } else {
      this.ui.stateChip.textContent = "正式布局";
      this.ui.stateChip.dataset.state = "committed";
      this.ui.stateChip.className = "state-chip state-committed";
      this.ui.draftBar.hidden = true;
      this.ui.pendingBar.hidden = true;
    }
    this.ui.undoBtn.title = this.history.length ? `撤销：${this.history[this.history.length - 1].label}（恢复行列尺寸与选择）` : "暂无可撤销的调整";
  }

  updateSnapLine() {
    const d = this.drag;
    if (!d || !d.snapPos || !d.snapAxis) {
      this.snapLines.forEach((line) => { line.hidden = true; });
      return;
    }
    const line = this.snapLines.find((l) => l.dataset.axis === d.snapAxis);
    if (!line) return;
    const rect = this.ui.canvas.getBoundingClientRect();
    const origin = rect.left + this.ui.canvas.clientLeft;
    const offset = d.snapPos - origin;
    this.snapLines.forEach((l) => { l.hidden = l !== line; });
    line.hidden = false;
    if (d.snapAxis === "column") line.style.left = `${offset}px`;
    else line.style.top = `${offset}px`;
  }

  // ---------- 事件绑定 ----------
  bindToolbar() {
    this.ui.undoBtn.addEventListener("click", () => this.undo());
    this.ui.redoBtn.addEventListener("click", () => this.redo());
    this.ui.resetBtn.addEventListener("click", () => this.resetLayout());
    this.ui.cancelDraftBtn.addEventListener("click", () => this.cancelPending());
    this.ui.pendingFallbackBtn.addEventListener("click", () => this.applyFallback());
    this.ui.applyFallbackBtn.addEventListener("click", () => this.applyFallback());
    this.ui.demoOverlapBtn.addEventListener("click", () => this.loadDemo("overlap"));
    this.ui.demoMinSizeBtn.addEventListener("click", () => this.loadDemo("min"));
    this.ui.cssLineTab.addEventListener("click", () => this.setCssMode("lines"));
    this.ui.cssAreasTab.addEventListener("click", () => this.setCssMode("areas"));
    this.ui.copyCssBtn.addEventListener("click", () => this.copyCss());
    document.addEventListener("keydown", (event) => {
      const target = event.target;
      const typing = target && (target.tagName === "INPUT" || target.tagName === "TEXTAREA" || target.isContentEditable);
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "z") {
        if (typing) return;
        event.preventDefault();
        if (event.shiftKey) this.redo();
        else this.undo();
      } else if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "y") {
        if (typing) return;
        event.preventDefault();
        this.redo();
      }
    });
  }

  async copyCss() {
    const text = this.ui.cssCode.textContent || "";
    try {
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(text);
      } else {
        const area = document.createElement("textarea");
        area.value = text;
        area.style.position = "fixed";
        area.style.opacity = "0";
        document.body.appendChild(area);
        area.select();
        document.execCommand("copy");
        area.remove();
      }
      this.ui.copyStatus.textContent = "CSS 已复制到剪贴板";
    } catch {
      this.ui.copyStatus.textContent = "复制失败，请手动选择代码复制";
    }
    window.setTimeout(() => { this.ui.copyStatus.textContent = ""; }, 2500);
  }

  bindInspector() {
    const commit = () => this.commitInspector();
    for (const input of Object.values(this.ui.inputs)) {
      input.addEventListener("change", commit);
      input.addEventListener("keydown", (event) => {
        if (event.key === "Enter") {
          event.preventDefault();
          input.blur();
          commit();
        }
      });
    }
    document.querySelectorAll("[data-span-step]").forEach((btn) => {
      btn.addEventListener("click", () => this.stepSpan(btn.dataset.spanStep));
    });
  }

  commitInspector() {
    const area = this.layout.areas.find((a) => a.id === this.selectedAreaId);
    if (!area) return;
    const next = cloneLayout(this.layout);
    const target = next.areas.find((a) => a.id === area.id);
    const read = (key, fallback) => {
      const raw = this.ui.inputs[key].value;
      const value = Number.parseInt(raw, 10);
      return Number.isFinite(value) ? value : fallback;
    };
    target.colStart = clamp(read("colStart", target.colStart), 1, next.columns.length);
    target.colEnd = clamp(read("colEnd", target.colEnd), target.colStart + 1, next.columns.length + 1);
    target.rowStart = clamp(read("rowStart", target.rowStart), 1, next.rows.length);
    target.rowEnd = clamp(read("rowEnd", target.rowEnd), target.rowStart + 1, next.rows.length + 1);
    target.minWidth = Math.max(0, read("minWidth", target.minWidth));
    target.minHeight = Math.max(0, read("minHeight", target.minHeight));
    this.commitLayout(next, { label: `编辑「${target.name}」跨度/最小尺寸` });
  }

  stepSpan(key) {
    const [field, direction] = key.split("-");
    const delta = direction === "+" ? 1 : -1;
    const area = this.layout.areas.find((a) => a.id === this.selectedAreaId);
    if (!area) return;
    const next = cloneLayout(this.layout);
    const target = next.areas.find((a) => a.id === area.id);
    const maxLine = field === "colStart" || field === "colEnd" ? next.columns.length + 1 : next.rows.length + 1;
    if (field === "colStart") target.colStart = clamp(target.colStart + delta, 1, target.colEnd - 1);
    if (field === "colEnd") target.colEnd = clamp(target.colEnd + delta, target.colStart + 1, maxLine);
    if (field === "rowStart") target.rowStart = clamp(target.rowStart + delta, 1, target.rowEnd - 1);
    if (field === "rowEnd") target.rowEnd = clamp(target.rowEnd + delta, target.rowStart + 1, maxLine);
    this.commitLayout(next, { label: `调整「${target.name}」跨度` });
  }

  bindPointerAndKeys() {
    this.ui.colRuler.addEventListener("pointerdown", (event) => {
      const handle = event.target.closest(".ruler-handle");
      if (handle) this.startTrackDrag(event, "column", handle);
    });
    this.ui.rowRuler.addEventListener("pointerdown", (event) => {
      const handle = event.target.closest(".ruler-handle");
      if (handle) this.startTrackDrag(event, "row", handle);
    });
    this.ui.canvas.addEventListener("pointerdown", (event) => {
      const spanHandle = event.target.closest(".area-span-handle");
      if (spanHandle) {
        this.selectArea(spanHandle.dataset.areaId);
        this.startSpanDrag(event, spanHandle);
      }
    });
    this.ui.canvas.addEventListener("click", (event) => {
      if (event.target.closest(".area-span-handle")) return;
      const areaEl = event.target.closest(".grid-area");
      if (areaEl) this.selectArea(areaEl.dataset.areaId);
    });

    this.ui.colRuler.addEventListener("keydown", (event) => this.onTrackKey(event, "column"));
    this.ui.rowRuler.addEventListener("keydown", (event) => this.onTrackKey(event, "row"));
    this.ui.canvas.addEventListener("keydown", (event) => {
      const spanHandle = event.target.closest?.(".area-span-handle");
      if (spanHandle) {
        this.onSpanKey(event);
        return;
      }
      const areaEl = event.target.closest?.(".grid-area");
      if (areaEl && (event.key === "Enter" || event.key === " " || event.key === "Spacebar")) {
        event.preventDefault();
        this.selectArea(areaEl.dataset.areaId);
      }
    });
  }

  onTrackKey(event, axis) {
    const handle = event.target.closest(".ruler-handle");
    if (!handle) return;
    const trackId = handle.dataset.trackId;
    const tracks = axis === "column" ? this.layout.columns : this.layout.rows;
    const track = tracks.find((t) => t.id === trackId);
    if (!track) return;
    const step = event.shiftKey ? 40 : 8;
    let nextValue = Number(track.value);
    if (event.key === "ArrowRight" || event.key === "ArrowDown") nextValue += step;
    else if (event.key === "ArrowLeft" || event.key === "ArrowUp") nextValue -= step;
    else if (event.key === "Home") nextValue = Number(track.min) || TRACK_MIN_LIMIT;
    else if (event.key === "End") nextValue = Number(track.max) || TRACK_MAX_LIMIT;
    else return;
    event.preventDefault();
    const next = cloneLayout(this.layout);
    const target = (axis === "column" ? next.columns : next.rows).find((t) => t.id === trackId);
    target.value = round1(clamp(nextValue, Number(target.min) || TRACK_MIN_LIMIT, Number(target.max) || TRACK_MAX_LIMIT));
    this.commitLayout(next, { label: `键盘调整${axis === "column" ? "列宽" : "行高"}` });
    requestAnimationFrame(() => {
      const ruler = axis === "column" ? this.ui.colRuler : this.ui.rowRuler;
      const refocus = ruler.querySelector(`.ruler-handle[data-track-id="${trackId}"]`);
      if (refocus) refocus.focus();
    });
  }

  onSpanKey(event) {
    const handle = event.target.closest(".area-span-handle");
    if (!handle) return;
    const areaId = handle.dataset.areaId;
    const axis = handle.dataset.spanAxis;
    const area = this.layout.areas.find((a) => a.id === areaId);
    if (!area) return;
    const dir = ["ArrowRight", "ArrowDown"].includes(event.key) ? 1 : ["ArrowLeft", "ArrowUp"].includes(event.key) ? -1 : 0;
    if (dir === 0) return;
    event.preventDefault();
    const next = cloneLayout(this.layout);
    const target = next.areas.find((a) => a.id === areaId);
    if (axis === "column") {
      target.colEnd = clamp(target.colEnd + dir, target.colStart + 1, next.columns.length + 1);
    } else {
      target.rowEnd = clamp(target.rowEnd + dir, target.rowStart + 1, next.rows.length + 1);
    }
    this.commitLayout(next, { label: `键盘调整「${target.name}」跨度` });
    requestAnimationFrame(() => {
      const refocus = this.ui.canvas.querySelector(`.area-span-handle[data-area-id="${areaId}"][data-span-axis="${axis}"]`);
      if (refocus) refocus.focus();
    });
  }

  startTrackDrag(event, axis, handle) {
    if (event.button !== 0 && event.pointerType === "mouse") return;
    event.preventDefault();
    const baseline = cloneLayout(this.activeLayout());
    const trackId = handle.dataset.trackId;
    const track = (axis === "column" ? baseline.columns : baseline.rows).find((t) => t.id === trackId);
    this.drag = {
      kind: "track", axis, pointerId: event.pointerId, targetId: trackId, handle,
      startX: event.clientX, startY: event.clientY, startValue: Number(track.value),
      baseline, preview: cloneLayout(baseline),
    };
    handle.classList.add("is-dragging");
    try { handle.setPointerCapture(event.pointerId); } catch { /* 某些环境不支持捕获 */ }
    this.ui.draftBar.hidden = false;
    this.ui.draftBarText.textContent = `正在调整${axis === "column" ? "列宽" : "行高"}（${trackId}）：当前为拖动预览，松开且有效才写入正式布局。`;
    this.addDragListeners();
    this.updateChrome();
  }

  startSpanDrag(event, handle) {
    if (event.button !== 0 && event.pointerType === "mouse") return;
    event.preventDefault();
    const areaId = handle.dataset.areaId;
    const axis = handle.dataset.spanAxis === "column" ? "span-col" : "span-row";
    const baseline = cloneLayout(this.activeLayout());
    this.drag = {
      kind: "span", axis, pointerId: event.pointerId, areaId, handle,
      startX: event.clientX, startY: event.clientY,
      baseline, preview: cloneLayout(baseline), snapPos: null, snapAxis: null,
    };
    handle.classList.add("is-dragging");
    try { handle.setPointerCapture(event.pointerId); } catch { /* ignore */ }
    this.ui.draftBar.hidden = false;
    this.ui.draftBarText.textContent = `正在拖动「${areaId}」的${axis === "span-col" ? "列" : "行"}跨度：吸附网格线，松开后校验重叠与最小尺寸。`;
    this.addDragListeners();
    this.updateChrome();
  }

  addDragListeners() {
    this._moveHandler = (event) => this.handleDragMove(event);
    this._upHandler = (event) => this.handleDragUp(event);
    this._cancelHandler = () => this.handleDragCancel();
    window.addEventListener("pointermove", this._moveHandler, { passive: false });
    window.addEventListener("pointerup", this._upHandler);
    window.addEventListener("pointercancel", this._cancelHandler);
  }

  removeDragListeners() {
    if (this._moveHandler) window.removeEventListener("pointermove", this._moveHandler);
    if (this._upHandler) window.removeEventListener("pointerup", this._upHandler);
    if (this._cancelHandler) window.removeEventListener("pointercancel", this._cancelHandler);
    this._moveHandler = this._upHandler = this._cancelHandler = null;
  }

  handleDragMove(event) {
    const drag = this.drag;
    if (!drag || event.pointerId !== drag.pointerId) return;
    if (event.cancelable) event.preventDefault();
    if (drag.kind === "track") {
      const delta = drag.axis === "column" ? event.clientX - drag.startX : event.clientY - drag.startY;
      const tracks = drag.axis === "column" ? drag.preview.columns : drag.preview.rows;
      const track = tracks.find((t) => t.id === drag.targetId);
      const min = Number(track.min) > 0 ? Number(track.min) : TRACK_MIN_LIMIT;
      const max = Number(track.max) > 0 ? Number(track.max) : TRACK_MAX_LIMIT;
      track.value = round1(clamp(drag.startValue + delta, min, max));
    } else {
      this.updateSpanSnap(event, drag);
    }
    this.renderDragFrame();
  }

  measureLineTargets(axis) {
    const ruler = axis === "span-col" ? this.ui.colRuler : this.ui.rowRuler;
    return [...ruler.querySelectorAll(".ruler-cell")].map((cell, index) => {
      const rect = cell.getBoundingClientRect();
      return { line: index + 2, pos: axis === "span-col" ? rect.right : rect.bottom };
    });
  }

  updateSpanSnap(event, drag) {
    const area = drag.preview.areas.find((a) => a.id === drag.areaId);
    const isCol = drag.axis === "span-col";
    const startLine = isCol ? area.colStart : area.rowStart;
    const maxLine = isCol ? drag.preview.columns.length + 1 : drag.preview.rows.length + 1;
    const pointer = isCol ? event.clientX : event.clientY;
    const targets = this.measureLineTargets(drag.axis);
    let best = null;
    let bestDistance = Infinity;
    for (const target of targets) {
      if (target.line <= startLine || target.line > maxLine) continue;
      const distance = Math.abs(target.pos - pointer);
      if (distance < bestDistance) { bestDistance = distance; best = target; }
    }
    if (best) {
      if (isCol) area.colEnd = best.line;
      else area.rowEnd = best.line;
      drag.snapPos = best.pos;
      drag.snapAxis = isCol ? "column" : "row";
    }
  }

  finishDragCleanup() {
    const drag = this.drag;
    if (drag?.handle) drag.handle.classList.remove("is-dragging");
    this.snapLines.forEach((line) => { line.hidden = true; });
    this.ui.draftBar.hidden = true;
    this.removeDragListeners();
  }

  handleDragUp(event) {
    const drag = this.drag;
    if (!drag || event.pointerId !== drag.pointerId) return;
    const preview = drag.preview;
    const label = drag.kind === "track"
      ? `拖拽调整${drag.axis === "column" ? "列宽" : "行高"}`
      : "拖拽调整区域跨度";
    this.finishDragCleanup();
    this.drag = null;
    const analysis = analyzeLayout(preview);
    if (analysis.valid) {
      this.commitLayout(preview, { label });
    } else {
      this.pendingDraft = preview;
      this.renderAll();
      this.emit("drag-conflict", { codes: analysis.conflicts.map((c) => c.code), count: analysis.conflicts.length });
    }
  }

  handleDragCancel() {
    if (!this.drag) return;
    this.finishDragCleanup();
    this.drag = null;
    this.renderAll();
    this.emit("preview-discarded", { reason: "pointer-cancel" });
  }

  // 静态方案由 app.js 渲染；这里暴露一份快照供其使用。
  staticSnapshot() {
    return { layout: this.getLayout(), capability: this.capability };
  }
}

// 混合 fr/px 轨道归一化为全 px（编辑态几何），按 920px 设计宽度分配 fr 份额。
export function normalizeToPixelTracks(layout, designWidth = 920) {
  const next = cloneLayout(layout);
  for (const axis of ["columns", "rows"]) {
    const tracks = next[axis];
    const gapTotal = next.gap * Math.max(0, tracks.length - 1);
    const pxUsed = tracks.filter((t) => t.unit === "px").reduce((sum, t) => sum + (Number(t.value) || 0), 0);
    const frTracks = tracks.filter((t) => t.unit === "fr");
    const available = Math.max(0, designWidth - pxUsed - gapTotal);
    const frTotal = frTracks.reduce((sum, t) => sum + (Number(t.value) || 1), 0) || 1;
    for (const track of frTracks) {
      const share = (Number(track.value) || 1) / frTotal * available;
      track.unit = "px";
      track.value = Math.max(Math.round(track.min || 0), Math.round(share));
    }
  }
  return next;
}
