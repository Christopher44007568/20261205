(function startFieldnote() {
  "use strict";

  const STORAGE = {
    scale: "fieldnote.ui.scale",
    density: "fieldnote.ui.density",
    scroll: "fieldnote.scroll.",
    scene: "fieldnote.simulator.scene"
  };
  const SCALE_STEPS = [0.86, 0.94, 1, 1.08, 1.16];
  const prefersReducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  const $ = (selector, scope = document) => scope.querySelector(selector);
  const $$ = (selector, scope = document) => [...scope.querySelectorAll(selector)];

  function readStorage(key, fallback) {
    try {
      const value = localStorage.getItem(key);
      return value === null ? fallback : value;
    } catch {
      return fallback;
    }
  }

  function writeStorage(key, value) {
    try {
      localStorage.setItem(key, typeof value === "string" ? value : JSON.stringify(value));
    } catch {
      // Local persistence is optional; navigation must keep working in private modes.
    }
  }

  function escapeHTML(value) {
    return String(value ?? "")
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replaceAll('"', "&quot;")
      .replaceAll("'", "&#039;");
  }

  const storedScale = Number(readStorage(STORAGE.scale, "1"));
  const state = {
    catalog: null,
    activeSection: "overview",
    view: "all",
    quickFilter: "all",
    scaleIndex: SCALE_STEPS.includes(storedScale) ? SCALE_STEPS.indexOf(storedScale) : 2,
    density: readStorage(STORAGE.density, "comfortable"),
    boundary: new Map(),
    plans: new Map(),
    inspecting: false,
    inspectorSource: "main-scroll",
    scene: {
      mode: readStorage(STORAGE.scene, "normal"),
      busy: false,
      last: null
    },
    api: {
      inFlight: new Map(),
      results: new Map(),
      timers: new Map(),
      lastError: null
    },
    initialized: false,
    scrollTimer: 0,
    measureTimer: 0
  };

  const coordinator = new StickyCoordinator.CollisionCoordinator();

  function layerPolicies(id) {
    const policies = {
      banner: { minWidth: 320 },
      "chapter-head": { minWidth: 655 },
      "primary-toolbar": { minWidth: 700 },
      "secondary-toolbar": { minWidth: 940 },
      "inner-banner": { minWidth: 250 },
      "inner-chapter": { minWidth: 480 },
      "inner-toolbar": { minWidth: 560 }
    };
    return policies[id] || { minWidth: 0 };
  }

  function renderCatalogNav() {
    const nav = $("#catalog-nav");
    nav.innerHTML = state.catalog.sections.map((section, index) => `
      <a class="catalog-link${index === 0 ? " is-active" : ""}" href="#${escapeHTML(section.id)}" data-jump="${escapeHTML(section.id)}">
        <span class="catalog-index">${escapeHTML(section.number)}</span>
        <span class="catalog-text">
          <strong>${escapeHTML(section.nav)}</strong>
          <small>${escapeHTML(section.kicker)}</small>
        </span>
        <span class="catalog-tick" aria-hidden="true"></span>
      </a>
    `).join("") + `
      <a class="catalog-link nested-link" href="#nested-demo" data-jump="nested-demo">
        <span class="catalog-index">↳</span>
        <span class="catalog-text"><strong>嵌套滚动示例</strong><small>INDEPENDENT SOURCE</small></span>
        <span class="catalog-tick" aria-hidden="true"></span>
      </a>`;
    $("#catalog-count").textContent = `${state.catalog.sections.length} 章`;
  }

  function renderToolbars() {
    $("#primary-tabs").innerHTML = state.catalog.toolbar.tabs.map((tab, index) => `
      <button type="button" class="tab-button${index === 0 ? " is-active" : ""}" data-view="${escapeHTML(tab.id)}" aria-pressed="${index === 0}">
        ${escapeHTML(tab.label)}
      </button>
    `).join("");
    $("#filter-chips").innerHTML = state.catalog.toolbar.filters.map((filter) => `
      <button type="button" class="filter-chip" data-filter="${escapeHTML(filter.id)}" aria-pressed="false">${escapeHTML(filter.label)}</button>
    `).join("");
  }

  function renderMetrics(items) {
    return `<div class="metric-grid">${items.map((item) => `
      <article class="metric-card tone-${escapeHTML(item.tone)}">
        <p class="metric-value">${escapeHTML(item.value)}<span>${escapeHTML(item.unit)}</span></p>
        <p class="metric-label">${escapeHTML(item.label)}</p>
      </article>
    `).join("")}</div>`;
  }

  function renderNote(block) {
    return `<aside class="note-block">
      <span class="note-stamp">${escapeHTML(block.label)}</span>
      <div><h4>${escapeHTML(block.title)}</h4><p>${escapeHTML(block.text)}</p></div>
      <span class="note-tag">${escapeHTML(block.tag)}</span>
    </aside>`;
  }

  function renderLinkGrid(items) {
    return `<div class="link-grid">${items.map((item) => `
      <button class="jump-card" type="button" data-jump="${escapeHTML(item.jump)}">
        <span class="jump-index">${escapeHTML(item.index)}</span>
        <span><strong>${escapeHTML(item.title)}</strong><small>${escapeHTML(item.text)}</small></span>
        <span class="jump-arrow" aria-hidden="true">↘</span>
      </button>
    `).join("")}</div>`;
  }

  function renderChecklist(items) {
    return `<div class="checklist-block">${items.map((item) => `
      <label class="check-row${item.checked ? " is-checked" : ""}">
        <input type="checkbox" data-check="${escapeHTML(item.id)}" ${item.checked ? "checked" : ""} />
        <span class="check-box" aria-hidden="true"></span>
        <span class="check-copy"><strong>${escapeHTML(item.label)}</strong><small>${escapeHTML(item.detail)}</small></span>
        <span class="check-owner">${escapeHTML(item.owner)}${item.blocking ? "<b>阻断</b>" : ""}</span>
      </label>
    `).join("")}</div>`;
  }

  function renderTimeline(items) {
    return `<div class="timeline-list">${items.map((item) => `
      <article class="timeline-item state-${escapeHTML(item.state)}">
        <span class="timeline-step">${escapeHTML(item.step)}</span>
        <div class="timeline-main"><p class="timeline-percent">${escapeHTML(item.percent)}</p><p class="timeline-window">${escapeHTML(item.window)}</p></div>
        <p class="timeline-gate">${escapeHTML(item.gate)}</p>
        <span class="timeline-state">${item.state === "active" ? "观察中" : item.state === "final" ? "全量" : "待放量"}</span>
      </article>
    `).join("")}</div>`;
  }

  function renderTable(block) {
    return `<div class="table-scroll" tabindex="0" role="region" aria-label="${escapeHTML(block.caption)}">
      <table class="data-table">
        <caption>${escapeHTML(block.caption)}</caption>
        <thead><tr>${block.columns.map((column) => `<th scope="col">${escapeHTML(column)}</th>`).join("")}</tr></thead>
        <tbody>${block.rows.map((row) => `<tr>${row.map((cell) => `<td>${escapeHTML(cell)}</td>`).join("")}</tr>`).join("")}</tbody>
      </table>
    </div>`;
  }

  function renderSteps(items) {
    return `<div class="step-list">${items.map((item, index) => `
      <article class="step-item">
        <span class="step-time">${escapeHTML(item.time)}</span>
        <span class="step-line"><i>${String(index + 1).padStart(2, "0")}</i></span>
        <div><h4>${escapeHTML(item.title)}</h4><p>${escapeHTML(item.text)}</p></div>
      </article>
    `).join("")}</div>`;
  }

  function renderBlock(block) {
    if (block.type === "lede") return `<p class="section-lede">${escapeHTML(block.text)}</p>`;
    if (block.type === "metrics") return renderMetrics(block.items);
    if (block.type === "note") return renderNote(block);
    if (block.type === "linkgrid") return renderLinkGrid(block.items);
    if (block.type === "checklist") return renderChecklist(block.items);
    if (block.type === "timeline") return renderTimeline(block.items);
    if (block.type === "table") return renderTable(block);
    if (block.type === "steps") return renderSteps(block.items);
    return "";
  }

  function renderSections() {
    $("#catalog-content").innerHTML = state.catalog.sections.map((section) => `
      <section class="doc-section" id="${escapeHTML(section.id)}" data-section-id="${escapeHTML(section.id)}" data-group="${section.id === "reference" ? "reference" : "playbook"}">
        <header class="section-heading">
          <span class="section-number" aria-hidden="true">${escapeHTML(section.number)}</span>
          <div>
            <p class="eyebrow">${escapeHTML(section.kicker)} / SECTION ${escapeHTML(section.number)}</p>
            <h3 tabindex="-1">${escapeHTML(section.title)}</h3>
            <p>${escapeHTML(section.summary)}</p>
          </div>
          <button class="section-link-button" type="button" data-copy-section="${escapeHTML(section.id)}" aria-label="复制 ${escapeHTML(section.title)} 的链接">#</button>
        </header>
        <div class="section-body">${section.blocks.map(renderBlock).join("")}</div>
      </section>
    `).join("");
  }

  function renderArchive() {
    const outcomes = ["已恢复", "已回滚", "已观察", "已归档"];
    const records = Array.from({ length: 14 }, (_, index) => ({
      version: `26.${String(12 - Math.floor(index / 3)).padStart(2, "0")}.${String((index % 3) + 1).padStart(2, "0")}`,
      title: ["支付网关切换", "结算批处理", "消息队列升级", "客户端配置", "搜索索引重建"][index % 5],
      date: `2026-${String(11 - Math.floor(index / 2)).padStart(2, "0")}-${String(28 - index).padStart(2, "0")}`,
      outcome: outcomes[index % outcomes.length],
      owner: ["MK", "YL", "SRE", "DATA"][index % 4]
    }));
    $("#archive-list").innerHTML = records.map((record) => `
      <article class="archive-row">
        <span class="archive-marker" aria-hidden="true"></span>
        <div><p class="archive-version">${escapeHTML(record.version)}</p><strong>${escapeHTML(record.title)}</strong></div>
        <time>${escapeHTML(record.date)}</time>
        <span class="archive-outcome">${escapeHTML(record.outcome)}</span>
        <span class="archive-owner">${escapeHTML(record.owner)}</span>
      </article>
    `).join("");
  }

  function stickyRoots() {
    return $$("[data-sticky-root]");
  }

  function directLayers(root) {
    return [...root.children].filter((element) => element.hasAttribute("data-sticky-layer"));
  }

  function measureLayer(element, modeClass) {
    const stateClasses = ["is-collapsed", "is-compact", "is-replaced"];
    const previous = stateClasses.filter((name) => element.classList.contains(name));
    stateClasses.forEach((name) => element.classList.remove(name));
    if (modeClass) element.classList.add(modeClass);
    const height = Math.max(0, Math.round(element.getBoundingClientRect().height));
    stateClasses.forEach((name) => element.classList.remove(name));
    previous.forEach((name) => element.classList.add(name));
    return height;
  }

  function detectBoundary(root) {
    const source = root.dataset.stickyRoot;
    const topEdge = root.scrollTop <= 4;
    const bottomEdge = root.scrollTop + root.clientHeight >= root.scrollHeight - 4;
    const next = Boolean(topEdge || bottomEdge);
    const previous = state.boundary.get(source) || false;
    state.boundary.set(source, next);
    return { value: next, changed: previous !== next };
  }

  function readLayers(root) {
    return directLayers(root).map((element, index) => {
      const id = element.dataset.layerId || `layer-${index}`;
      const fallback = element.dataset.fallback || "collapse";
      const policy = layerPolicies(id);
      const baseHeight = measureLayer(element, null);
      const replacementHeight = fallback === "replace" ? measureLayer(element, "is-replaced") : baseHeight;
      const compactHeight = fallback === "compact" ? measureLayer(element, "is-compact") : baseHeight;
      return {
        id,
        priority: Number(element.dataset.priority || 0),
        fallback,
        minWidth: policy.minWidth,
        baseHeight,
        replacementHeight,
        compactHeight
      };
    });
  }

  function applyPlan(root, plan) {
    root.style.setProperty("--sticky-stack-height", `${plan.stackHeight}px`);
    root.style.setProperty("--sticky-content-offset", `${plan.contentOffset}px`);
    root.style.scrollPaddingTop = `${plan.contentOffset}px`;
    const layerElements = directLayers(root);
    plan.layers.forEach((layer, index) => {
      const element = layerElements[index];
      if (!element) return;
      element.style.top = layer.mode === "collapsed" ? "0px" : `${layer.top}px`;
      element.classList.toggle("is-collapsed", layer.mode === "collapsed");
      element.classList.toggle("is-compact", layer.mode === "compact");
      element.classList.toggle("is-replaced", layer.mode === "replaced");
      element.setAttribute("aria-hidden", layer.mode === "collapsed" ? "true" : "false");
      if (layer.mode === "collapsed") element.setAttribute("inert", "");
      else element.removeAttribute("inert");
    });
    const hasCollapsed = plan.layers.some((layer) => layer.mode === "collapsed");
    root.classList.toggle("has-collapsed-layer", hasCollapsed);
    state.plans.set(plan.source, plan);
  }

  function refreshRoot(root, options = {}) {
    const source = root.dataset.stickyRoot;
    const boundary = state.boundary.has(source)
      ? state.boundary.get(source)
      : detectBoundary(root).value;
    const plan = coordinator.resolve({
      source,
      width: root.clientWidth,
      height: root.clientHeight,
      boundary,
      layers: readLayers(root)
    });
    applyPlan(root, plan);
    if (source === "main-scroll") {
      updateTelemetry(plan);
      updateChapterReading(root, plan);
    }
    if (source === state.inspectorSource) updateInspector(plan);
    if (options.sync !== false) scheduleApiSync(source);
    return plan;
  }

  function refreshAll() {
    clearTimeout(state.measureTimer);
    stickyRoots().forEach((root) => refreshRoot(root));
    renderOverflowMenu();
  }

  function scheduleRefresh(delay = 60) {
    clearTimeout(state.measureTimer);
    state.measureTimer = setTimeout(refreshAll, delay);
  }

  function updateTelemetry(plan) {
    const root = $("#main-scroll");
    const maxScroll = Math.max(1, root.scrollHeight - root.clientHeight);
    const percent = Math.round((root.scrollTop / maxScroll) * 100);
    $("#telemetry-percent").textContent = `${percent}%`;
    $("#telemetry-fill").style.width = `${percent}%`;
    $("#telemetry-height").textContent = `${plan.stackHeight}px`;
    $("#telemetry-boundary").textContent = plan.boundaryRestored ? "边界 · 已展开" : "滚动中";
  }

  function updateChapterReading(root, plan) {
    if (!state.catalog) return;
    const rootTop = root.getBoundingClientRect().top;
    const safeLine = rootTop + plan.contentOffset + 48;
    let currentIndex = 0;
    state.catalog.sections.forEach((section, index) => {
      const element = document.getElementById(section.id);
      if (!element || element.classList.contains("is-filtered-out")) return;
      if (element.getBoundingClientRect().top <= safeLine) currentIndex = index;
    });
    const section = state.catalog.sections[currentIndex];
    if (!section) return;
    const nested = document.getElementById("nested-demo");
    const reading = nested && nested.getBoundingClientRect().top <= safeLine
      ? {
          id: "nested-demo",
          number: "↳",
          nav: "嵌套滚动",
          title: "嵌套滚动示例",
          kicker: "NESTED SCROLL",
          summary: "内层横幅、章节标题与工具栏拥有独立的粘性预算。"
        }
      : section;
    if (state.activeSection !== reading.id) {
      state.activeSection = reading.id;
      $("#chapter-title").textContent = reading.title;
      $("#chapter-condensed").textContent = `${reading.number} · ${reading.nav}`;
      $("#chapter-kicker").textContent = reading.kicker;
      $("#chapter-number").textContent = reading.id === "nested-demo" ? "EX. 01" : `CH. ${reading.number}`;
      $("#chapter-summary").textContent = reading.summary;
      $("#route-current").textContent = reading.nav;
      $("#telemetry-section").textContent = reading.nav;
      $$(".catalog-link[data-jump]").forEach((link) => {
        link.classList.toggle("is-active", link.dataset.jump === reading.id);
      });
    }
    const progress = (currentIndex + 1) / state.catalog.sections.length;
    $("#progress-label").textContent = `${section.number} / ${String(state.catalog.sections.length).padStart(2, "0")}`;
    $("#progress-fill").style.width = `${Math.round(progress * 100)}%`;
  }

  function updateInspector(plan) {
    if (!plan) return;
    $("#inspector-source").textContent = plan.source;
    $("#inspector-budget").textContent = `${plan.stackHeight} / ${plan.budget}px`;
    $("#inspector-boundary").textContent = plan.boundaryRestored ? "已强制展开" : "无";
    $("#inspector-stack").innerHTML = plan.layers.map((layer) => `
      <div class="inspector-row mode-${escapeHTML(layer.mode)}">
        <span class="policy-rank">${layer.priority}</span>
        <div><strong>${escapeHTML(layer.id)}</strong><small>${escapeHTML(layer.fallback)} · top ${layer.top}px</small></div>
        <span class="policy-mode">${layer.mode}</span>
        <span class="policy-height">${layer.height}px</span>
      </div>
    `).join("");
  }

  function selectInspectorSource(source) {
    state.inspectorSource = source;
    $$("[data-inspect-source]").forEach((button) => {
      const active = button.dataset.inspectSource === source;
      button.classList.toggle("is-active", active);
      button.setAttribute("aria-pressed", String(active));
    });
    updateInspector(state.plans.get(source));
  }

  function persistScroll(root) {
    const source = root.dataset.stickyRoot;
    writeStorage(`${STORAGE.scroll}${source}`, {
      top: root.scrollTop,
      ratio: root.scrollTop / Math.max(1, root.scrollHeight - root.clientHeight)
    });
  }

  function restoreScroll(root) {
    const saved = readStorage(`${STORAGE.scroll}${root.dataset.stickyRoot}`, null);
    if (!saved) return;
    try {
      const value = JSON.parse(saved);
      if (!Number.isFinite(value.top)) return;
      const maxScroll = Math.max(0, root.scrollHeight - root.clientHeight);
      root.scrollTop = Math.min(maxScroll, Math.max(0, value.top));
    } catch {
      // Ignore malformed local state.
    }
  }

  function targetTopWithinRoot(target, root) {
    return target.getBoundingClientRect().top - root.getBoundingClientRect().top + root.scrollTop;
  }

  function focusJumpTarget(target) {
    const focusable = target.matches("h2, h3, [tabindex]")
      ? target
      : target.querySelector("h3, h2, [tabindex='-1']");
    if (focusable) focusable.focus({ preventScroll: true });
  }

  function ensureTargetUnobscured(target, root) {
    const plan = state.plans.get(root.dataset.stickyRoot);
    if (!plan) return;
    const safeTop = root.getBoundingClientRect().top + plan.contentOffset + 4;
    const targetTop = target.getBoundingClientRect().top;
    if (targetTop < safeTop) {
      root.scrollBy({ top: targetTop - safeTop, behavior: "auto" });
    }
  }

  function jumpTo(targetId, options = {}) {
    const target = document.getElementById(targetId);
    if (!target) return false;
    const root = target.closest("[data-sticky-root]") || $("#main-scroll");
    refreshRoot(root, { sync: false });
    const plan = state.plans.get(root.dataset.stickyRoot);
    const destination = Math.max(0, targetTopWithinRoot(target, root) - plan.contentOffset);
    root.scrollTo({ top: destination, behavior: options.instant || prefersReducedMotion ? "auto" : "smooth" });
    if (options.updateHash !== false && location.hash !== `#${targetId}`) {
      history.replaceState(null, "", `#${targetId}`);
    }
    focusJumpTarget(target);
    setTimeout(() => {
      refreshRoot(root, { sync: false });
      ensureTargetUnobscured(target, root);
      focusJumpTarget(target);
    }, options.instant || prefersReducedMotion ? 80 : 520);
    return true;
  }

  function planPayload(plan) {
    return {
      source: plan.source,
      idempotencyKey: `${plan.source}:${plan.fingerprint}`,
      revision: plan.createdAt || coordinator.sequence,
      viewport: { width: plan.width, height: plan.height, budget: plan.budget },
      stack: plan.layers.map((layer) => ({
        id: layer.id,
        priority: layer.priority,
        mode: layer.mode,
        top: layer.top,
        height: layer.height
      })),
      decision: plan.stackHeight > plan.budget ? "pressure" : plan.boundaryRestored ? "boundary-expanded" : "fitted"
    };
  }

  function updateApiLight(kind) {
    const light = $("#api-light");
    light.className = `api-light is-${kind}`;
  }

  function updateSimulatorStatus(text, tone = "neutral") {
    const status = $("#simulator-status");
    status.textContent = text;
    status.dataset.tone = tone;
  }

  function updateSceneUI(scene) {
    if (!scene) return;
    state.scene.mode = scene.mode;
    const labels = { normal: "正常", delayed: "延迟", fault: "故障" };
    $("#scene-trigger-label").textContent = labels[scene.mode] || scene.mode;
    $("#scene-trigger").dataset.mode = scene.mode;
    $$(".scene-switcher button").forEach((button) => {
      const active = button.dataset.scene === scene.mode;
      button.setAttribute("aria-pressed", String(active));
      button.classList.toggle("is-active", active);
    });
    if (!state.scene.busy) {
      updateApiLight(scene.mode);
      const copy = {
        normal: "本地协调即时确认 · 同一来源只提交一次。",
        delayed: "接口模拟延迟 · 页面继续使用本地协调结果。",
        fault: "接口模拟故障 · 本地布局不会因此回退或消失。"
      };
      updateSimulatorStatus(copy[scene.mode] || copy.normal, scene.mode === "fault" ? "danger" : "neutral");
    }
  }

  async function fetchScene() {
    try {
      const response = await fetch("/api/simulator/scene", { headers: { Accept: "application/json" } });
      if (!response.ok) throw new Error(`scene ${response.status}`);
      const body = await response.json();
      updateSceneUI(body.scene);
      writeStorage(STORAGE.scene, body.scene.mode);
    } catch (error) {
      state.api.lastError = error;
      updateApiLight("fault");
      updateSimulatorStatus("Go 模拟器不可达 · 使用本地协调器。", "danger");
    }
  }

  async function setScene(mode) {
    if (state.scene.busy) return;
    state.scene.busy = true;
    updateApiLight("busy");
    $$(".scene-switcher button").forEach((button) => { button.disabled = true; });
    updateSimulatorStatus(`正在切换为${mode === "fault" ? "故障" : mode === "delayed" ? "延迟" : "正常"}场景…`, "busy");
    try {
      const response = await fetch("/api/simulator/scene", {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "application/json" },
        body: JSON.stringify({ mode, delayMs: mode === "delayed" ? 1200 : 0, faultCode: mode === "fault" ? "UPSTREAM_UNAVAILABLE" : "" })
      });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error?.message || `场景切换失败 (${response.status})`);
      state.api.results.clear();
      state.scene.last = null;
      updateSceneUI(body.scene);
      writeStorage(STORAGE.scene, body.scene.mode);
      const plan = state.plans.get("main-scroll");
      if (plan) syncPlan("main-scroll", { force: true });
    } catch (error) {
      updateApiLight("fault");
      updateSimulatorStatus(`场景切换失败：${error.message}`, "danger");
    } finally {
      state.scene.busy = false;
      $$(".scene-switcher button").forEach((button) => { button.disabled = false; });
    }
  }

  function scheduleApiSync(source) {
    const plan = state.plans.get(source);
    if (!plan || !state.initialized) return;
    clearTimeout(state.api.timers.get(source));
    state.api.timers.set(source, setTimeout(() => syncPlan(source), 420));
  }

  async function syncPlan(source, options = {}) {
    const plan = state.plans.get(source);
    if (!plan) return null;
    const key = `${source}:${plan.fingerprint}`;
    if (!options.force && state.api.results.has(key)) {
      return state.api.results.get(key);
    }
    if (state.api.inFlight.has(source)) {
      return state.api.inFlight.get(source);
    }

    const requestedFingerprint = plan.fingerprint;
    const request = (async () => {
      updateApiLight("busy");
      if (source === "main-scroll") updateSimulatorStatus("协调请求已锁定 · 同一来源只保留一个结果…", "busy");
      const response = await fetch("/api/coordinator/resolve", {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "application/json" },
        body: JSON.stringify(planPayload(plan))
      });
      let body;
      try {
        body = await response.json();
      } catch {
        body = { ok: false, error: { code: "INVALID_RESPONSE", message: "模拟器返回了非 JSON 响应。" } };
      }
      body.httpStatus = response.status;
      state.api.results.set(key, body);
      state.scene.last = body;
      if (response.ok) {
        updateApiLight(body.mode);
        const cacheText = body.cached ? "幂等命中 · 复用同一来源结果" : "Go 模拟器已确认";
        updateSimulatorStatus(`${cacheText} · ${body.mode} · REV ${body.revision}`, "ok");
      } else {
        updateApiLight("fault");
        updateSimulatorStatus(`故障 ${response.status} · ${body.error?.code || "SIMULATOR_ERROR"} · 本地布局保留`, "danger");
      }
      return body;
    })().catch((error) => {
      state.api.lastError = error;
      updateApiLight("fault");
      updateSimulatorStatus("接口连接中断 · 使用本地协调结果。", "danger");
      return { ok: false, error: { code: "NETWORK", message: error.message }, httpStatus: 0 };
    });

    state.api.inFlight.set(source, request);
    request.finally(() => {
      state.api.inFlight.delete(source);
      const latest = state.plans.get(source);
      if (latest && latest.fingerprint !== requestedFingerprint) scheduleApiSync(source);
    });
    return request;
  }

  function showToast(message) {
    const toast = $("#toast");
    toast.textContent = message;
    toast.classList.add("is-visible");
    clearTimeout(showToast.timer);
    showToast.timer = setTimeout(() => toast.classList.remove("is-visible"), 2400);
  }

  function copyText(text) {
    if (navigator.clipboard && window.isSecureContext) {
      return navigator.clipboard.writeText(text);
    }
    const input = document.createElement("textarea");
    input.value = text;
    input.style.position = "fixed";
    input.style.opacity = "0";
    document.body.append(input);
    input.select();
    document.execCommand("copy");
    input.remove();
    return Promise.resolve();
  }

  async function copySectionLink(sectionId) {
    const url = `${location.origin}${location.pathname}#${sectionId}`;
    try {
      await copyText(url);
      showToast(`已复制 ${sectionId} 的本地链接`);
    } catch {
      showToast("复制失败，请使用浏览器地址栏");
    }
  }

  function renderOverflowMenu() {
    const plan = state.plans.get("main-scroll");
    const collapsed = Boolean(plan && plan.layers.some((layer) => layer.mode === "collapsed"));
    const button = $("#toolbar-overflow");
    button.toggleAttribute("hidden", !collapsed);
    if (!collapsed) closeOverflowMenu();
    $("#overflow-menu").innerHTML = `
      <p class="menu-kicker">次级工具栏已折叠</p>
      <div class="menu-filter-row">
        ${state.catalog.toolbar.filters.map((filter) => `<button type="button" role="menuitemcheckbox" data-filter-overflow="${escapeHTML(filter.id)}" aria-checked="${state.quickFilter === filter.id}">${escapeHTML(filter.label)}</button>`).join("")}
      </div>
      <button type="button" role="menuitem" data-overflow="inspect"><span>◎</span>打开协调检查器</button>
      <button type="button" role="menuitem" data-overflow="copy"><span>↗</span>复制当前章节链接</button>
      <button type="button" role="menuitem" data-overflow="density"><span>≡</span>${state.density === "compact" ? "切换为舒适密度" : "切换为紧凑密度"}</button>
      <button type="button" role="menuitem" data-overflow="boundary"><span>⇣</span>滚动到边界恢复展开</button>
      <p class="menu-note">宽度恢复后按原始优先级重新展开。</p>
    `;
  }

  function openOverflowMenu() {
    const menu = $("#overflow-menu");
    const button = $("#toolbar-overflow");
    if (button.hidden) return;
    renderOverflowMenu();
    const rect = button.getBoundingClientRect();
    menu.style.top = `${Math.round(rect.bottom + 8)}px`;
    menu.style.right = `${Math.max(12, Math.round(window.innerWidth - rect.right))}px`;
    menu.hidden = false;
    button.setAttribute("aria-expanded", "true");
  }

  function closeOverflowMenu() {
    const menu = $("#overflow-menu");
    if (!menu) return;
    menu.hidden = true;
    const button = $("#toolbar-overflow");
    if (button) button.setAttribute("aria-expanded", "false");
  }

  function applyScale(index) {
    state.scaleIndex = StickyCoordinator.clamp(index, 0, SCALE_STEPS.length - 1);
    const scale = SCALE_STEPS[state.scaleIndex];
    document.documentElement.style.setProperty("--type-scale", scale);
    $("#scale-value").textContent = `${Math.round(scale * 100)}%`;
    $("#scale-down").disabled = state.scaleIndex === 0;
    $("#scale-up").disabled = state.scaleIndex === SCALE_STEPS.length - 1;
    writeStorage(STORAGE.scale, scale);
    if (state.initialized) scheduleRefresh(90);
  }

  function applyDensity(density) {
    state.density = density === "compact" ? "compact" : "comfortable";
    document.body.dataset.density = state.density;
    $("#density-toggle").setAttribute("aria-pressed", String(state.density === "compact"));
    $("#density-toggle .button-label").textContent = state.density === "compact" ? "舒适" : "紧凑";
    writeStorage(STORAGE.density, state.density);
    if (state.initialized) scheduleRefresh(90);
  }

  function applyView(view) {
    state.view = view;
    $$(".tab-button").forEach((button) => {
      const active = button.dataset.view === view;
      button.classList.toggle("is-active", active);
      button.setAttribute("aria-pressed", String(active));
    });
    const sections = $$(".doc-section");
    sections.forEach((section) => {
      const visible = view === "all" || section.dataset.group === view;
      section.classList.toggle("is-filtered-out", !visible);
    });
    $$(".catalog-link[data-jump]").forEach((link) => {
      const target = document.getElementById(link.dataset.jump);
      const section = target?.closest(".doc-section") || target;
      const visible = view === "all" || !section?.dataset.group || section.dataset.group === view;
      link.classList.toggle("is-filtered-out", !visible);
    });
    const count = sections.filter((section) => !section.classList.contains("is-filtered-out")).length;
    $("#filter-state").textContent = `显示 ${count} 章`;
    scheduleRefresh(50);
  }

  function applyQuickFilter(filterId) {
    const active = state.quickFilter === filterId ? "all" : filterId;
    state.quickFilter = active;
    $$(".filter-chip").forEach((chip) => {
      const pressed = chip.dataset.filter === active;
      chip.classList.toggle("is-active", pressed);
      chip.setAttribute("aria-pressed", String(pressed));
    });
    const destination = { blocking: "readiness", decisions: "overview", templates: "reference" };
    if (destination[active]) jumpTo(destination[active]);
    const copy = { blocking: "已定位到阻断项", decisions: "已定位到本轮决策", templates: "已定位到模板与口径" };
    showToast(copy[active] || "已清除筛选");
    if (!$("#overflow-menu").hidden) renderOverflowMenu();
  }

  function applySearch(query) {
    const normalized = query.trim().toLowerCase();
    let visible = 0;
    $$(".catalog-link[data-jump]").forEach((link) => {
      const match = normalized === "" || link.textContent.toLowerCase().includes(normalized);
      link.classList.toggle("is-search-hidden", !match);
      if (match) visible += 1;
    });
    $("#catalog-count").textContent = normalized ? `${visible} 项匹配` : `${state.catalog.sections.length} 章`;
  }

  function activeSectionIndex() {
    return state.catalog?.sections.findIndex((section) => section.id === state.activeSection) ?? 0;
  }

  function jumpRelative(offset) {
    if (!state.catalog) return;
    const sections = state.catalog.sections;
    let index = activeSectionIndex();
    if (index < 0) {
      if (offset > 0) {
        showToast("已经到达目录末尾");
        return;
      }
      index = sections.length;
    }
    const next = StickyCoordinator.clamp(index + offset, 0, sections.length - 1);
    jumpTo(sections[next].id);
  }

  function updateChecklist(input) {
    const row = input.closest(".check-row");
    row.classList.toggle("is-checked", input.checked);
    const checked = $$(".check-row input:checked").length;
    const total = $$(".check-row input").length;
    showToast(`就绪检查 ${checked} / ${total} 已完成`);
  }

  function setRail(open) {
    document.body.classList.toggle("rail-open", open);
    $("#catalog-toggle").setAttribute("aria-expanded", String(open));
  }

  function setInspector(open) {
    state.inspecting = open;
    $("#inspector").classList.toggle("is-open", open);
    $("#open-inspector").setAttribute("aria-expanded", String(open));
    if (open) {
      const plan = state.plans.get(state.inspectorSource);
      updateInspector(plan);
    }
  }

  function handleRootScroll(root) {
    const source = root.dataset.stickyRoot;
    const edge = detectBoundary(root);
    if (edge.changed) refreshRoot(root, { sync: false });
    const plan = state.plans.get(source);
    if (source === "main-scroll" && plan) {
      updateTelemetry(plan);
      updateChapterReading(root, plan);
    }
    if (source === "nested-archive") {
      const label = $("#inner-state");
      if (root.scrollTop <= 4) label.textContent = "内层顶部";
      else if (root.scrollTop + root.clientHeight >= root.scrollHeight - 4) label.textContent = "内层底部";
      else label.textContent = `内层 ${Math.round((root.scrollTop / Math.max(1, root.scrollHeight - root.clientHeight)) * 100)}%`;
    }
    clearTimeout(root._persistTimer);
    root._persistTimer = setTimeout(() => persistScroll(root), 260);
  }

  function wireScrollRoot(root) {
    let queued = false;
    root.addEventListener("scroll", () => {
      if (queued) return;
      queued = true;
      requestAnimationFrame(() => {
        queued = false;
        handleRootScroll(root);
      });
    }, { passive: true });
  }

  function wireEvents() {
    document.addEventListener("click", (event) => {
      const jump = event.target.closest("[data-jump]");
      if (jump) {
        event.preventDefault();
        jumpTo(jump.dataset.jump);
        if (window.innerWidth < 1080) setRail(false);
        return;
      }

      const copySection = event.target.closest("[data-copy-section]");
      if (copySection) {
        copySectionLink(copySection.dataset.copySection);
        return;
      }

      const sceneButton = event.target.closest("[data-scene]");
      if (sceneButton) {
        setScene(sceneButton.dataset.scene);
        return;
      }

      const viewButton = event.target.closest("[data-view]");
      if (viewButton) {
        applyView(viewButton.dataset.view);
        const visible = state.catalog.sections.find((section) => {
          const element = document.getElementById(section.id);
          return !element?.classList.contains("is-filtered-out");
        });
        if (visible) jumpTo(visible.id);
        return;
      }

      const filterButton = event.target.closest("[data-filter]");
      if (filterButton) {
        applyQuickFilter(filterButton.dataset.filter);
        return;
      }

      const overflowFilter = event.target.closest("[data-filter-overflow]");
      if (overflowFilter) {
        applyQuickFilter(overflowFilter.dataset.filterOverflow);
        closeOverflowMenu();
        return;
      }

      const inspectSource = event.target.closest("[data-inspect-source]");
      if (inspectSource) {
        selectInspectorSource(inspectSource.dataset.inspectSource);
        return;
      }

      const checkInput = event.target.closest("[data-check]");
      if (checkInput) {
        setTimeout(() => updateChecklist(checkInput), 0);
      }

      const overflowAction = event.target.closest("[data-overflow]");
      if (overflowAction) {
        const action = overflowAction.dataset.overflow;
        if (action === "inspect") setInspector(true);
        if (action === "copy") copySectionLink(state.activeSection);
        if (action === "density") applyDensity(state.density === "compact" ? "comfortable" : "compact");
        if (action === "boundary") {
          const root = $("#main-scroll");
          const nearTop = root.scrollTop < (root.scrollHeight - root.clientHeight) / 2;
          if (nearTop) jumpTo("overview");
          else jumpTo("nested-demo");
          showToast(nearTop ? "已回到顶部边界，导航恢复展开" : "已接近底部边界，导航恢复展开");
        }
        closeOverflowMenu();
        return;
      }

      if (!event.target.closest("#overflow-menu") && !event.target.closest("#toolbar-overflow")) closeOverflowMenu();
    });

    $("#catalog-toggle").addEventListener("click", () => setRail(!document.body.classList.contains("rail-open")));
    $("#rail-close").addEventListener("click", () => setRail(false));
    $("#rail-scrim").addEventListener("click", () => setRail(false));
    $("#scene-trigger").addEventListener("click", () => {
      if (window.innerWidth < 1080) setRail(true);
      const card = $(".simulator-card");
      card.classList.add("is-pulsing");
      card.scrollIntoView({ behavior: prefersReducedMotion ? "auto" : "smooth", block: "center" });
      const active = $(".scene-switcher button.is-active");
      setTimeout(() => {
        active?.focus({ preventScroll: true });
        card.classList.remove("is-pulsing");
      }, prefersReducedMotion ? 30 : 420);
    });
    $("#scale-down").addEventListener("click", () => applyScale(state.scaleIndex - 1));
    $("#scale-up").addEventListener("click", () => applyScale(state.scaleIndex + 1));
    $("#density-toggle").addEventListener("click", () => applyDensity(state.density === "compact" ? "comfortable" : "compact"));
    $("#open-inspector").addEventListener("click", () => setInspector(true));
    $("#inspector-close").addEventListener("click", () => setInspector(false));
    $("#copy-link").addEventListener("click", () => copySectionLink(state.activeSection));
    $("#resolve-now").addEventListener("click", () => syncPlan("main-scroll", { force: true }));
    $("#toolbar-overflow").addEventListener("click", (event) => {
      event.stopPropagation();
      if ($("#overflow-menu").hidden) openOverflowMenu();
      else closeOverflowMenu();
    });
    $("#catalog-search").addEventListener("input", (event) => applySearch(event.target.value));
    window.addEventListener("hashchange", () => {
      const target = location.hash.slice(1);
      if (target && document.getElementById(target)) jumpTo(target, { updateHash: false });
    });

    document.addEventListener("keydown", (event) => {
      const typing = event.target.matches("input, textarea, select") || event.target.isContentEditable;
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        $("#catalog-search").focus();
        $("#catalog-search").select();
        return;
      }
      if (event.key === "Escape") {
        closeOverflowMenu();
        setInspector(false);
        if (window.innerWidth < 1080) setRail(false);
        return;
      }
      if (typing) return;
      if (event.key.toLowerCase() === "j" || event.key === "]") {
        event.preventDefault();
        jumpRelative(1);
      } else if (event.key.toLowerCase() === "k" || event.key === "[") {
        event.preventDefault();
        jumpRelative(-1);
      }
    });
  }

  function wireObservers() {
    stickyRoots().forEach(wireScrollRoot);
    if ("ResizeObserver" in window) {
      const observer = new ResizeObserver(() => scheduleRefresh(100));
      stickyRoots().forEach((root) => observer.observe(root));
    }
    window.addEventListener("resize", () => scheduleRefresh(120));
    window.addEventListener("beforeunload", () => stickyRoots().forEach(persistScroll));
  }

  async function loadCatalog() {
    const response = await fetch("/api/catalog", { headers: { Accept: "application/json" } });
    if (!response.ok) throw new Error(`本地目录读取失败 (${response.status})`);
    const catalog = await response.json();
    if (!Array.isArray(catalog.sections) || !catalog.sections.length) throw new Error("本地目录为空");
    return catalog;
  }

  async function boot() {
    applyScale(state.scaleIndex);
    applyDensity(state.density);
    updateSceneUI({ mode: state.scene.mode });
    try {
      state.catalog = await loadCatalog();
    } catch (error) {
      updateApiLight("fault");
      $("#simulator-status").textContent = `本地目录不可用：${error.message}`;
      $("#catalog-nav").innerHTML = `<p class="catalog-error">无法读取本地页面目录。</p>`;
      return;
    }

    renderCatalogNav();
    renderToolbars();
    renderSections();
    renderArchive();
    $("#updated-at").textContent = state.catalog.updatedAt;
    $("#doc-owner").textContent = state.catalog.owner;
    wireEvents();
    wireObservers();
    await fetchScene();
    state.initialized = true;

    requestAnimationFrame(() => {
      const hashTarget = location.hash ? location.hash.slice(1) : "";
      if (!document.getElementById(hashTarget)) stickyRoots().forEach(restoreScroll);
      refreshAll();
      if (hashTarget && document.getElementById(hashTarget)) {
        setTimeout(() => jumpTo(hashTarget, { instant: true, updateHash: false }), 120);
      }
      setTimeout(() => {
        stickyRoots().forEach((root) => syncPlan(root.dataset.stickyRoot));
      }, 500);
    });

    window.__STICKY_NAV__ = {
      state,
      coordinator,
      refreshAll,
      jumpTo,
      setScene,
      syncPlan,
      planFor: (source = "main-scroll") => state.plans.get(source),
      snapshot: () => ({
        activeSection: state.activeSection,
        scale: SCALE_STEPS[state.scaleIndex],
        density: state.density,
        scene: state.scene,
        coordinator: coordinator.snapshot(),
        plans: [...state.plans.values()]
      })
    };
  }

  boot();
})();
