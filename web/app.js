import {
  composePlainText,
  isWebShareSupported,
  isShareAbortError,
  makeIdempotencyKey,
  downloadPlainText,
} from "./share-core.js";

const CARD = {
  id: "card-weekly-reading",
  defaultTitle: "周末设计读书会",
  defaultSummary: "围绕《设计中的设计》交流产品体验，周六下午三点，线上线下同步。",
  defaultLink: "https://example.com/events/weekly-reading",
};

const $ = (id) => document.getElementById(id);
const els = {
  openShare: $("open-share"),
  dialog: $("share-dialog"),
  dialogClose: $("dialog-close"),
  title: $("field-title"),
  summary: $("field-summary"),
  link: $("field-link"),
  saveDraft: $("save-draft"),
  saveCheckpoint: $("save-checkpoint"),
  taskStatus: $("task-status"),
  taskMeta: $("task-meta"),
  constructBtn: $("construct-btn"),
  refreshTask: $("refresh-task"),
  payloadPreview: $("payload-preview"),
  copyBtn: $("copy-btn"),
  downloadBtn: $("download-btn"),
  loadCheckpoints: $("load-checkpoints"),
  loadHistory: $("load-history"),
  checkpointList: $("checkpoint-list"),
  historyList: $("history-list"),
  notice: $("notice"),
};

// 当前草稿独立于系统分享结果存在：取消分享不会清空它。
const state = {
  task: null,
  // 构造中标志是“重复点击不能创建两个分享任务”的前端护栏。
  constructing: false,
  shareSupported: isWebShareSupported(),
  lastTrigger: null,
};

function showNotice(message, kind = "info") {
  els.notice.hidden = false;
  els.notice.dataset.kind = kind;
  els.notice.textContent = message;
}

function clearNotice() {
  els.notice.hidden = true;
  els.notice.textContent = "";
}

function readDraft() {
  return {
    title: els.title.value.trim(),
    summary: els.summary.value.trim(),
    link: els.link.value.trim(),
  };
}

function fillDraft(draft) {
  els.title.value = draft.title ?? "";
  els.summary.value = draft.summary ?? "";
  els.link.value = draft.link ?? "";
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const body = await response.json().catch(() => ({}));
  if (!response.ok) {
    const error = new Error(body.message || `请求失败 (${response.status})`);
    error.code = body.code;
    error.status = response.status;
    throw error;
  }
  return body;
}

function renderTask(task) {
  if (!task) {
    els.taskStatus.textContent = "状态：未创建";
    els.taskStatus.removeAttribute("data-state");
    els.taskMeta.textContent = "";
    return;
  }
  state.task = task;
  els.taskStatus.textContent = `状态：${task.status}`;
  els.taskStatus.dataset.state = task.status;
  els.taskMeta.textContent = `任务 ${task.id} · 版本 v${task.version}`;
  const text = composePlainText(task);
  els.payloadPreview.hidden = false;
  els.payloadPreview.textContent = text;
}

function setBusy(busy) {
  state.constructing = busy;
  els.constructBtn.disabled = busy;
  els.constructBtn.textContent = busy ? "构造中…" : "构造并分享";
}

// localStorage 保存临时稿；取消系统分享、刷新或回退后都可恢复。
const DRAFT_KEY = `share-draft:${CARD.id}`;

function persistDraft() {
  localStorage.setItem(DRAFT_KEY, JSON.stringify(readDraft()));
}

function restoreDraft() {
  const raw = localStorage.getItem(DRAFT_KEY);
  if (raw) {
    try {
      fillDraft(JSON.parse(raw));
      return;
    } catch {
      localStorage.removeItem(DRAFT_KEY);
    }
  }
  fillDraft({
    title: CARD.defaultTitle,
    summary: CARD.defaultSummary,
    link: CARD.defaultLink,
  });
}

async function ensureTask() {
  const draft = readDraft();
  if (!draft.title || !draft.summary) {
    showNotice("标题和摘要必填后再构造分享载荷。", "error");
    throw new Error("invalid draft");
  }
  if (state.task) return state.task;

  const idempotencyKey = await makeIdempotencyKey(CARD.id, draft);
  const body = await api("/api/share-tasks", {
    method: "POST",
    body: JSON.stringify({ cardId: CARD.id, ...draft, idempotencyKey }),
  });
  renderTask(body.task);
  showNotice(body.reused ? "已复用进行中的分享任务，未重复创建。" : "分享任务已创建。", "ok");
  return body.task;
}

async function saveDraftFields() {
  persistDraft();
  if (!state.task) {
    showNotice("草稿已保存在本地；点击“构造并分享”后会同步到构造器。", "ok");
    return;
  }
  const draft = readDraft();
  try {
    const body = await api(`/api/share-tasks/${state.task.id}`, {
      method: "PATCH",
      body: JSON.stringify({ ...draft, version: state.task.version }),
    });
    renderTask(body.task);
    showNotice("字段已保存，当前操作可继续。", "ok");
  } catch (error) {
    if (error.status === 409) {
      // 两处同时改动：历史只记录，当前草稿不被清空，拉取最新版本后仍可继续。
      const latest = await api(`/api/share-tasks/${state.task.id}`);
      renderTask(latest.task);
      showNotice("检测到并发改动，已载入最新版本；你的本地草稿仍保留，可再次保存。", "error");
    } else {
      showNotice(error.message, "error");
    }
  }
}

async function createCheckpoint() {
  if (!state.task) {
    showNotice("先构造分享任务，再保存检查点。", "error");
    return;
  }
  const body = await api(`/api/share-tasks/${state.task.id}/checkpoints`, {
    method: "POST",
    body: JSON.stringify({ reason: `v${state.task.version} 临时稿快照` }),
  });
  showNotice(`检查点 ${body.checkpoint.id} 已保存。`, "ok");
}

async function loadCheckpoints() {
  if (!state.task) {
    showNotice("暂无任务，先构造分享载荷。", "error");
    return;
  }
  const body = await api(`/api/share-tasks/${state.task.id}/checkpoints`);
  els.checkpointList.innerHTML = "";
  if (!body.checkpoints.length) {
    els.checkpointList.innerHTML = "<li>暂无检查点</li>";
    return;
  }
  for (const cp of body.checkpoints) {
    const item = document.createElement("li");
    item.textContent = `${cp.id} · v${cp.version} · ${cp.reason}`;
    const btn = document.createElement("button");
    btn.className = "btn";
    btn.type = "button";
    btn.textContent = "回退到此检查点";
    btn.addEventListener("click", () => rollback(cp.id));
    item.appendChild(btn);
    els.checkpointList.appendChild(item);
  }
}

async function rollback(checkpointId) {
  const body = await api(`/api/share-tasks/${state.task.id}/rollback`, {
    method: "POST",
    body: JSON.stringify({ checkpointId }),
  });
  renderTask(body.task);
  // 临时稿必须跟随原任务一起恢复，表单同步回填。
  fillDraft(body.task);
  persistDraft();
  showNotice("已回退到旧检查点，标题、摘要、链接随原任务恢复。", "ok");
}

async function loadHistory() {
  if (!state.task) {
    showNotice("暂无任务，先构造分享载荷。", "error");
    return;
  }
  const body = await api(`/api/share-tasks/${state.task.id}/history`);
  els.historyList.innerHTML = "";
  if (!body.history.length) {
    els.historyList.innerHTML = "<li>暂无历史</li>";
    return;
  }
  for (const evt of body.history) {
    const item = document.createElement("li");
    item.textContent = `${new Date(evt.createdAt).toLocaleTimeString()} · ${evt.kind} · v${evt.fromVersion}→v${evt.toVersion} · ${evt.summary}（只读）`;
    els.historyList.appendChild(item);
  }
}

async function copyText(text) {
  if (navigator.clipboard?.writeText) {
    await navigator.clipboard.writeText(text);
    return;
  }
  // 非安全上下文降级：临时文本域 + execCommand。
  const area = document.createElement("textarea");
  area.value = text;
  area.style.position = "fixed";
  area.style.opacity = "0";
  document.body.appendChild(area);
  area.select();
  document.execCommand("copy");
  area.remove();
}

async function handleCopy() {
  const draft = state.task ?? readDraft();
  const text = composePlainText(draft);
  await copyText(text);
  showNotice("摘要已复制，内容与下载的纯文本完全一致。", "ok");
}

function handleDownload() {
  const draft = state.task ?? readDraft();
  const text = composePlainText(draft);
  const safeName = (draft.title || "share").replace(/[\\/:*?"<>|]/g, "_").slice(0, 40);
  downloadPlainText(`${safeName}.txt`, text);
  showNotice("纯文本已下载，内容与复制结果完全一致。", "ok");
}

async function constructAndShare() {
  // 前端护栏：构造期间重复点击直接忽略，后端幂等键是第二道保险。
  if (state.constructing) {
    showNotice("分享任务正在构造中，请勿重复点击。", "info");
    return;
  }
  clearNotice();
  setBusy(true);
  try {
    const task = await ensureTask();

    // 接口桩延迟响应：等待期间状态明确为 construct，完成后为 ready。
    const constructed = await api(`/api/share-tasks/${task.id}/construct`, { method: "POST" });
    renderTask(constructed.task);
    const payload = constructed.payload;

    if (!state.shareSupported) {
      // 不支持系统分享：标记状态，复制与下载使用同一份 payload.text。
      await api(`/api/share-tasks/${task.id}`, {
        method: "PATCH",
        body: JSON.stringify({ status: "unsupported", version: state.task.version }),
      }).then((body) => renderTask(body.task)).catch(() => {});
      showNotice("当前浏览器不支持 Web Share API，可复制或下载下方同一份纯文本。", "error");
      return;
    }

    try {
      const shareData = { title: payload.title, text: payload.summary };
      if (payload.link) shareData.url = payload.link;
      if (navigator.canShare(shareData) === false) {
        throw new Error("当前载荷无法被系统分享");
      }
      await navigator.share(shareData);

      const latest = await api(`/api/share-tasks/${task.id}`);
      await api(`/api/share-tasks/${task.id}`, {
        method: "PATCH",
        body: JSON.stringify({ status: "shared", version: latest.task.version }),
      }).then((body) => renderTask(body.task));
      showNotice("系统分享完成。", "ok");
    } catch (error) {
      if (isShareAbortError(error)) {
        // 用户取消系统分享：草稿与任务都保留，状态回到可继续的 cancelled。
        const latest = await api(`/api/share-tasks/${task.id}`);
        const body = await api(`/api/share-tasks/${task.id}`, {
          method: "PATCH",
          body: JSON.stringify({ status: "cancelled", version: latest.task.version }),
        });
        renderTask(body.task);
        showNotice("已取消系统分享，草稿未清空，可继续编辑或改用复制/下载。", "info");
      } else {
        throw error;
      }
    }
  } catch (error) {
    showNotice(error.message || "分享流程出错", "error");
  } finally {
    setBusy(false);
  }
}

async function refreshTask() {
  if (!state.task) {
    showNotice("还没有分享任务。", "info");
    return;
  }
  const body = await api(`/api/share-tasks/${state.task.id}`);
  renderTask(body.task);
  showNotice(`已刷新，当前状态：${body.task.status}`, "ok");
}

function bindEvents() {
  els.openShare.addEventListener("click", () => {
    state.lastTrigger = els.openShare;
    restoreDraft();
    clearNotice();
    els.dialog.showModal();
  });

  // 无论通过关闭按钮、Esc 还是 backdrop 关闭，焦点都回到原触发按钮。
  els.dialog.addEventListener("close", () => {
    persistDraft();
    state.lastTrigger?.focus();
  });

  for (const field of [els.title, els.summary, els.link]) {
    field.addEventListener("input", persistDraft);
  }

  els.saveDraft.addEventListener("click", saveDraftFields);
  els.saveCheckpoint.addEventListener("click", createCheckpoint);
  els.constructBtn.addEventListener("click", constructAndShare);
  els.refreshTask.addEventListener("click", refreshTask);
  els.copyBtn.addEventListener("click", () => handleCopy().catch((e) => showNotice(e.message, "error")));
  els.downloadBtn.addEventListener("click", handleDownload);
  els.loadCheckpoints.addEventListener("click", () => loadCheckpoints().catch((e) => showNotice(e.message, "error")));
  els.loadHistory.addEventListener("click", () => loadHistory().catch((e) => showNotice(e.message, "error")));

  if (!state.shareSupported) {
    showNotice("当前浏览器不支持 Web Share API，可直接使用复制或下载。", "error");
  }
}

restoreDraft();
bindEvents();
