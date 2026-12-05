import {
  DENSITIES,
  GenerationGate,
  columnsForLayout,
  computeScrollRestore,
  findNearestVisibleCard,
  nextKeyboardCardId,
  resolveLayout,
} from "./layout-core.js";

const ESCAPE_MAP = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" };
const escapeHTML = (value) => String(value ?? "").replace(/[&<>"']/g, (char) => ESCAPE_MAP[char]);

export class CardOrchestrator {
  constructor(root, options = {}) {
    this.root = root;
    this.options = options;
    this.grid = options.grid ?? root.querySelector("[data-card-grid]");
    this.scroller = options.scroller ?? this.grid?.closest("[data-card-scroller]") ?? document.scrollingElement;
    this.layerElements = options.layers ?? [];
    this.cards = [];
    this.cardElements = new Map();
    this.selectionByTarget = new Map();
    this.targetId = null;
    this.selectedId = null;
    this.lastFocusedCardId = null;
    this.lastAnchorId = null;
    this.density = options.density ?? root.dataset.density ?? "comfortable";
    this.layout = root.dataset.layout && root.dataset.layout !== "measuring" ? root.dataset.layout : null;
    this.containerWidth = 0;
    this.columns = 1;
    this.measureCount = 0;
    this.metrics = [];
    this.layerWidths = new Map();
    this.layoutGate = new GenerationGate();
    this.measureRaf = 0;
    this.anchorFrames = 0;
    this.gestureAnchor = null;
    this.pendingAnchor = null;
    this.destroyed = false;
    this.init();
  }

  init() {
    this.applyDensity(this.density, false);
    this.grid.addEventListener("keydown", this.handleKeyDown);
    this.grid.addEventListener("click", this.handleClick);
    this.grid.addEventListener("focusin", this.handleFocusIn);
    if (typeof ResizeObserver !== "undefined") {
      this.containerObserver = new ResizeObserver(this.handleContainerResize);
      this.containerObserver.observe(this.grid);
      this.cardObserver = new ResizeObserver(() => this.scheduleMeasure("card-resize"));
      this.layerObserver = new ResizeObserver(this.handleLayerResize);
      this.layerElements.forEach((element) => this.layerObserver.observe(element));
    }
    window.addEventListener("resize", this.handleWindowResize);
    window.visualViewport?.addEventListener("resize", this.handleWindowResize);
    if (document.fonts) {
      document.fonts.ready.then(() => this.scheduleMeasure("fonts-ready"));
      document.fonts.addEventListener?.("loadingdone", this.handleFontLoadingDone);
    }
    this.scheduleMeasure("init");
    requestAnimationFrame(() => this.commitLayout(this.readWidth(), "initial-frame"));
    this.emit();
  }

  readWidth() {
    return this.grid.getBoundingClientRect().width || this.grid.clientWidth || 0;
  }

  applyDensity(name, notify = true) {
    const density = DENSITIES[name] ? name : "comfortable";
    const tokens = DENSITIES[density];
    this.density = density;
    this.root.dataset.density = density;
    this.root.style.setProperty("--card-gap", `${tokens.gap}px`);
    this.root.style.setProperty("--card-padding", `${tokens.padding}px`);
    this.root.style.setProperty("--card-title-size", `${tokens.title}px`);
    this.root.style.setProperty("--card-radius", `${tokens.radius}px`);
    if (notify) {
      this.scheduleMeasure("density");
      this.emit();
    }
  }

  cardTemplate(card) {
    const metrics = card.metrics
      .map((metric) => `<div class="card-metric"><dt>${escapeHTML(metric.label)}</dt><dd>${escapeHTML(metric.value)}</dd></div>`)
      .join("");
    const tags = card.tags.map((tag) => `<li class="card-tag">${escapeHTML(tag)}</li>`).join("");
    return `
      <div class="card-media" data-slot="media">
        <img src="${escapeHTML(card.image?.src ?? "")}" alt="${escapeHTML(card.image?.alt ?? card.title)}"
          width="${card.image?.width ?? 640}" height="${card.image?.height ?? 360}" loading="lazy" decoding="async">
        <span class="card-media__badge">${escapeHTML(card.category)}</span>
      </div>
      <div class="card-body">
        <p class="card-category">${escapeHTML(card.category)}</p>
        <h3 class="card-title">${escapeHTML(card.title)}</h3>
        <p class="card-subtitle">${escapeHTML(card.subtitle)}</p>
        <p class="card-summary">${escapeHTML(card.summary)}</p>
        <dl class="card-metrics">${metrics}</dl>
        <ul class="card-tags" aria-label="卡片标签">${tags}</ul>
        <div class="card-actions">
          <span class="card-select-hint">选择此卡片</span>
          <span class="card-id">${escapeHTML(card.id)}</span>
        </div>
      </div>`;
  }

  createCardElement(card) {
    const element = document.createElement("article");
    element.className = "card";
    element.dataset.cardId = card.id;
    element.setAttribute("role", "option");
    element.setAttribute("aria-selected", "false");
    element.tabIndex = -1;
    element.innerHTML = this.cardTemplate(card);
    const media = element.querySelector(".card-media");
    const image = element.querySelector("img");
    image?.addEventListener("load", () => {
      media?.setAttribute("data-state", "loaded");
      this.scheduleMeasure("image-load");
    });
    image?.addEventListener("error", () => {
      media?.setAttribute("data-state", "error");
      this.scheduleMeasure("image-error");
    });
    return element;
  }

  setCards(response, options = {}) {
    if (this.destroyed) return;
    const cards = Array.isArray(response?.cards) ? response.cards : [];
    this.cardObserver?.disconnect();
    this.grid.replaceChildren();
    this.cardElements.clear();
    this.cards = cards;
    this.targetId = response.target?.id ?? options.targetId ?? this.targetId;
    const fragment = document.createDocumentFragment();
    for (const card of cards) {
      const element = this.createCardElement(card);
      this.cardElements.set(card.id, element);
      fragment.appendChild(element);
      this.cardObserver?.observe(element);
    }
    this.grid.appendChild(fragment);
    const saved = this.selectionByTarget.get(this.targetId);
    const selectedId = saved && this.cardElements.has(saved) ? saved : cards[0]?.id ?? null;
    this.selectedId = selectedId;
    if (selectedId) this.selectionByTarget.set(this.targetId, selectedId);
    this.syncSelectionUI();
    if (options.resetScroll !== false && this.scroller && "scrollTop" in this.scroller) {
      this.scroller.scrollTop = 0;
    }
    this.scheduleMeasure("cards-rendered");
    requestAnimationFrame(() => this.measureCards("cards-frame"));
    this.emit();
  }

  syncSelectionUI() {
    for (const [id, element] of this.cardElements) {
      const selected = id === this.selectedId;
      element.classList.toggle("is-selected", selected);
      element.setAttribute("aria-selected", String(selected));
      element.tabIndex = selected ? 0 : -1;
    }
  }

  syncRovingTabindex(focusedId) {
    for (const [id, element] of this.cardElements) {
      element.tabIndex = id === focusedId ? 0 : -1;
    }
  }

  selectCard(id, options = {}) {
    if (!this.cardElements.has(id)) return false;
    this.selectedId = id;
    if (this.targetId) this.selectionByTarget.set(this.targetId, id);
    this.syncSelectionUI();
    if (options.focus) this.focusCard(id);
    this.options.onSelectionChange?.({ id, targetId: this.targetId, source: options.source ?? "pointer" });
    this.emit();
    return true;
  }

  focusCard(id) {
    const element = this.cardElements.get(id);
    if (!element) return false;
    this.lastFocusedCardId = id;
    this.syncRovingTabindex(id);
    element.focus({ preventScroll: true });
    return true;
  }

  restoreFocusToSelected() {
    return this.selectedId ? this.focusCard(this.selectedId) : false;
  }

  getFocusedCardId() {
    const active = document.activeElement;
    const card = active?.closest?.("[data-card-id]");
    return card && this.grid.contains(card) ? card.dataset.cardId : null;
  }

  handleClick = (event) => {
    const card = event.target.closest?.("[data-card-id]");
    if (card && this.grid.contains(card)) this.selectCard(card.dataset.cardId, { focus: true, source: "pointer" });
  };

  handleFocusIn = (event) => {
    const card = event.target.closest?.("[data-card-id]");
    if (!card || !this.grid.contains(card)) return;
    this.lastFocusedCardId = card.dataset.cardId;
    this.syncRovingTabindex(this.lastFocusedCardId);
    this.emit();
  };

  handleKeyDown = (event) => {
    const card = event.target.closest?.("[data-card-id]");
    if (!card || !this.grid.contains(card)) return;
    const currentId = card.dataset.cardId;
    if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      this.selectCard(currentId, { focus: true, source: "keyboard" });
      return;
    }
    if (!["ArrowRight", "ArrowLeft", "ArrowDown", "ArrowUp", "Home", "End"].includes(event.key)) return;
    event.preventDefault();
    const nextId = nextKeyboardCardId(this.cards.map((item) => item.id), currentId, event.key, this.columns);
    if (nextId) this.selectCard(nextId, { focus: true, source: "keyboard" });
  };

  handleContainerResize = (entries) => {
    const entry = entries.find((item) => item.target === this.grid) ?? entries[0];
    if (!entry) return;
    const width = entry.contentRect.width || this.readWidth();
    const token = this.layoutGate.next();
    requestAnimationFrame(() => {
      if (this.destroyed || this.layoutGate.stale(token)) {
        this.options.onStaleLayout?.({ token, width, reason: "container-resize" });
        return;
      }
      this.commitLayout(width, "container-resize");
    });
  };

  handleWindowResize = () => {
    const token = this.layoutGate.next();
    requestAnimationFrame(() => {
      if (!this.destroyed && this.layoutGate.isCurrent(token)) this.commitLayout(this.readWidth(), "window-resize");
    });
    this.scheduleMeasure("window-resize");
  };

  handleLayerResize = (entries) => {
    for (const entry of entries) {
      const name = entry.target.dataset.layerName || entry.target.id || "layer";
      this.layerWidths.set(name, Math.round(entry.contentRect.width));
    }
    this.emit();
  };

  handleFontLoadingDone = () => this.scheduleMeasure("fonts-loadingdone");

  beforeWidthGesture() {
    this.gestureAnchor = this.captureAnchor();
  }

  captureAnchor() {
    if (!this.scroller || this.cardElements.size === 0) return null;
    const scrollerRect = this.scroller.getBoundingClientRect();
    const rects = [...this.cardElements.values()].map((element) => {
      const rect = element.getBoundingClientRect();
      return { id: element.dataset.cardId, top: rect.top, bottom: rect.bottom };
    });
    const anchor = findNearestVisibleCard(rects, { top: scrollerRect.top, bottom: scrollerRect.bottom }, 12);
    if (!anchor) return null;
    this.lastAnchorId = anchor.id;
    return { id: anchor.id, deltaTop: anchor.top - scrollerRect.top, scrollTop: this.scroller.scrollTop };
  }

  restoreAnchor(snapshot) {
    if (!snapshot) return false;
    const element = this.cardElements.get(snapshot.id);
    if (!element || !this.scroller?.getBoundingClientRect) return false;
    const scrollerRect = this.scroller.getBoundingClientRect();
    const cardRect = element.getBoundingClientRect();
    const maxScroll = Math.max(0, this.scroller.scrollHeight - this.scroller.clientHeight);
    const nextScrollTop = computeScrollRestore({
      anchorDeltaTop: snapshot.deltaTop,
      cardRect,
      scrollerRect,
      currentScrollTop: this.scroller.scrollTop,
      maxScrollTop: maxScroll,
    });
    this.scroller.scrollTop = nextScrollTop;
    return true;
  }

  settleAnchor(anchor) {
    this.anchorFrames = 0;
    const settle = () => {
      if (this.destroyed) return;
      this.measureCards("anchor-settle");
      this.restoreAnchor(anchor);
      this.anchorFrames += 1;
      if (this.anchorFrames < 3) requestAnimationFrame(settle);
      else this.pendingAnchor = null;
    };
    requestAnimationFrame(settle);
  }

  commitLayout(width, reason) {
    const safeWidth = Number.isFinite(Number(width)) ? Number(width) : this.readWidth();
    const nextLayout = resolveLayout(safeWidth);
    const previousLayout = this.layout;
    const crossed = Boolean(previousLayout) && nextLayout !== previousLayout;
    const anchor = this.gestureAnchor ?? (crossed ? this.captureAnchor() : null);
    this.gestureAnchor = null;
    this.containerWidth = safeWidth;
    this.layout = nextLayout;
    this.columns = columnsForLayout(nextLayout);
    this.root.dataset.layout = nextLayout;
    this.root.style.setProperty("--container-width", `${Math.round(safeWidth)}px`);
    this.root.style.setProperty("--columns", String(this.columns));
    this.measureCards(`layout:${reason}`);
    if (anchor) {
      this.restoreAnchor(anchor);
      this.pendingAnchor = anchor;
      this.settleAnchor(anchor);
    }
    this.options.onLayoutChange?.({ layout: nextLayout, previousLayout, width: safeWidth, columns: this.columns, reason, crossed });
    this.emit();
  }

  scheduleMeasure(reason) {
    if (this.measureRaf) return;
    this.measureRaf = requestAnimationFrame(() => {
      this.measureRaf = 0;
      if (!this.destroyed) this.measureCards(reason);
    });
  }

  measureCards(reason = "measure") {
    this.measureCount += 1;
    this.lastMeasuredAt = new Date().toISOString();
    this.metrics = [...this.cardElements.values()].map((element) => {
      const rect = element.getBoundingClientRect();
      return { id: element.dataset.cardId, width: Math.round(rect.width), height: Math.round(rect.height), top: Math.round(rect.top), bottom: Math.round(rect.bottom) };
    });
    this.options.onMetrics?.({ reason, count: this.measureCount, metrics: this.metrics });
    this.emit();
    return this.metrics;
  }

  getState() {
    return {
      orchestratorId: this.root.dataset.orchestrator ?? null,
      targetId: this.targetId,
      layout: this.layout,
      containerWidth: Math.round(this.containerWidth),
      columns: this.columns,
      density: this.density,
      selectedId: this.selectedId,
      focusedCardId: this.getFocusedCardId(),
      lastFocusedCardId: this.lastFocusedCardId,
      lastAnchorId: this.lastAnchorId,
      measureCount: this.measureCount,
      cardCount: this.cards.length,
      layoutGeneration: this.layoutGate.current,
      layerWidths: Object.fromEntries(this.layerWidths),
    };
  }

  emit() {
    this.options.onUpdate?.(this.getState());
  }

  destroy() {
    this.destroyed = true;
    cancelAnimationFrame(this.measureRaf);
    this.containerObserver?.disconnect();
    this.cardObserver?.disconnect();
    this.layerObserver?.disconnect();
    window.removeEventListener("resize", this.handleWindowResize);
    window.visualViewport?.removeEventListener("resize", this.handleWindowResize);
    document.fonts?.removeEventListener?.("loadingdone", this.handleFontLoadingDone);
    this.grid.removeEventListener("keydown", this.handleKeyDown);
    this.grid.removeEventListener("click", this.handleClick);
    this.grid.removeEventListener("focusin", this.handleFocusIn);
  }
}
