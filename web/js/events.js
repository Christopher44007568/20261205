import {
  api, els, withCache, refresh, showError, setLastBatch, getLastBatch,
} from "./app.js";

let filterTimer = null;

export function bindEvents() {
  // Debounced filter: the server computes focus = nearest visible ancestor.
  els.filter.addEventListener("input", () => {
    clearTimeout(filterTimer);
    const q = els.filter.value;
    filterTimer = setTimeout(async () => {
      try {
        await withCache(`filter:${q || "empty"}`, { filter: q }, () =>
          api.filter(q));
        await refresh();
      } catch {
        showError("过滤失败，缓存已清理");
      }
    }, 180);
  });

  els.tbody.addEventListener("change", async (event) => {
    if (!event.target.classList.contains("row-check")) {
      return;
    }
    const id = event.target.closest("tr").dataset.id;
    try {
      await withCache(`toggle:${id}`, { id }, () => api.toggle(id));
      await refresh();
    } catch {
      showError("选择失败，缓存已清理");
    }
  });

  document.querySelector("#btn-select-all").addEventListener("click", () =>
    runBatch(true));
  document.querySelector("#btn-clear-all").addEventListener("click", () =>
    runBatch(false));
  document.querySelector("#btn-undo-batch").addEventListener("click",
    undoLastBatch);

  document.querySelector("#btn-stage").addEventListener("click", stageDemoChange);
  document.querySelector("#btn-discard-stage").addEventListener("click",
    discardStage);
  document.querySelector("#btn-commit-stage").addEventListener("click",
    commitStage);
  document.querySelector("#btn-refresh-audit").addEventListener("click",
    loadAudit);
}

async function runBatch(target) {
  const ids = [...els.tbody.querySelectorAll("tr")].map((tr) => tr.dataset.id);
  const batchId = `batch-${Date.now()}`;
  try {
    await withCache(`batch:${batchId}`, { ids, target }, () =>
      api.batch(batchId, ids, target));
    setLastBatch(batchId);
    await refresh();
  } catch {
    showError("批量操作失败，缓存已清理");
  }
}

async function undoLastBatch() {
  const batchId = getLastBatch();
  if (!batchId) {
    showError("没有可撤销的批量操作");
    return;
  }
  try {
    await withCache(`undo:${batchId}`, { batchId }, () =>
      api.undoBatch(batchId));
    setLastBatch(null);
    await refresh();
  } catch (err) {
    showError(`批量撤销失败：${err.message}，缓存已清理`);
  }
}

// The draft lives only in the Go-side staging area and is clearly labelled
// "local, uncommitted" in the UI until commit succeeds.
async function stageDemoChange() {
  const node = {
    id: `draft-${Date.now()}`,
    parentId: "r",
    name: "暂存的新节点",
    kind: "draft",
  };
  try {
    await withCache("stage:demo", { changes: [{ kind: "add", node }] }, () =>
      api.stage([{ kind: "add", node }]));
    await refresh();
  } catch (err) {
    showError(`创建暂存失败：${err.message}，缓存已清理`);
  }
}

async function discardStage() {
  try {
    await withCache("stage:discard", {}, () => api.discardStage());
    await refresh();
  } catch (err) {
    showError(`丢弃暂存失败：${err.message}，缓存已清理`);
  }
}

async function commitStage() {
  try {
    await withCache("stage:commit", {}, () => api.commitStage());
    await refresh();
  } catch (err) {
    showError(
      `提交失败：${err.message}。本地暂存不是最终提交，数据未被修改。`);
  }
}

async function loadAudit() {
  try {
    const { data } = await withCache("audit:load", {}, () => api.audit());
    renderAudit(data.entries);
  } catch (err) {
    showError(`审计加载失败：${err.message}，缓存已清理`);
  }
}

function renderAudit(entries) {
  const frag = document.createDocumentFragment();
  for (const e of entries) {
    const tr = document.createElement("tr");
    tr.innerHTML = `
      <td>${e.seq}</td><td>${e.action}</td>
      <td>${e.ok ? "成功" : "失败"}</td>
      <td>${e.status}</td><td>${e.version}</td>
      <td class="muted">${e.clientRequestId || ""}</td>
      <td class="muted">${e.detail || ""}</td>`;
    frag.appendChild(tr);
  }
  els.auditBody.replaceChildren(frag);
}
