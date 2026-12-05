/* Density Console front-end controller.
 * Responsibilities:
 *  - three preset density levels + independently stored custom sizes
 *  - preserve selection / expanded rows / scroll anchor across density changes
 *  - anchor-compensated async insertion
 *  - regulator queue / dependencies / recovery drawer talking to the Go service
 */
(function () {
  "use strict";

  const HIT_TARGET = 44;
  const PRESET_TOKENS = {
    relaxed: { rowHeight: 56, spacing: 16, iconSize: 20, fontSize: 15, hitTarget: HIT_TARGET },
    standard: { rowHeight: 48, spacing: 12, iconSize: 18, fontSize: 14, hitTarget: HIT_TARGET },
    compact: { rowHeight: 40, spacing: 8, iconSize: 16, fontSize: 13, hitTarget: HIT_TARGET },
  };
  const DENSITY_LABELS = { relaxed: "宽松", standard: "标准", compact: "紧凑", custom: "自定义" };
  const DEP_LABELS = {
    "preset-catalog": "预设档位目录",
    "custom-store": "自定义间距存储（独立来源）",
    "density-config": "密度调节器配置",
  };
  const KIND_LABELS = {
    preset: "切换预设", custom: "写入自定义", reset: "重置来源",
    apply: "密度调节", recover: "恢复队列", restore: "恢复旧版",
  };
  const STATUS_LABELS = {
    pending: "待定 · 队列中", queued: "队列中", applied: "已生效",
    blocked: "已拦截", failed: "失败",
  };

  const STORAGE_KEYS = {
    preset: "density-console:preset:v1",
    custom: "density-console:custom:v1",
    view: "density-console:view:v1",
  };

  const ICONS = {
    check: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg>',
    chevron: '<svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m9 6 6 6-6 6"/></svg>',
    checkCircle: '<svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="m8.5 12.2 2.4 2.4 4.7-5"/></svg>',
  };

  const $ = (selector, root) => (root || document).querySelector(selector);
  const $$ = (selector, root) => Array.from((root || document).querySelectorAll(selector));

  function escapeHtml(value) {
    return String(value == null ? "" : value)
      .replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;").replace(/'/g, "&#39;");
  }
  function escapeAttr(value) { return escapeHtml(value); }

  function storageGet(key) {
    try { const raw = localStorage.getItem(key); return raw ? JSON.parse(raw) : null; }
    catch (_) { return null; }
  }
  function storageSet(key, value) {
    try { localStorage.setItem(key, JSON.stringify(value)); } catch (_) { /* private mode */ }
  }
  function storageRemove(key) {
    try { localStorage.removeItem(key); } catch (_) { /* ignore */ }
  }

  async function api(path, options) {
    const opts = Object.assign({ headers: {} }, options || {});
    if (opts.body && typeof opts.body !== "string") {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(opts.body);
    }
    const resp = await fetch(path, opts);
    let data = null;
    const text = await resp.text();
    if (text) { try { data = JSON.parse(text); } catch (_) { data = { raw: text }; } }
    if (!resp.ok) {
      const err = new Error((data && (data.error || data.message)) || ("HTTP " + resp.status));
      err.status = resp.status;
      err.data = data;
      throw err;
    }
    return data;
  }

  let toastTimer = null;
  function toast(message, kind) {
    const el = $("#toast");
    if (!el) return;
    el.textContent = message;
    el.dataset.kind = kind || "info";
    el.hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { el.hidden = true; }, 3600);
  }
  function announce(message) {
    const live = $("#live-region");
    if (live) live.textContent = message;
  }

  const savedPreset = storageGet(STORAGE_KEYS.preset);
  const savedCustom = storageGet(STORAGE_KEYS.custom);
  const savedView = storageGet(STORAGE_KEYS.view) || {};

  const state = {
    serverState: null,
    items: [],
    mode: savedCustom && savedCustom.tokens ? "custom" : (savedPreset && PRESET_TOKENS[savedPreset.preset] ? savedPreset.preset : "standard"),
    tokens: savedCustom && savedCustom.tokens ? savedCustom.tokens : PRESET_TOKENS[
      (savedPreset && PRESET_TOKENS[savedPreset.preset]) ? savedPreset.preset : "standard"],
    customTokens: savedCustom && savedCustom.tokens ? savedCustom.tokens : null,
    lastPreset: savedPreset && PRESET_TOKENS[savedPreset.preset] ? savedPreset.preset : "standard",
    selected: new Set(Array.isArray(savedView.selected) ? savedView.selected : []),
    expanded: new Set(Array.isArray(savedView.expanded) ? savedView.expanded : []),
    filter: "all",
    query: "",
    queue: [],
    deps: {},
    feedTimer: null,
    inserting: false,
    drawerOpen: false,
    customSubmitTimer: null,
    lastAnchor: null,
  };

  function saveView() {
    storageSet(STORAGE_KEYS.view, { selected: Array.from(state.selected), expanded: Array.from(state.expanded) });
  }
  /* ---------------- Scroll anchor preservation ---------------- */

  function listScroller() { return $("#item-list"); }

  // Capture the topmost visible row as the scroll anchor. The anchor is an
  // item id plus its visual offset inside the scroll viewport.
  function captureAnchor(scroller) {
    if (!scroller) return null;
    const sr = scroller.getBoundingClientRect();
    const rows = Array.from(scroller.querySelectorAll(".row[data-id]"));
    let clippedTopmost = null;
    let clippedTop = Infinity;
    let firstFullyTop = null;
    for (const el of rows) {
      const r = el.getBoundingClientRect();
      if (r.bottom <= sr.top + 1 || r.top >= sr.bottom - 1) continue;
      const visualTop = r.top - sr.top;
      if (visualTop < clippedTop) { clippedTop = visualTop; clippedTopmost = el; }
      // Prefer the first row whose top edge is at/below the viewport top:
      // it stays fully visible after density reflow and is a stable anchor.
      if (firstFullyTop === null && visualTop >= -1) firstFullyTop = el;
    }
    const anchorEl = firstFullyTop || clippedTopmost;
    if (!anchorEl) return { id: null, scrollTop: scroller.scrollTop, offset: 0 };
    const rect = anchorEl.getBoundingClientRect();
    return { id: anchorEl.dataset.id, offset: rect.top - sr.top, scrollTop: scroller.scrollTop };
  }

  function restoreAnchor(scroller, snap) {
    if (!scroller || !snap) return;
    if (!snap.id) { scroller.scrollTop = snap.scrollTop || 0; return; }
    const el = scroller.querySelector('.row[data-id="' + CSS.escape(snap.id) + '"]');
    if (!el) return;
    const sr = scroller.getBoundingClientRect();
    const currentOffset = el.getBoundingClientRect().top - sr.top;
    scroller.scrollTop += currentOffset - snap.offset;
  }

  // Run a DOM/layout mutation while keeping the anchor item at the same
  // visual position. Synchronous restore covers the forced reflow from CSS
  // variable changes; two rAF corrections cover late layout.
  function preserveScrollAnchor(mutate) {
    const scroller = listScroller();
    const snap = captureAnchor(scroller);
    state.lastAnchor = snap;
    mutate();
    restoreAnchor(scroller, snap);
    requestAnimationFrame(() => restoreAnchor(scroller, snap));
    requestAnimationFrame(() => requestAnimationFrame(() => restoreAnchor(scroller, snap)));
    return snap;
  }

  /* ---------------- Density application ---------------- */

  function applyDensity(mode, tokens) {
    const app = $("#app");
    const t = tokens || PRESET_TOKENS[mode] || state.tokens;
    state.mode = mode;
    state.tokens = t;
    app.dataset.density = mode;
    app.dataset.source = mode === "custom" ? "custom" : "preset";
    app.style.setProperty("--row-h", t.rowHeight + "px");
    app.style.setProperty("--gap", t.spacing + "px");
    app.style.setProperty("--icon", t.iconSize + "px");
    app.style.setProperty("--fs", t.fontSize + "px");
    app.style.setProperty("--hit", HIT_TARGET + "px");
    syncDensityUI();
  }

  function syncDensityUI() {
    const mode = state.mode;
    $$(".preset-btn").forEach((btn) => {
      const active = btn.dataset.preset === mode;
      btn.classList.toggle("is-active", active);
      btn.setAttribute("aria-pressed", active ? "true" : "false");
    });
    $("#density-current-name").textContent = DENSITY_LABELS[mode] || mode;
    const badge = $("#custom-badge");
    if (state.customTokens) {
      badge.hidden = false;
      badge.textContent = "自定义 " + summarizeTokens(state.customTokens);
      badge.dataset.active = mode === "custom" ? "true" : "false";
    } else {
      badge.hidden = true;
    }
    $("#custom-panel").dataset.active = mode === "custom" ? "true" : "false";
    const sliderTokens = mode === "custom" && state.tokens ? state.tokens
      : PRESET_TOKENS[state.lastPreset] || PRESET_TOKENS.standard;
    setSlider("rowHeight", sliderTokens.rowHeight);
    setSlider("spacing", sliderTokens.spacing);
    setSlider("iconSize", sliderTokens.iconSize);
    setSlider("fontSize", sliderTokens.fontSize);
  }

  function summarizeTokens(t) {
    return t.rowHeight + "/" + t.spacing + "/" + t.iconSize + "/" + t.fontSize;
  }

  function setSlider(name, value) {
    const input = $("#slider-" + name);
    const out = $("#out-" + name);
    if (input) input.value = value;
    if (out) out.textContent = String(value);
  }

  function readSliders() {
    return {
      rowHeight: Number($("#slider-rowHeight").value),
      spacing: Number($("#slider-spacing").value),
      iconSize: Number($("#slider-iconSize").value),
      fontSize: Number($("#slider-fontSize").value),
      hitTarget: HIT_TARGET,
    };
  }

  async function submitDensityChange(body, { quiet } = {}) {
    try {
      const data = await api("/api/density/changes", { method: "POST", body });
      if (data && data.state) state.serverState = data.state;
      if (data && data.status === "pending") {
        toast("密度调节依赖未满足，已转入可恢复队列并保留待定", "queued");
        announce("密度调节已进入恢复队列，状态为待定");
      } else if (!quiet) {
        announce(data && data.message ? data.message : "密度调节已生效");
      }
      refreshQueue();
      return data;
    } catch (err) {
      setConnStatus("offline");
      toast("本地调节器请求失败：" + err.message + "（界面已按本地设置生效）", "blocked");
      return null;
    }
  }

  function selectPreset(presetId) {
    if (!PRESET_TOKENS[presetId]) return;
    state.lastPreset = presetId;
    storageSet(STORAGE_KEYS.preset, { preset: presetId, at: new Date().toISOString() });
    preserveScrollAnchor(() => applyDensity(presetId, PRESET_TOKENS[presetId]));
    announce("密度已切换为" + DENSITY_LABELS[presetId] + "档，选择、展开项与滚动锚点保持");
    submitDensityChange({ kind: "preset", preset: presetId });
  }

  function onCustomSliderInput() {
    const tokens = readSliders();
    state.customTokens = tokens;
    storageSet(STORAGE_KEYS.custom, { tokens, at: new Date().toISOString() });
    preserveScrollAnchor(() => applyDensity("custom", tokens));
    clearTimeout(state.customSubmitTimer);
    state.customSubmitTimer = setTimeout(() => {
      submitDensityChange({ kind: "custom", tokens, origin: "slider" }, { quiet: true });
    }, 500);
  }

  function applySavedCustom() {
    if (!state.customTokens) return;
    preserveScrollAnchor(() => applyDensity("custom", state.customTokens));
    announce("已重新应用保存的自定义尺寸");
    submitDensityChange({ kind: "custom", tokens: state.customTokens, origin: "badge" });
  }

  async function resetSource(source) {
    const label = source === "custom" ? "自定义" : "预设档位";
    try {
      const data = await api("/api/density/reset", { method: "POST", body: { source } });
      if (data && data.state) state.serverState = data.state;
      if (data && data.status === "pending") {
        toast("重置" + label + "的调节依赖缺失，已进入恢复队列", "queued");
        refreshQueue();
        return;
      }
    } catch (err) {
      setConnStatus("offline");
      toast("重置请求失败：" + err.message);
    }
    if (source === "custom") {
      storageRemove(STORAGE_KEYS.custom);
      state.customTokens = null;
      const fallback = PRESET_TOKENS[state.lastPreset] ? state.lastPreset : "standard";
      preserveScrollAnchor(() => applyDensity(fallback, PRESET_TOKENS[fallback]));
      toast("已清除自定义来源记录，预设档位记录保持不变", "ok");
      announce("自定义记录已清除，预设档位未受影响");
    } else {
      state.lastPreset = "standard";
      storageSet(STORAGE_KEYS.preset, { preset: "standard", at: new Date().toISOString() });
      preserveScrollAnchor(() => applyDensity("standard", PRESET_TOKENS.standard));
      toast("已重置预设档位为标准，自定义记录保持不变", "ok");
      announce("预设档位已重置为标准，自定义记录未受影响");
    }
    refreshQueue();
  }
  /* ---------------- Data + rendering ---------------- */

  const STATUS_CLASS = { "进行中": "st-doing", "待处理": "st-todo", "已完成": "st-done", "阻塞": "st-blocked" };
  const PRIORITY_CLASS = { "高": "p-high", "中": "p-mid", "低": "p-low" };

  async function loadInitialData() {
    const [stateData, itemsData] = await Promise.all([
      api("/api/density/state").catch((err) => { setConnStatus("offline"); return null; }),
      api("/api/items").catch((err) => { toast("工单数据加载失败：" + err.message, "blocked"); return { items: [] }; }),
    ]);
    if (stateData) {
      state.serverState = stateData;
      state.deps = stateData.dependencies || {};
      state.queue = stateData.queue || [];
      setConnStatus("ok");
      renderQueue();
    }
    state.items = itemsData.items || [];
    renderAllRows();
    updateStats();
    updateSelectAll();
    updateBulkBar();
    $("#item-list").setAttribute("aria-busy", "false");
  }

  function rowHtml(item) {
    const selected = state.selected.has(item.id);
    const expanded = state.expanded.has(item.id);
    const statusCls = STATUS_CLASS[item.status] || "st-todo";
    const priCls = PRIORITY_CLASS[item.priority] || "p-low";
    const tags = (item.tags || []).map((t) => '<span class="detail-tag">' + escapeHtml(t) + "</span>").join("");
    const subtasks = (item.subtasks || []).map((st) => `
      <li class="subtask">
        <button type="button" class="check-btn hit sub-check" role="checkbox"
          aria-checked="${st.done ? "true" : "false"}"
          aria-label="子任务 ${escapeAttr(st.title)}"
          data-act="subtask" data-id="${escapeAttr(item.id)}" data-sid="${escapeAttr(st.id)}">
          <span class="check-box" aria-hidden="true">${ICONS.check}</span>
        </button>
        <span class="subtask-title${st.done ? " is-done" : ""}">${escapeHtml(st.title)}</span>
        <span class="subtask-assignee">${escapeHtml(st.assignee)}</span>
      </li>`).join("");
    return `
    <div class="row${selected ? " is-selected" : ""}${expanded ? " is-expanded" : ""}"
         data-id="${escapeAttr(item.id)}" role="listitem">
      <div class="cell-check">
        <button type="button" class="check-btn hit row-check" role="checkbox"
          aria-checked="${selected ? "true" : "false"}"
          aria-label="选择工单 ${escapeAttr(item.id)} ${escapeAttr(item.title)}"
          data-act="select" data-id="${escapeAttr(item.id)}">
          <span class="check-box" aria-hidden="true">${ICONS.check}</span>
        </button>
      </div>
      <div class="cell-expand">
        <button type="button" class="icon-btn hit expand-btn" aria-expanded="${expanded}"
          aria-controls="detail-${escapeAttr(item.id)}"
          aria-label="${expanded ? "收起" : "展开"}工单 ${escapeAttr(item.title)}"
          data-act="expand" data-id="${escapeAttr(item.id)}">${ICONS.chevron}</button>
      </div>
      <div class="cell-title">
        <button type="button" class="title-btn" aria-expanded="${expanded}"
          aria-controls="detail-${escapeAttr(item.id)}"
          aria-label="${expanded ? "收起" : "展开"} ${escapeAttr(item.title)}"
          data-act="expand" data-id="${escapeAttr(item.id)}">
          <span class="title-text">${escapeHtml(item.title)}</span>
          <span class="title-meta">${escapeHtml(item.id)} · ${escapeHtml(item.team || "")} · ${escapeHtml((item.tags || []).join(" / "))}</span>
        </button>
      </div>
      <div class="cell-status"><span class="status-chip ${statusCls}" data-role="status">${escapeHtml(item.status)}</span></div>
      <div class="cell-priority"><span class="priority ${priCls}"><i class="p-dot" aria-hidden="true"></i>${escapeHtml(item.priority)}</span></div>
      <div class="cell-assignee"><span class="avatar" aria-hidden="true">${escapeHtml((item.assignee || "?").slice(0, 1))}</span><span class="assignee-name">${escapeHtml(item.assignee)}</span></div>
      <div class="cell-time"><time>${escapeHtml(item.updatedAt)}</time></div>
      <div class="cell-actions">
        <button type="button" class="icon-btn hit" data-act="done" data-id="${escapeAttr(item.id)}"
          aria-label="将工单 ${escapeAttr(item.title)} 标记为已完成" title="标记完成">${ICONS.checkCircle}</button>
      </div>
      <div class="row-detail" id="detail-${escapeAttr(item.id)}" ${expanded ? "" : "hidden"}>
        <p class="detail-desc">${escapeHtml(item.desc || "")}</p>
        <div class="detail-tags">${tags}</div>
        <ul class="subtask-list">${subtasks}</ul>
      </div>
    </div>`;
  }

  function renderAllRows() {
    const list = listScroller();
    list.innerHTML = state.items.map(rowHtml).join("");
    applyFilter();
  }

  function findItem(id) { return state.items.find((it) => it.id === id) || null; }

  function visibleRowElements() {
    return Array.from(listScroller().querySelectorAll(".row[data-id]")).filter((el) => !el.hidden);
  }

  function applyFilter() {
    const q = state.query.trim().toLowerCase();
    let visible = 0;
    for (const el of listScroller().querySelectorAll(".row[data-id]")) {
      const item = findItem(el.dataset.id);
      if (!item) { el.hidden = false; continue; }
      const matchFilter = state.filter === "all" || item.status === state.filter;
      const haystack = [item.id, item.title, item.assignee, item.team, (item.tags || []).join(" "), item.desc]
        .join(" ").toLowerCase();
      const matchQuery = !q || haystack.includes(q);
      const show = matchFilter && matchQuery;
      el.hidden = !show;
      if (show) visible++;
    }
    $("#list-empty").hidden = visible !== 0;
    updateSelectAll();
  }

  function updateStats() {
    const counts = { total: state.items.length, doing: 0, blocked: 0, done: 0 };
    for (const it of state.items) {
      if (it.status === "进行中") counts.doing++;
      else if (it.status === "阻塞") counts.blocked++;
      else if (it.status === "已完成") counts.done++;
    }
    $("#stat-total").textContent = String(counts.total);
    $("#stat-doing").textContent = String(counts.doing);
    $("#stat-blocked").textContent = String(counts.blocked);
    $("#stat-done").textContent = String(counts.done);
  }

  function updateSelectAll() {
    const btn = $("#select-all");
    const rows = visibleRowElements();
    const selectedVisible = rows.filter((el) => state.selected.has(el.dataset.id)).length;
    if (rows.length === 0 || selectedVisible === 0) btn.setAttribute("aria-checked", "false");
    else if (selectedVisible === rows.length) btn.setAttribute("aria-checked", "true");
    else btn.setAttribute("aria-checked", "mixed");
  }

  function updateBulkBar() {
    const bar = $("#bulk-bar");
    $("#selected-count").textContent = String(state.selected.size);
    bar.hidden = state.selected.size === 0;
  }

  function toggleSelection(id) {
    if (state.selected.has(id)) state.selected.delete(id); else state.selected.add(id);
    const row = listScroller().querySelector('.row[data-id="' + CSS.escape(id) + '"]');
    if (row) {
      row.classList.toggle("is-selected", state.selected.has(id));
      const btn = row.querySelector(".row-check");
      if (btn) btn.setAttribute("aria-checked", state.selected.has(id) ? "true" : "false");
    }
    saveView();
    updateSelectAll();
    updateBulkBar();
  }

  function toggleExpanded(id) {
    const willExpand = !state.expanded.has(id);
    if (willExpand) state.expanded.add(id); else state.expanded.delete(id);
    const row = listScroller().querySelector('.row[data-id="' + CSS.escape(id) + '"]');
    if (row) {
      row.classList.toggle("is-expanded", willExpand);
      const detail = row.querySelector(".row-detail");
      if (detail) detail.hidden = !willExpand;
      row.querySelectorAll('[data-act="expand"]').forEach((b) => b.setAttribute("aria-expanded", willExpand ? "true" : "false"));
    }
    saveView();
    announce(willExpand ? "已展开工单 " + id : "已收起工单 " + id);
  }

  function markItemDone(id) {
    const item = findItem(id);
    if (!item || item.status === "已完成") return;
    item.status = "已完成";
    const row = listScroller().querySelector('.row[data-id="' + CSS.escape(id) + '"]');
    if (row) {
      const chip = row.querySelector('[data-role="status"]');
      if (chip) { chip.textContent = "已完成"; chip.className = "status-chip st-done"; }
    }
    updateStats();
    applyFilter();
    toast("工单 " + id + " 已标记完成", "ok");
  }

  function toggleSubtask(id, sid) {
    const item = findItem(id);
    if (!item) return;
    const st = (item.subtasks || []).find((s) => s.id === sid);
    if (!st) return;
    st.done = !st.done;
    const btn = listScroller().querySelector('.sub-check[data-sid="' + CSS.escape(sid) + '"]');
    if (btn) btn.setAttribute("aria-checked", st.done ? "true" : "false");
    const title = btn ? btn.closest(".subtask").querySelector(".subtask-title") : null;
    if (title) title.classList.toggle("is-done", st.done);
    saveView();
  }

  /* ---------------- Async insertion with anchor compensation ---------------- */

  async function insertRows(count) {
    if (state.inserting) return null;
    state.inserting = true;
    const btn = $("#insert-btn");
    if (btn) btn.disabled = true;
    try {
      const data = await api("/api/items/insert", { method: "POST", body: { count: count || 2, position: "top" } });
      const inserted = data.inserted || [];
      if (!inserted.length) return data;

      // Capture the anchor immediately before DOM mutation.
      const scroller = listScroller();
      const snap = captureAnchor(scroller);

      const existing = new Set(state.items.map((it) => it.id));
      const fresh = inserted.filter((it) => !existing.has(it.id));
      // Server stores the top batch newest-first; inserting in response order
      // with afterbegin reproduces that order exactly.
      fresh.forEach((it) => {
        scroller.insertAdjacentHTML("afterbegin", rowHtml(it));
        state.items.unshift(it);
      });
      restoreAnchor(scroller, snap);
      requestAnimationFrame(() => restoreAnchor(scroller, snap));
      requestAnimationFrame(() => requestAnimationFrame(() => restoreAnchor(scroller, snap)));

      applyFilter();
      updateStats();
      updateSelectAll();
      const anchorItem = snap.id ? findItem(snap.id) : null;
      announce("后台异步插入 " + fresh.length + " 条工单，滚动锚点保持在" + (anchorItem ? "「" + anchorItem.title + "」" : "当前位置"));
      toast("已后台插入 " + fresh.length + " 条新工单，当前项锚点保持", "ok");
      return data;
    } catch (err) {
      toast("插入新工单失败：" + err.message, "blocked");
      return null;
    } finally {
      state.inserting = false;
      if (btn) btn.disabled = false;
    }
  }

  function setFeed(enabled) {
    if (state.feedTimer) { clearInterval(state.feedTimer); state.feedTimer = null; }
    if (enabled) {
      state.feedTimer = setInterval(() => { insertRows(2); }, 2500);
      toast("后台同步已开启：每 2.5 秒异步插入新工单", "ok");
      announce("后台同步已开启");
    } else {
      toast("后台同步已关闭");
      announce("后台同步已关闭");
    }
  }
  /* ---------------- Regulator drawer / queue / recovery ---------------- */

  function setConnStatus(status) {
    const el = $("#conn-status");
    if (!el) return;
    el.dataset.state = status;
    const text = $("#conn-text");
    if (text) text.textContent = status === "ok" ? "本地服务已连接" : status === "offline" ? "本地服务离线" : "连接本地服务";
  }

  function depNames() {
    const fromServer = Object.keys(state.deps || {});
    return Array.from(new Set([...Object.keys(DEP_LABELS), ...fromServer]));
  }

  function renderDeps() {
    const wrap = $("#dep-list");
    if (!wrap) return;
    wrap.innerHTML = depNames().map((name) => {
      const ready = Object.prototype.hasOwnProperty.call(state.deps, name) ? !!state.deps[name] : true;
      return `
      <div class="dep-row">
        <span class="dep-name">${escapeHtml(DEP_LABELS[name] || name)}<code>${escapeHtml(name)}</code></span>
        <button type="button" class="dep-toggle" role="switch" aria-checked="${ready ? "true" : "false"}"
          data-dep="${escapeAttr(name)}" aria-label="切换依赖 ${escapeAttr(name)} 就绪状态">
          <span class="switch-track" aria-hidden="true"><span class="switch-knob"></span></span>
          <span>${ready ? "就绪" : "缺失"}</span>
        </button>
      </div>`;
    }).join("");
  }

  function renderQueue() {
    renderDeps();
    const q = state.queue || [];
    const badge = $("#queue-badge");
    if (badge) { badge.hidden = q.length === 0; badge.textContent = String(q.length); }
    const count = $("#queue-count");
    if (count) count.textContent = String(q.length);
    const box = $("#queue-items");
    if (!box) return;
    if (!q.length) {
      box.innerHTML = '<p class="queue-empty">队列空闲：所有密度调节均已生效。</p>';
      return;
    }
    box.innerHTML = q.map((ch) => `
      <article class="queue-item" data-status="${escapeAttr(ch.status)}" data-id="${escapeAttr(ch.id)}">
        <div class="queue-item-top">
          <span class="queue-id">${escapeHtml(ch.id)}</span>
          <span class="queue-kind">${escapeHtml(KIND_LABELS[ch.kind] || ch.kind)}</span>
          <span class="status-badge" data-status="${escapeAttr(ch.status)}">${escapeHtml(STATUS_LABELS[ch.status] || ch.status)}</span>
        </div>
        <p class="queue-reason">${escapeHtml(ch.reasonText || ch.reason || "等待依赖满足")}</p>
        <div class="queue-meta">Seq #${ch.seq} · 尝试 ${ch.attempts || 0} 次${(ch.missingDeps && ch.missingDeps.length) ? " · 缺失依赖：" + ch.missingDeps.map(escapeHtml).join("、") : ""}</div>
        <div class="queue-item-actions">
          <button type="button" class="btn btn-outline btn-sm" data-retry-id="${escapeAttr(ch.id)}">本地重试</button>
        </div>
      </article>`).join("");
  }

  async function refreshQueue() {
    try {
      const d = await api("/api/density/state");
      state.serverState = d;
      state.queue = d.queue || [];
      state.deps = d.dependencies || {};
      setConnStatus("ok");
      renderQueue();
    } catch (_) {
      setConnStatus("offline");
    }
  }

  async function retryQueueItem(id) {
    try {
      const d = await api("/api/density/queue/" + encodeURIComponent(id) + "/retry", { method: "POST" });
      toast(d.status === "applied" ? "条目 " + id + " 已重试并生效" : "条目 " + id + " 依赖仍缺失，保持待定",
        d.status === "applied" ? "ok" : "queued");
      announce("队列条目 " + id + " 重试结果：" + d.status);
      await refreshQueue();
    } catch (err) {
      toast("重试失败：" + err.message, "blocked");
    }
  }

  async function drainQueue() {
    try {
      const d = await api("/api/density/queue/drain", { method: "POST" });
      toast("排空完成：生效 " + (d.appliedCount || 0) + " 条，剩余待定 " + (d.pendingCount || 0) + " 条",
        (d.pendingCount || 0) ? "queued" : "ok");
      await refreshQueue();
    } catch (err) {
      toast("排空失败：" + err.message, "blocked");
    }
  }

  async function toggleDep(name, ready) {
    try {
      const d = await api("/api/density/dependencies", { method: "POST", body: { name, ready } });
      state.deps = d.dependencies || state.deps;
      renderDeps();
      toast("依赖 " + name + " 已标记为" + (ready ? "就绪" : "缺失"), ready ? "ok" : "queued");
      if (ready) refreshQueue();
    } catch (err) {
      toast("依赖切换失败：" + err.message, "blocked");
    }
  }

  async function runRecover() {
    const rev = Number(($("#recover-rev") && $("#recover-rev").value) || 0);
    const pre = $("#recover-report");
    pre.className = "recover-report";
    pre.textContent = "正在执行恢复检查…";
    try {
      const d = await api("/api/density/recover", { method: "POST", body: { restoreRevision: rev, drainFirst: true } });
      pre.className = "recover-report";
      pre.textContent = JSON.stringify({
        ok: d.ok, blocked: d.blocked, code: d.code,
        restored: d.restored, restoreRevision: d.restoreRevision, newRevision: d.newRevision,
        applied: (d.applied || []).map((c) => c.id),
        pending: (d.pending || []).map((c) => c.id),
        blockedBy: d.blockedBy, newestUnprocessedSeq: d.newestUnprocessedSeq, message: d.message,
      }, null, 2);
      toast(d.blocked ? "恢复被拦截：存在较新未处理修改" : (d.restored ? "恢复完成，已生成新修订 " + d.newRevision : "队列恢复检查完成"),
        d.blocked ? "blocked" : "ok");
      refreshQueue();
    } catch (err) {
      const d = err.data || {};
      pre.className = "recover-report is-blocked";
      pre.textContent = JSON.stringify({
        ok: false, status: err.status, code: d.code || "error",
        message: d.error || err.message, blockedBy: d.blockedBy,
        newestUnprocessedSeq: d.newestUnprocessedSeq,
        pending: (d.pending || []).map((c) => c.id),
      }, null, 2);
      toast("恢复被拦截：较新修改未处理，不能直接恢复旧版", "blocked");
      refreshQueue();
    }
  }

  function openDrawer() {
    state.drawerOpen = true;
    $("#regulator-drawer").hidden = false;
    $("#drawer-backdrop").hidden = false;
    $("#drawer-close").focus();
    refreshQueue();
  }
  function closeDrawer() {
    state.drawerOpen = false;
    $("#regulator-drawer").hidden = true;
    $("#drawer-backdrop").hidden = true;
    $("#regulator-open").focus();
  }

  /* ---------------- Selection bulk actions ---------------- */

  function syncSelectionVisuals() {
    for (const el of visibleRowElements()) {
      const on = state.selected.has(el.dataset.id);
      el.classList.toggle("is-selected", on);
      const cb = el.querySelector(".row-check");
      if (cb) cb.setAttribute("aria-checked", on ? "true" : "false");
    }
    updateSelectAll();
    updateBulkBar();
  }

  function toggleSelectAll() {
    const rows = visibleRowElements();
    const allSelected = rows.length > 0 && rows.every((r) => state.selected.has(r.dataset.id));
    rows.forEach((r) => {
      if (allSelected) state.selected.delete(r.dataset.id);
      else state.selected.add(r.dataset.id);
    });
    saveView();
    syncSelectionVisuals();
  }

  function markSelectedDone() {
    const ids = Array.from(state.selected);
    ids.forEach(markItemDone);
    state.selected.clear();
    saveView();
    syncSelectionVisuals();
    toast("已将 " + ids.length + " 项标记完成", "ok");
  }

  /* ---------------- Events & init ---------------- */

  function onListClick(event) {
    const btn = event.target.closest("[data-act]");
    if (!btn || !listScroller().contains(btn)) return;
    const id = btn.dataset.id;
    switch (btn.dataset.act) {
      case "select": toggleSelection(id); break;
      case "expand": toggleExpanded(id); break;
      case "done": markItemDone(id); break;
      case "subtask": toggleSubtask(id, btn.dataset.sid); break;
      default: break;
    }
  }

  function bindEvents() {
    $$(".preset-btn").forEach((btn) => btn.addEventListener("click", () => selectPreset(btn.dataset.preset)));
    $("#reset-preset").addEventListener("click", () => resetSource("preset"));
    $("#reset-custom").addEventListener("click", () => resetSource("custom"));
    $("#custom-badge").addEventListener("click", applySavedCustom);
    ["rowHeight", "spacing", "iconSize", "fontSize"].forEach((name) => {
      $("#slider-" + name).addEventListener("input", onCustomSliderInput);
    });

    $("#global-search").addEventListener("input", (e) => { state.query = e.target.value; applyFilter(); });
    $$(".chip").forEach((chip) => chip.addEventListener("click", () => {
      state.filter = chip.dataset.filter;
      $$(".chip").forEach((other) => {
        const on = other === chip;
        other.classList.toggle("is-active", on);
        other.setAttribute("aria-pressed", on ? "true" : "false");
      });
      applyFilter();
    }));

    listScroller().addEventListener("click", onListClick);
    $("#select-all").addEventListener("click", toggleSelectAll);
    $("#bulk-clear").addEventListener("click", () => { state.selected.clear(); saveView(); syncSelectionVisuals(); });
    $("#bulk-done").addEventListener("click", markSelectedDone);

    $("#insert-btn").addEventListener("click", () => insertRows(3));
    $("#feed-toggle").addEventListener("change", (e) => setFeed(e.target.checked));

    $("#regulator-open").addEventListener("click", openDrawer);
    $("#drawer-close").addEventListener("click", closeDrawer);
    $("#drawer-backdrop").addEventListener("click", closeDrawer);
    document.addEventListener("keydown", (e) => { if (e.key === "Escape" && state.drawerOpen) closeDrawer(); });
    $("#queue-retry-all").addEventListener("click", drainQueue);
    $("#recover-run").addEventListener("click", runRecover);
    $("#queue-items").addEventListener("click", (e) => {
      const btn = e.target.closest("[data-retry-id]");
      if (btn) retryQueueItem(btn.dataset.retryId);
    });
    $("#dep-list").addEventListener("click", (e) => {
      const btn = e.target.closest("[data-dep]");
      if (btn) toggleDep(btn.dataset.dep, btn.getAttribute("aria-checked") !== "true");
    });

    $$(".nav-item").forEach((item) => item.addEventListener("click", (e) => {
      e.preventDefault();
      $$(".nav-item").forEach((other) => other.classList.remove("is-active"));
      item.classList.add("is-active");
      if (item.dataset.nav === "density") $("#density-bar").scrollIntoView({ behavior: "smooth", block: "start" });
      if (item.dataset.nav === "audit") openDrawer();
    }));
  }

  function dcGetState() {
    return {
      mode: state.mode, tokens: state.tokens,
      selected: Array.from(state.selected), expanded: Array.from(state.expanded),
      filter: state.filter, query: state.query,
      scrollTop: listScroller() ? listScroller().scrollTop : 0,
      anchor: state.lastAnchor,
      queue: state.queue.map((q) => ({ id: q.id, status: q.status })),
      deps: state.deps, items: state.items.length, feed: !!state.feedTimer,
      drawerOpen: state.drawerOpen,
    };
  }

  async function init() {
    applyDensity(state.mode, state.tokens);
    bindEvents();
    renderQueue();
    await loadInitialData();
    setInterval(refreshQueue, 2000);
    window.__DC = {
      getState: dcGetState,
      captureAnchor: () => captureAnchor(listScroller()),
      insertRows, selectPreset, resetSource, refreshQueue, openDrawer, closeDrawer,
      api,
    };
  }

  init();
})();
