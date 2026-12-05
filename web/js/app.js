import { Api } from "./api.js";
import { NavigatorCache, runOperation } from "./navigator-cache.js";
import { bindKeyboard } from "./keyboard.js";

const api = new Api();
const cache = new NavigatorCache();

const els = {
  tbody: document.querySelector("#tree-table tbody"),
  filter: document.querySelector("#filter-input"),
  version: document.querySelector("#version-badge"),
  stageBanner: document.querySelector("#stage-banner"),
  stageList: document.querySelector("#stage-list"),
  auditBody: document.querySelector("#audit-body"),
  error: document.querySelector("#error-banner"),
};

let state = { rows: [], focus: "", filter: "", stage: null, version: 0 };
let lastBatchId = null;

function showError(message) {
  els.error.textContent = message;
  els.error.hidden = !message;
}

// Every UI action goes through the cache wrapper. On both success and
// failure the operation's cache entry is removed before anything else runs.
async function withCache(operationId, payload, task) {
  try {
    return await runOperation(cache, operationId, payload, task);
  } catch (err) {
    showError(`${operationId} 失败：${err.message}（缓存已清理）`);
    throw err;
  } finally {
    renderCacheSize();
  }
}

async function refresh() {
  const { data } = await api.state();
  state = data;
  render();
}

function stateLabel(rowState) {
  switch (rowState) {
    case "explicit":
      return { checked: true, indeterminate: false, label: "显式选中" };
    case "inherited":
      return { checked: true, indeterminate: false, label: "继承选中" };
    case "indeterminate":
      return { checked: false, indeterminate: true, label: "部分选中" };
    case "explicit-off":
      return { checked: false, indeterminate: false, label: "显式取消" };
    default:
      return { checked: false, indeterminate: false, label: "未选中" };
  }
}

function render() {
  const frag = document.createDocumentFragment();
  for (const row of state.rows) {
    const tr = document.createElement("tr");
    tr.dataset.id = row.id;
    tr.tabIndex = row.id === state.focus ? 0 : -1;
    if (row.id === state.focus) {
      tr.setAttribute("aria-selected", "true");
    }
    tr.setAttribute("aria-level", String(row.depth + 1));
    tr.setAttribute("aria-expanded", String(row.expanded));
    if (!row.expandable) {
      tr.setAttribute("aria-expanded", "false");
    }

    const mark = stateLabel(row.state);
    tr.innerHTML = `
      <td class="name-cell" style="--depth:${row.depth}">
        <button class="twisty" aria-label="展开或折叠" ${row.expandable ? "" : "disabled"}>
          ${row.expandable ? (row.expanded ? "▾" : "▸") : ""}
        </button>
        <input type="checkbox" class="row-check"
          aria-label="选择 ${row.node.name}"
          ${mark.checked ? "checked" : ""}>
        <span class="node-name">${row.node.name}</span>
        <span class="state-pill state-${row.state}">${mark.label}</span>
      </td>
      <td>${row.node.kind}</td>
      <td class="muted">${row.id}</td>`;
    tr.querySelector(".row-check").indeterminate = mark.indeterminate;
    frag.appendChild(tr);
  }
  els.tbody.replaceChildren(frag);
  const focused = els.tbody.querySelector('tr[aria-selected="true"]');
  if (focused) {
    focused.scrollIntoView({ block: "nearest" });
  }

  els.version.textContent = `版本 v${state.version}`;
  renderStage();
  renderCacheSize();
}

function renderStage() {
  if (!state.stage) {
    els.stageBanner.hidden = true;
    els.stageList.replaceChildren();
    return;
  }
  els.stageBanner.hidden = false;
  els.stageBanner.querySelector("#stage-version").textContent =
    `本地暂存（基准版本 v${state.stage.baseVersion}，未提交）`;
  const items = state.stage.changes.map(
    (c) => `${c.kind}: ${c.node.id || c.node.name || ""}`,
  );
  els.stageList.textContent = items.join("；");
}

function renderCacheSize() {
  document.querySelector("#cache-size").textContent =
    `导航器缓存条目：${cache.size}`;
}

export {
  api, cache, els, state, withCache, refresh, render,
  showError, setLastBatch, getLastBatch,
};

function setLastBatch(id) {
  lastBatchId = id;
}
function getLastBatch() {
  return lastBatchId;
}
