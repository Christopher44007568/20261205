// app.js — 装配：GridEditor + Go Grid 区域流程客户端 + 可见性/暂存编排 + 静态回退。

import { GridEditor } from "./grid-editor.js";
import { GridFlowClient, FlowRequestError } from "./flow-client.js";
import { buildStaticDocument, stashSelection, restoreSelectionFromStash } from "./layout-core.js";

const $ = (id) => document.getElementById(id);
const STASH_STORAGE_KEY = "grid-area-editor:selection-stash";

const logEl = $("flow-log");
const flowErrorEl = $("flow-error");
const flowErrorMeta = $("flow-error-meta");
const flowStatusDot = $("flow-status-dot");
const flowStatusText = $("flow-status-text");
const flowRoundLabel = $("flow-round-label");
const flowMeta = $("flow-meta");
const failureModeLabel = $("failure-mode-label");

function addLog(level, message, meta = {}) {
  const li = document.createElement("li");
  li.dataset.level = level;
  const time = document.createElement("span");
  time.className = "log-time";
  time.textContent = new Date().toLocaleTimeString("zh-CN", { hour12: false });
  li.appendChild(time);
  li.appendChild(document.createTextNode(message));
  if (meta.requestId) li.title = `requestId=${meta.requestId}`;
  logEl.appendChild(li);
  while (logEl.children.length > 80) logEl.removeChild(logEl.firstChild);
  return li;
}

function setFlowStatus(status, text) {
  flowStatusDot.dataset.status = status;
  flowStatusText.textContent = text;
}

function formatMeta(meta, extra = "") {
  const lines = [];
  lines.push(`flowId: ${meta.flowId || "grid-region-flow"}`);
  if (meta.requestId) lines.push(`requestId: ${meta.requestId}`);
  if (meta.round) lines.push(`round: ${meta.round}`);
  if (meta.upstream) lines.push(`upstream: ${meta.upstream}`);
  if (meta.generatedAt) lines.push(`generatedAt: ${meta.generatedAt}`);
  if (extra) lines.push(extra);
  return lines.join("\n");
}

// ---------- 选择暂存 ----------
let currentStash = null;

function renderStash(stash) {
  const box = $("selection-stash");
  box.dataset.hasStash = stash ? "true" : "false";
  $("stash-empty").hidden = Boolean(stash);
  $("stash-content").hidden = !stash;
  if (!stash) return;
  $("stash-area-name").textContent = stash.areaName || stash.areaId || "（无选择）";
  $("stash-area-id").textContent = stash.areaId ? ` ${stash.areaId}` : "";
  $("stash-meta").textContent = `暂存原因：${stash.reason}${stash.round ? ` · 关联轮次：${stash.round}` : ""}${stash.requestId ? ` · 请求：${stash.requestId}` : ""}`;
  const time = $("stash-time");
  time.textContent = new Date(stash.stashedAt).toLocaleString("zh-CN", { hour12: false });
  time.dateTime = stash.stashedAt;
}

function persistStash(stash) {
  try {
    sessionStorage.setItem(STASH_STORAGE_KEY, JSON.stringify(stash));
  } catch {
    /* 隐私模式等场景下仅保留内存暂存 */
  }
}

function doStash(reason, extra = {}) {
  const selection = editor.getSelection();
  const stash = stashSelection(selection, {
    reason,
    round: extra.round ?? pendingRound ?? null,
    requestId: extra.requestId || null,
  });
  currentStash = stash;
  persistStash(stash);
  renderStash(stash);
  addLog("info", `已暂存当前选择：${selection.areaName || selection.areaId || "无"}（${reason}）`, extra.requestId ? { requestId: extra.requestId } : {});
  return stash;
}

try {
  const raw = sessionStorage.getItem(STASH_STORAGE_KEY);
  if (raw) {
    currentStash = JSON.parse(raw);
    renderStash(currentStash);
  }
} catch {
  currentStash = null;
}

// ---------- Grid 区域可见性 ----------
let gridVisible = true;
let restoredSinceRound = false;

function setGridVisible(visible, reason = "toggle") {
  gridVisible = visible;
  $("stage-scroll").hidden = !visible;
  $("grid-hidden-placeholder").hidden = visible;
  $("toggle-grid-visibility-btn").textContent = visible ? "隐藏 Grid 区域" : "恢复 Grid 区域";
  if (visible) {
    restoredSinceRound = true;
    addLog("success", "Grid 区域恢复可见；新一轮数据进入前将先暂存当前选择。");
    doStash("region-restored");
  } else {
    restoredSinceRound = false;
    addLog("warn", "Grid 区域已隐藏，编辑画布不可见（正式布局与选择保留）。");
  }
}

$("toggle-grid-visibility-btn").addEventListener("click", () => setGridVisible(!gridVisible, "toggle"));
$("restore-grid-btn").addEventListener("click", () => setGridVisible(true, "placeholder"));
$("stash-now-btn").addEventListener("click", () => doStash("manual"));

// ---------- 编辑器装配 ----------
const client = new GridFlowClient("");

const editor = new GridEditor({
  onEvent(event) {
    switch (event.type) {
      case "layout-committed":
        addLog("success", `正式布局已提交：${event.label}`);
        break;
      case "undo":
        addLog("success", `撤销「${event.label}」：行列尺寸与选择已恢复（${event.selection?.areaName || "无选择"}）。`);
        break;
      case "redo":
        addLog("info", `重做「${event.label}」。`);
        break;
      case "drag-conflict":
        addLog("warn", `拖动预览发现 ${event.count} 个冲突（${event.codes.join(", ")}），未覆盖正式布局，已给出回退配置。`);
        break;
      case "fallback-applied":
        addLog("success", `已应用回退配置（${event.strategy}），可撤销。`);
        break;
      case "preview-discarded":
        addLog("info", "已放弃拖动预览，正式布局保持不变。");
        break;
      default:
        break;
    }
  },
});

window.gridAreaEditor = editor;
window.gridFlowClient = client;

// ---------- Go Grid 区域流程：轮次加载（先暂存，后请求） ----------
let roundCursor = 0;
let pendingRound = null;
let loading = false;

function showFlowError(error) {
  const isFlow = error instanceof FlowRequestError;
  const code = isFlow ? error.code : "GRID_FLOW_CLIENT_ERROR";
  const message = isFlow ? error.message : String(error?.message || error);
  flowErrorEl.hidden = false;
  $("flow-error-code").textContent = code;
  $("flow-error-message").textContent = message;
  flowErrorMeta.textContent = isFlow
    ? error.metadataLines().join("\n")
    : `错误：${message}`;
  setFlowStatus("error", "Go 代理失败（布局保持不变）");
  addLog("error", `Grid 区域流程失败响应：${code}｜${message}`, {
    requestId: error?.meta?.requestId || error?.details?.requestId,
  });
}

async function loadRound(forcedRound) {
  if (loading) return;
  if (!gridVisible) {
    addLog("warn", "Grid 区域当前处于隐藏状态，请先恢复可见再载入新一轮数据。");
    return;
  }
  loading = true;
  $("load-round-btn").disabled = true;
  flowErrorEl.hidden = true;
  setFlowStatus("loading", "请求 Go 代理中…");

  const targetRound = forcedRound || roundCursor + 1;
  pendingRound = targetRound;

  // 关键顺序：Grid 区域恢复可见后，新一轮数据进入 Grid 区域之前，先暂存选择。
  const stash = doStash(restoredSinceRound ? "after-restore-before-round" : "before-round");
  restoredSinceRound = false;

  addLog("info", `通过 Go 请求代理请求第 ${targetRound} 轮数据：GET /api/grid-flow/round?round=${targetRound}`);
  try {
    const envelope = await client.fetchRound(targetRound);
    const round = envelope.round;
    if (!round) throw new Error("代理响应缺少 round 载荷");
    roundCursor = round.round;
    pendingRound = null;

    flowRoundLabel.textContent = `第 ${round.round} 轮 · ${round.title}`;
    setFlowStatus("ok", `已载入：${round.id}`);
    flowMeta.textContent = formatMeta(envelope.meta, `roundTitle: ${round.title}`);
    addLog("success", `新一轮数据进入 Grid 区域：${round.title}（${round.id}），requestId=${envelope.meta?.requestId || "—"}`);

    const restored = restoreSelectionFromStash(stash, round.layout);
    editor.applyRoundLayout(round.layout, {
      selection: restored.areaId,
      label: `载入第 ${round.round} 轮：${round.title}`,
    });
    if (restored.restored) {
      addLog("success", `按暂存的稳定区域身份恢复选择：${restored.areaName}`);
    } else {
      addLog("info", `暂存选择（${stash.areaName || stash.areaId || "无"}）在新一轮数据中不存在，已选择首个区域：${restored.areaName}`);
    }
    stash.round = round.round;
    persistStash(stash);
    renderStash(stash);
  } catch (error) {
    showFlowError(error);
  } finally {
    loading = false;
    $("load-round-btn").disabled = false;
  }
}

$("load-round-btn").addEventListener("click", () => loadRound());
$("retry-round-btn").addEventListener("click", () => loadRound(pendingRound || roundCursor + 1));

// ---------- Go 代理故障开关 ----------
function syncFailureLabel(state) {
  const mode = state?.failureMode || "none";
  failureModeLabel.textContent = mode === "none" ? "none（正常）" : `${mode}（已注入）`;
  $("fail-mode").value = mode === "none" ? "none" : mode;
}

$("set-failure-btn").addEventListener("click", async () => {
  const mode = $("fail-mode").value;
  try {
    const state = await client.setFailureMode(mode);
    syncFailureLabel(state);
    addLog(mode === "none" ? "info" : "warn", `Go 代理故障模式已设置为：${mode}`);
  } catch (error) {
    showFlowError(error);
  }
});

$("clear-failure-btn").addEventListener("click", async () => {
  try {
    const state = await client.setFailureMode("none");
    syncFailureLabel(state);
    addLog("success", "Go 代理故障已清除，后续轮次请求恢复正常。");
  } catch (error) {
    showFlowError(error);
  }
});

client.fetchState()
  .then((state) => {
    syncFailureLabel(state);
    setFlowStatus("ok", "Go 代理已连接");
    addLog("success", `已连接 Go Grid 区域流程代理（${state.schema}，${state.roundCount} 个确定性轮次）。`);
  })
  .catch((error) => {
    setFlowStatus("error", "Go 代理未连接");
    addLog("error", `无法连接 Go 代理：${error.message || error}。编辑器仍可本地使用，但流程数据与失败响应不可用。`);
  });

// ---------- 能力检测与静态方案 ----------
const capabilitySelect = $("capability-mode");

function escapeHtml(value) {
  return String(value).replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  })[ch]);
}

function renderStaticFallback(capability) {
  const doc = buildStaticDocument(editor.getLayout(), capability);
  $("static-reason").textContent = doc.capability.reasons.length
    ? doc.capability.reasons.join("；")
    : "当前环境不支持 CSS Grid。";

  const regions = $("static-regions");
  regions.replaceChildren();
  for (const row of doc.regionRows) {
    const card = document.createElement("article");
    card.className = "static-region-card";
    card.dataset.areaId = row.id;
    card.innerHTML = `
      <h3>${escapeHtml(row.label)} <span class="static-badge">${escapeHtml(row.name)}</span></h3>
      <dl>
        <dt>网格位置</dt><dd>${escapeHtml(row.position)}</dd>
        <dt>跨度</dt><dd>${escapeHtml(row.span)}</dd>
        <dt>最小尺寸</dt><dd>${escapeHtml(row.minSize)}</dd>
      </dl>`;
    regions.appendChild(card);
  }

  const table = $("static-tracks");
  table.innerHTML = `<thead><tr><th>轴</th><th>序号</th><th>轨道 ID</th><th>尺寸</th><th>最小</th></tr></thead>`;
  const tbody = document.createElement("tbody");
  for (const row of doc.trackRows) {
    const tr = document.createElement("tr");
    tr.innerHTML = `<td>${row.axis}</td><td>${row.index}</td><td><code>${escapeHtml(row.id)}</code></td><td><code>${escapeHtml(row.size)}</code></td><td>${escapeHtml(row.min)}</td>`;
    tbody.appendChild(tr);
  }
  table.appendChild(tbody);
  $("static-css").textContent = doc.css;
}

function applyCapabilityMode(mode) {
  const capability = editor.setCapabilityMode(mode);
  const badge = $("capability-badge");
  badge.dataset.capability = capability.gridSupported ? "grid" : "static";
  badge.textContent = capability.gridSupported ? "CSS Grid 可用" : "Grid 不支持 · 静态方案";
  if (capability.gridSupported) {
    $("editor-workspace").hidden = false;
    $("static-fallback").hidden = true;
    addLog("info", "能力检测：CSS Grid 可用，使用可视化编辑器。");
  } else {
    $("editor-workspace").hidden = true;
    renderStaticFallback(capability);
    $("static-fallback").hidden = false;
    addLog("warn", "能力不支持/被模拟：已切换到清晰静态方案（区域卡片 + 轨道表 + 可用 CSS）。");
  }
}

capabilitySelect.addEventListener("change", (event) => applyCapabilityMode(event.target.value));
$("static-back-btn").addEventListener("click", () => {
  capabilitySelect.value = "auto";
  applyCapabilityMode("auto");
});
$("static-copy-btn").addEventListener("click", async () => {
  try {
    await navigator.clipboard.writeText($("static-css").textContent);
    addLog("info", "静态方案 CSS 已复制。");
  } catch {
    addLog("warn", "剪贴板不可用，请手动选择静态 CSS 复制。");
  }
});

function initialCapabilityMode() {
  const params = new URLSearchParams(window.location.search);
  const flag = (params.get("force-static") || params.get("no-grid") || "").toLowerCase();
  if (["1", "true", "yes", "on"].includes(flag)) return "force-grid-unsupported";
  if (params.get("grid") === "unsupported" || params.get("capability") === "static") return "force-grid-unsupported";
  return "auto";
}

const initialMode = initialCapabilityMode();
capabilitySelect.value = initialMode;
applyCapabilityMode(initialMode);
addLog("info", "Grid 区域编辑器已就绪：默认五区布局，可拖拽、可撤销、可生成 CSS。");
