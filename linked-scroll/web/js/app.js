import { api } from "./api.js";
import { renderDocument, clearMarks, markBlock, highlightHits, scrollToBlock } from "./render.js";
import { translateOffset, resolveJump, createFrameGate } from "./sync.js";

const SESSION_ID = `ui-${Math.random().toString(36).slice(2, 10)}`;

const state = {
  docs: [],
  view: null,
  paused: false,
  docsById: new Map(),
  activeSearch: null,
  suppressScroll: { left: false, right: false },
};

const elements = {
  leftDoc: document.querySelector("#left-doc"),
  rightDoc: document.querySelector("#right-doc"),
  strategy: document.querySelector("#strategy"),
  pauseButton: document.querySelector("#pause-btn"),
  searchForm: document.querySelector("#search-form"),
  searchSide: document.querySelector("#search-side"),
  searchQuery: document.querySelector("#search-query"),
  epochBadge: document.querySelector("#epoch-badge"),
  leftScroll: document.querySelector("#left-scroll"),
  rightScroll: document.querySelector("#right-scroll"),
  leftTitle: document.querySelector("#left-title"),
  rightTitle: document.querySelector("#right-title"),
  leftMeta: document.querySelector("#left-meta"),
  rightMeta: document.querySelector("#right-meta"),
  traceList: document.querySelector("#trace-list"),
  searchStatus: document.querySelector("#search-status"),
  refreshTraces: document.querySelector("#refresh-traces"),
};

const gate = createFrameGate();

function paneElement(side) {
  return side === "left" ? elements.leftScroll : elements.rightScroll;
}

function docForSide(side) {
  const id = side === "left" ? state.view.leftDocId : state.view.rightDocId;
  return state.docsById.get(id);
}

function collapsedFor(side) {
  return side === "left" ? state.view.collapsedLeft : state.view.collapsedRight;
}

function renderPanes() {
  for (const side of ["left", "right"]) {
    const container = paneElement(side);
    const doc = docForSide(side);
    renderDocument(container, doc, collapsedFor(side), {
      onToggleCollapse: (blockId, collapsed) => toggleCollapse(side, blockId, collapsed),
      onJump: (blockId) => jumpAndLink(side, blockId),
      onFootnote: (blockId) => footnoteAndLink(side, blockId),
    });
    const title = side === "left" ? elements.leftTitle : elements.rightTitle;
    const meta = side === "left" ? elements.leftMeta : elements.rightMeta;
    title.textContent = doc.title;
    const table = state.view.table;
    const anchors = side === "left" ? table.leftAnchors : table.rightAnchors;
    meta.textContent = `${anchors.length} 个可见锚点 · 章节 ${
      anchors.filter((anchor) => anchor.kind === "chapter").length
    } · 高度 ${Math.round(side === "left" ? table.leftHeight : table.rightHeight)}`;
  }
  elements.epochBadge.textContent = `纪元 ${state.view.epoch}`;
  elements.strategy.value = state.view.strategy;
  elements.pauseButton.textContent = state.paused ? "恢复联动" : "暂停联动";
  elements.pauseButton.classList.toggle("paused", state.paused);
}

async function toggleCollapse(side, blockId, collapsed) {
  const response = await api.collapse(SESSION_ID, side, blockId, collapsed);
  state.view = response.data;
  renderPanes();
  await refreshTraces();
}

async function jumpAndLink(side, blockId) {
  const response = await api.jump(SESSION_ID, side, blockId);
  const position = response.data;
  applyResolvedPosition(side, blockId, position);
  await refreshTraces();
}

async function footnoteAndLink(side, blockId) {
  const response = await api.footnote(SESSION_ID, side, blockId);
  const position = response.data.position;
  applyResolvedPosition(side, blockId, position);
  await refreshTraces();
}

function applyResolvedPosition(sourceSide, sourceBlockId, position) {
  const sourceContainer = paneElement(sourceSide);
  const targetContainer = paneElement(position.side);
  clearMarks(sourceContainer);
  clearMarks(targetContainer);
  markBlock(sourceContainer, sourceBlockId, "jump-target");
  scrollToBlock(sourceContainer, sourceBlockId);

  const targetElement = scrollToBlock(targetContainer, position.blockId);
  if (targetElement) {
    markBlock(targetContainer, position.blockId,
      position.fallback ? "fallback-target" : "jump-target");
  }
}

function bindScroll() {
  for (const side of ["left", "right"]) {
    const container = paneElement(side);
    container.addEventListener("scroll", () => {
      if (state.suppressScroll[side] || state.paused) return;
      gate(() => syncFromScroll(side, container));
    });
  }
}

async function syncFromScroll(side, container) {
  const translated = translateOffset(state.view.table, side, container.scrollTop, state.paused);
  if (!translated) return;

  const otherSide = side === "left" ? "right" : "left";
  const otherContainer = paneElement(otherSide);
  state.suppressScroll[otherSide] = true;
  otherContainer.scrollTop = translated.offset;
  requestAnimationFrame(() => {
    state.suppressScroll[otherSide] = false;
  });

  // Record the decision server-side (pause skips, fallbacks and reasons).
  try {
    await api.mapOffset(SESSION_ID, side, container.scrollTop);
  } catch (error) {
    console.warn("map-offset failed", error);
  }
}

async function runSearch(event) {
  event.preventDefault();
  const side = elements.searchSide.value;
  const query = elements.searchQuery.value.trim();
  if (!query) return;
  const requestId = `search-${Date.now().toString(36)}`;
  state.activeSearch = { requestId, side, query };
  elements.searchStatus.className = "search-status";
  elements.searchStatus.textContent = `搜索 ${requestId} 进行中…`;

  await api.search(SESSION_ID, requestId, side, query, 500);
  try {
    const response = await api.searchStatus(SESSION_ID, requestId);
    handleSearchOutcome(response.data);
  } catch (error) {
    elements.searchStatus.className = "search-status late";
    elements.searchStatus.textContent = `搜索请求失败：${error.message}`;
  }
  await refreshTraces();
}

function handleSearchOutcome(outcome) {
  const { requestId } = state.activeSearch || {};
  if (outcome.status === "delivered" && outcome.result) {
    const side = outcome.result.side;
    highlightHits(paneElement(side), outcome.result.hits);
    elements.searchStatus.className = "search-status delivered";
    elements.searchStatus.textContent =
      `请求 ${requestId} 已交付：${outcome.result.hits.length} 个命中（纪元 ${outcome.result.epoch}）`;
    return;
  }
  const boundary = outcome.boundary || {};
  elements.searchStatus.className = "search-status late";
  elements.searchStatus.textContent =
    `迟到结果被依赖边界拦截：${boundary.kind || "unknown"} ` +
    `(过期纪元 ${boundary.staleEpoch ?? "?"} → 当前 ${boundary.currentEpoch ?? "?"})`;
}

async function refreshTraces() {
  const response = await api.traces(SESSION_ID);
  const events = response.data.slice().reverse();
  elements.traceList.innerHTML = "";
  for (const event of events.slice(0, 60)) {
    elements.traceList.appendChild(renderTrace(event));
  }
}

function renderTrace(event) {
  const item = document.createElement("li");
  if (event.type.endsWith("skipped") || event.type.endsWith("canceled")) item.classList.add("skip");
  if (event.type.endsWith("late")) item.classList.add("late");
  if (event.type.endsWith("delivered") || event.type.endsWith("rebuilt")) item.classList.add("ok");

  const head = document.createElement("div");
  head.innerHTML =
    `<span class="type">${event.type}</span> ` +
    (event.reason ? `<span class="reason">[${event.reason}]</span> ` : "") +
    `<span class="time">${event.time.slice(11, 19)} · 纪元 ${event.epoch}</span>`;
  item.appendChild(head);

  const summary = document.createElement("div");
  summary.textContent = event.summary;
  item.appendChild(summary);

  if (event.boundary) {
    const detail = document.createElement("pre");
    detail.textContent = JSON.stringify(event.boundary, null, 2);
    item.appendChild(detail);
  }
  return item;
}

async function bindControls() {
  elements.strategy.addEventListener("change", async () => {
    const response = await api.strategy(SESSION_ID, elements.strategy.value);
    state.view = response.data;
    renderPanes();
    await refreshTraces();
  });

  elements.pauseButton.addEventListener("click", async () => {
    state.paused = !state.paused;
    const response = await api.pause(SESSION_ID, state.paused);
    state.view = response.data;
    renderPanes();
    await refreshTraces();
  });

  for (const select of [elements.leftDoc, elements.rightDoc]) {
    select.addEventListener("change", async () => {
      const side = select === elements.leftDoc ? "left" : "right";
      const response = await api.object(SESSION_ID, side, select.value);
      state.view = response.data;
      renderPanes();
      await refreshTraces();
    });
  }

  elements.searchForm.addEventListener("submit", runSearch);
  elements.refreshTraces.addEventListener("click", refreshTraces);
}

function populateDocSelectors() {
  for (const select of [elements.leftDoc, elements.rightDoc]) {
    select.innerHTML = "";
    for (const doc of state.docs) {
      const option = document.createElement("option");
      option.value = doc.id;
      option.textContent = `${doc.id} · ${doc.title}`;
      select.appendChild(option);
    }
  }
}

async function boot() {
  const docsResponse = await api.docs();
  state.docs = docsResponse.data;
  for (const doc of state.docs) state.docsById.set(doc.id, doc);
  populateDocSelectors();

  const created = await api.createSession(SESSION_ID, "alpha", "beta");
  state.view = created.data;
  state.paused = state.view.paused;
  elements.leftDoc.value = state.view.leftDocId;
  elements.rightDoc.value = state.view.rightDocId;

  bindControls();
  bindScroll();
  renderPanes();
  await refreshTraces();
}

boot().catch((error) => {
  console.error(error);
  elements.searchStatus.className = "search-status late";
  elements.searchStatus.textContent = `初始化失败：${error.message}`;
});
