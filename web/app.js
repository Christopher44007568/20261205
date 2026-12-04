"use strict";

// ---- state ------------------------------------------------------------
// Selection and sorting are keyed by the stable record id, so they
// survive layout switches untouched.
const state = {
  records: [],
  columns: [],
  layout: "table", // "table" | "cards"
  sortKey: "name",
  sortDir: "asc",
  selected: new Set(),
  filter: "",
  scrollAnchorId: null, // record id used to explain scroll restore
  maxVisibleCols: Infinity, // table column budget, shrinks with width
};

const els = {
  table: document.getElementById("table-view"),
  cards: document.getElementById("card-view"),
  banner: document.getElementById("banner"),
  status: document.getElementById("status"),
  filter: document.getElementById("filter"),
  clearFilter: document.getElementById("clear-filter"),
  toggle: document.getElementById("toggle-layout"),
  simulateFail: document.getElementById("simulate-fail"),
};

// ---- derived data -------------------------------------------------------
function sortedColumns() {
  return [...state.columns].sort((a, b) => a.priority - b.priority);
}

// Visible table columns by priority budget. Hiding columns never
// changes record order.
function visibleColumns() {
  return sortedColumns().slice(0, state.maxVisibleCols);
}

function visibleRecords() {
  const q = state.filter.trim().toLowerCase();
  let rows = state.records;
  if (q) {
    rows = rows.filter((r) =>
      [r.name, r.email, r.role, r.status].some((v) => v.toLowerCase().includes(q))
    );
  }
  const dir = state.sortDir === "desc" ? -1 : 1;
  return [...rows].sort((a, b) => {
    const av = a[state.sortKey] ?? "";
    const bv = b[state.sortKey] ?? "";
    return av === bv ? a.id.localeCompare(b.id) : av < bv ? -dir : dir;
  });
}

// ---- focus mapping ------------------------------------------------------
// Every focusable control carries data-record-id + data-control so a
// layout switch can move focus to the same record's matching control.
function captureFocus() {
  const el = document.activeElement;
  if (!el || !el.dataset) return null;
  const { recordId, control } = el.dataset;
  return recordId && control ? { recordId, control } : null;
}

function restoreFocus(saved) {
  if (!saved) return;
  const target = document.querySelector(
    `[data-record-id="${CSS.escape(saved.recordId)}"][data-control="${CSS.escape(saved.control)}"]`
  );
  if (target) target.focus();
}

// ---- table rendering ----------------------------------------------------
function renderTable() {
  const cols = visibleColumns();
  const hiddenCount = state.columns.length - cols.length;
  const rows = visibleRecords();
  const table = document.createElement("table");
  table.className = "data";

  const head = document.createElement("tr");
  const selTh = document.createElement("th");
  selTh.textContent = "选择";
  head.appendChild(selTh);
  for (const c of cols) {
    const th = document.createElement("th");
    th.className = "sortable";
    th.tabIndex = 0;
    th.dataset.control = "sort";
    th.dataset.sortKey = c.key;
    th.textContent = c.label + (state.sortKey === c.key ? (state.sortDir === "asc" ? " ▲" : " ▼") : "");
    th.addEventListener("click", () => toggleSort(c.key));
    th.addEventListener("keydown", (e) => {
      if (e.key === "Enter" || e.key === " ") { e.preventDefault(); toggleSort(c.key); }
    });
    head.appendChild(th);
  }
  const actTh = document.createElement("th");
  actTh.textContent = "操作";
  head.appendChild(actTh);
  table.appendChild(head);

  for (const r of rows) {
    const tr = document.createElement("tr");
    tr.tabIndex = 0;
    tr.dataset.recordId = r.id;
    tr.dataset.control = "row";
    if (state.selected.has(r.id)) tr.classList.add("selected");

    const tdSel = document.createElement("td");
    tdSel.appendChild(makeCheckbox(r));
    tr.appendChild(tdSel);

    for (const c of cols) {
      const td = document.createElement("td");
      td.textContent = r[c.key];
      tr.appendChild(td);
    }
    const tdAct = document.createElement("td");
    tdAct.appendChild(makeAction(r));
    tr.appendChild(tdAct);
    table.appendChild(tr);
  }

  els.table.replaceChildren(table);
  if (hiddenCount > 0) {
    const note = document.createElement("div");
    note.className = "hidden-note";
    note.textContent = `已按优先级隐藏 ${hiddenCount} 列（数据顺序不变）`;
    els.table.appendChild(note);
  }
}

function makeCheckbox(r) {
  const cb = document.createElement("input");
  cb.type = "checkbox";
  cb.checked = state.selected.has(r.id);
  cb.dataset.recordId = r.id;
  cb.dataset.control = "select";
  cb.setAttribute("aria-label", `选择 ${r.name}`);
  cb.addEventListener("change", () => {
    cb.checked ? state.selected.add(r.id) : state.selected.delete(r.id);
    renderCurrent({ keepFocus: true });
  });
  return cb;
}

function makeAction(r) {
  const btn = document.createElement("button");
  btn.type = "button";
  btn.textContent = "详情";
  btn.dataset.recordId = r.id;
  btn.dataset.control = "action";
  btn.addEventListener("click", () => setStatus(`查看 ${r.name}（${r.id}）`, ""));
  return btn;
}

// ---- card rendering -----------------------------------------------------
// Card fields follow column priority; the name column becomes the
// card title. Record order matches the table's sorted order exactly.
function renderCards() {
  const cols = sortedColumns().filter((c) => c.key !== "name");
  const wrap = document.createElement("div");
  wrap.className = "cards";

  for (const r of visibleRecords()) {
    const card = document.createElement("article");
    card.className = "card" + (state.selected.has(r.id) ? " selected" : "");
    card.tabIndex = 0;
    card.dataset.recordId = r.id;
    card.dataset.control = "row";

    const head = document.createElement("div");
    head.className = "card-head";
    head.appendChild(makeCheckbox(r));
    const title = document.createElement("span");
    title.className = "card-title";
    title.textContent = r.name;
    head.appendChild(title);
    card.appendChild(head);

    const dl = document.createElement("dl");
    dl.className = "card-fields";
    for (const c of cols) {
      const dt = document.createElement("dt");
      dt.textContent = c.label;
      const dd = document.createElement("dd");
      dd.textContent = r[c.key];
      dl.append(dt, dd);
    }
    card.appendChild(dl);

    const actions = document.createElement("div");
    actions.className = "card-actions";
    actions.appendChild(makeAction(r));
    card.appendChild(actions);
    wrap.appendChild(card);
  }
  els.cards.replaceChildren(wrap);
}

// ---- shared helpers -----------------------------------------------------
function renderCurrent(opts = {}) {
  const saved = opts.keepFocus ? captureFocus() : null;
  const isTable = state.layout === "table";
  els.table.hidden = !isTable;
  els.cards.hidden = isTable;
  isTable ? renderTable() : renderCards();
  if (saved) restoreFocus(saved);
}

function toggleSort(key) {
  if (state.sortKey === key) {
    state.sortDir = state.sortDir === "asc" ? "desc" : "asc";
  } else {
    state.sortKey = key;
    state.sortDir = "asc";
  }
  renderCurrent({ keepFocus: true });
}

function setStatus(msg, cls) {
  els.status.textContent = msg;
  els.status.className = "status" + (cls ? " " + cls : "");
}

function showBanner(msg, retry) {
  els.banner.replaceChildren();
  els.banner.append(msg + " ");
  if (retry) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.textContent = "重试";
    btn.addEventListener("click", retry);
    els.banner.appendChild(btn);
  }
  els.banner.hidden = false;
}

function hideBanner() {
  els.banner.hidden = true;
  els.banner.replaceChildren();
}

// ---- layout switching ---------------------------------------------------
// Switching to cards goes through the Go table-to-card adapter. The
// adapter only reports completion after the card view-model is really
// persisted to disk; on any failure the original layout is kept and
// the user can retry.
async function switchLayout(target) {
  if (target === state.layout) return;
  const saved = captureFocus();
  if (target === "cards") {
    setStatus("表格转卡片适配中…", "");
    try {
      const resp = await fetch("/api/adapter/convert", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          sortKey: state.sortKey,
          sortDir: state.sortDir,
          selected: [...state.selected],
          filter: state.filter,
          simulate: els.simulateFail.checked ? "fail" : "",
          requestId: crypto.randomUUID(),
        }),
      });
      const body = await resp.json();
      if (!resp.ok || !body.persisted) {
        throw new Error(body.error || "适配未完成（未落盘）");
      }
      state.layout = "cards";
      renderCurrent();
      restoreFocus(saved);
      hideBanner();
      setStatus(`表格转卡片适配完成（第 ${body.seq} 号响应，已落盘 ${body.file}）`, "ok");
    } catch (err) {
      // Failure: stay on the original layout, offer an explainable retry.
      state.layout = "table";
      renderCurrent();
      restoreFocus(saved);
      setStatus("适配失败，已保留原表格布局。", "");
      showBanner(`表格转卡片适配失败：${err.message}`, () => switchLayout("cards"));
    }
  } else {
    state.layout = "table";
    renderCurrent();
    restoreFocus(saved);
    hideBanner();
    setStatus("已切回表格布局，排序与已选行保持不变。", "ok");
  }
  syncToggle();
}

function syncToggle() {
  const toCards = state.layout === "table";
  els.toggle.textContent = toCards ? "切换到卡片" : "切换到表格";
  els.toggle.setAttribute("aria-pressed", String(!toCards));
}

// ---- filter + explainable scroll restore ---------------------------------
// Before filtering we remember the first visible record; clearing the
// filter scrolls back to that same record, so the restored scroll
// position is explainable ("anchored to record X").
function applyFilter(value) {
  const first = visibleRecords()[0];
  state.scrollAnchorId = first ? first.id : null;
  state.filter = value;
  renderCurrent();
}

function clearFilter() {
  state.filter = "";
  els.filter.value = "";
  renderCurrent();
  if (state.scrollAnchorId) {
    const el = document.querySelector(
      `[data-record-id="${CSS.escape(state.scrollAnchorId)}"][data-control="row"]`
    );
    if (el) {
      el.scrollIntoView({ block: "center" });
      setStatus(`已恢复筛选，滚动定位到记录 ${state.scrollAnchorId}。`, "ok");
      return;
    }
  }
  setStatus("已恢复筛选。", "ok");
}

// ---- responsive column budget -------------------------------------------
// Wide screens show every column; as the table narrows, the
// lowest-priority columns are hidden first. Record order never changes.
function updateColumnBudget() {
  const w = els.table.clientWidth || window.innerWidth;
  state.maxVisibleCols = w >= 1100 ? Infinity : w >= 900 ? 4 : w >= 760 ? 3 : 2;
  if (state.layout === "table") renderTable();
}

// ---- init -----------------------------------------------------------------
async function init() {
  const resp = await fetch("/api/records");
  const body = await resp.json();
  state.records = body.records;
  state.columns = body.columns;

  els.toggle.addEventListener("click", () =>
    switchLayout(state.layout === "table" ? "cards" : "table")
  );
  els.filter.addEventListener("input", () => applyFilter(els.filter.value));
  els.clearFilter.addEventListener("click", clearFilter);

  const mq = window.matchMedia("(max-width: 720px)");
  mq.addEventListener("change", () => switchLayout(mq.matches ? "cards" : "table"));
  window.addEventListener("resize", updateColumnBudget);

  renderCurrent();
  updateColumnBudget();
  if (mq.matches) switchLayout("cards");
  setStatus(`已加载 ${state.records.length} 条记录（第 ${body.seq} 号响应）。`, "ok");
}

init().catch((err) => showBanner(`初始化失败：${err.message}`, () => location.reload()));
