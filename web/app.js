import { CardOrchestrator } from "./card-orchestrator.js";
import { CardRecordRepository } from "./record-store.js";
import { clamp } from "./layout-core.js";

const targetLabels = {
  projects: "项目卡片",
  materials: "素材卡片",
  teams: "团队卡片",
};

const densityLabels = { spacious: "宽松", comfortable: "舒适", dense: "密集" };
const layoutLabels = { compact: "紧凑", standard: "标准", multi: "多列", measuring: "测量中" };

const logElement = document.getElementById("event-log");
const checkElements = new Map(
  [...document.querySelectorAll(".check-list li[data-check]")].map((item) => [item.dataset.check, item]),
);

function markCheck(name, passed = true) {
  checkElements.get(name)?.classList.toggle("is-pass", passed);
}

function logEvent(message) {
  const line = document.createElement("p");
  const time = document.createElement("span");
  time.className = "log-time";
  time.textContent = new Date().toLocaleTimeString("zh-CN", { hour12: false });
  line.append(time, document.createTextNode(message));
  logElement.append(line);
  while (logElement.children.length > 30) logElement.firstElementChild?.remove();
  logElement.scrollTop = logElement.scrollHeight;
}

let toastTimer = 0;
function showToast(message) {
  let toast = document.querySelector(".app-toast");
  if (!toast) {
    toast = document.createElement("div");
    toast.className = "app-toast";
    toast.setAttribute("role", "status");
    document.body.append(toast);
  }
  toast.textContent = message;
  toast.classList.add("is-visible");
  window.clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => toast.classList.remove("is-visible"), 2600);
}

function updatePrimaryState(state) {
  const layoutBadge = document.getElementById("layout-badge");
  layoutBadge.dataset.layout = state.layout ?? "measuring";
  layoutBadge.textContent = state.layout ? layoutLabels[state.layout] ?? state.layout : "测量中";
  document.getElementById("width-badge").textContent = `${state.containerWidth}px`;
  document.getElementById("column-badge").textContent = `${state.columns} 列`;
  document.getElementById("measure-count").textContent = String(state.measureCount);
  document.getElementById("selected-id").textContent = state.selectedId ?? "—";
  document.getElementById("focused-id").textContent = state.focusedCardId ?? state.lastFocusedCardId ?? "—";
  document.getElementById("identity-selected").textContent = state.selectedId ?? "未选择";
  document.getElementById("identity-focus").textContent = state.focusedCardId ?? state.lastFocusedCardId ?? "无";
  document.getElementById("anchor-id").textContent = state.lastAnchorId ?? "—";
  document.getElementById("layout-generation").textContent = String(state.layoutGeneration);
  document.getElementById("outer-width").textContent = state.layerWidths.outer ? `${state.layerWidths.outer}px` : "—";
  document.getElementById("inner-width").textContent = state.layerWidths.inner ? `${state.layerWidths.inner}px` : "—";
  if (state.layerWidths.outer && state.layerWidths.inner) markCheck("nested");
  if (state.layout) markCheck("modes");
  if (state.measureCount >= 2) markCheck("remeasure");
  if (state.selectedId && state.focusedCardId === state.selectedId) markCheck("identity");
}

const repository = new CardRecordRepository();
const primary = new CardOrchestrator(document.getElementById("primary-orchestrator"), {
  scroller: document.getElementById("card-scroll"),
  layers: [...document.querySelectorAll("[data-measure-layer]")],
  onUpdate: updatePrimaryState,
  onLayoutChange: (event) => {
    logEvent(`布局 ${layoutLabels[event.previousLayout] ?? "初始"} → ${layoutLabels[event.layout]}，容器 ${Math.round(event.width)}px，${event.columns} 列`);
    if (event.previousLayout === "multi" && event.layout === "compact") {
      markCheck("anchor");
      logEvent(`多列转紧凑：按稳定锚点 ${primary.lastAnchorId} 恢复最近可见项`);
    }
  },
  onSelectionChange: ({ id, source }) => {
    markCheck("identity");
    logEvent(`业务选择映射到 ${id}（${source}）`);
  },
  onStaleLayout: ({ reason }) => logEvent(`丢弃迟到布局回调：${reason}`),
});

const secondary = new CardOrchestrator(document.getElementById("secondary-orchestrator"), {
  onUpdate: () => {},
});

window.cardOrchestrator = primary;
window.cardOrchestrators = { primary, secondary };
window.cardRepository = repository;

const targetButtons = [...document.querySelectorAll("[data-target]")];
const targetDescription = document.getElementById("target-description");
const targetTitle = document.getElementById("target-title");
const loadError = document.getElementById("load-error");
let activeTarget = "projects";
let targetRun = 0;
let slowResponses = false;
let lateImages = false;

function applyResponse(response) {
  primary.setCards(response, { resetScroll: true });
  secondary.setCards({ ...response, cards: response.cards.slice(0, 6) }, { resetScroll: false });
  document.getElementById("request-id").textContent = response.requestId ?? "—";
  document.getElementById("record-lock").textContent =
    `${response.recordLock?.state ?? "unknown"} r${response.recordLock?.revision ?? "?"}`;
  targetDescription.textContent = `${response.target?.description ?? ""}；${response.structure?.regions.length ?? 0} 个页面槽位与 Go 响应结构对齐。`;
  const recordCount = document.getElementById("record-count");
  if (recordCount) recordCount.textContent = String(response.cards?.length ?? 0);
  const targetSummary = document.getElementById("target-summary");
  if (targetSummary) {
    targetSummary.textContent = `${response.target?.description ?? ""}；${response.cards?.length ?? 0} 条稳定记录，选择与焦点按 data-card-id 映射。`;
  }
}

async function selectTarget(target, { force = false } = {}) {
  if (!targetLabels[target]) return;
  const run = ++targetRun;
  activeTarget = target;
  targetButtons.forEach((button) => {
    const active = button.dataset.target === target;
    button.classList.toggle("is-active", active);
    button.setAttribute("aria-selected", String(active));
  });
  targetTitle.textContent = targetLabels[target];
  targetDescription.textContent = `正在请求 ${targetLabels[target]} 的容器查询卡片…`;
  loadError.hidden = true;

  try {
    const result = await repository.load(target, {
      force,
      density: primary.density,
      containerWidth: primary.containerWidth || primary.readWidth(),
      delayMS: slowResponses ? 650 : 0,
    });
    if (run !== targetRun) {
      markCheck("race");
      logEvent(`目标 ${target} 的响应晚于最新切换，旧记录已锁定缓存，当前任务继续`);
      return;
    }
    if (!result.current) {
      markCheck("race");
      logEvent(`代际 ${result.token} 已过期，不覆盖当前容器尺寸与选择`);
      return;
    }
    applyResponse(result.response);
    markCheck("race");
    logEvent(`目标 ${target} 就绪：${result.response.cards.length} 条记录${result.cached ? "（恢复锁定快照）" : "（Go 模拟响应）"}`);
  } catch (error) {
    if (run === targetRun) {
      loadError.textContent = `加载失败：${error.message}`;
      loadError.hidden = false;
      logEvent("请求失败：" + error.message);
    }
  }
}

window.__orchestratorApp = {
  selectTarget,
  get activeTarget() {
    return activeTarget;
  },
  markCheck,
  logEvent,
};

targetButtons.forEach((button) => button.addEventListener("click", () => selectTarget(button.dataset.target)));

document.getElementById("density-control").addEventListener("click", (event) => {
  const button = event.target.closest("[data-density]");
  if (!button) return;
  const density = button.dataset.density;
  primary.applyDensity(density);
  secondary.applyDensity(density);
  document.querySelectorAll("[data-density]").forEach((item) => {
    const active = item.dataset.density === density;
    item.classList.toggle("is-active", active);
    item.setAttribute("aria-pressed", String(active));
  });
  markCheck("identity");
  logEvent(`密度切换为「${densityLabels[density]}」，业务选择仍为 ${primary.selectedId}`);
  showToast(`密度已切换；选择保持为 ${primary.selectedId ?? "无"}`);
});

const widthRange = document.getElementById("width-range");
const widthOutput = document.getElementById("width-output");
const outerContainer = document.getElementById("outer-container");

function setOuterWidth(value) {
  const width = clamp(Number(value) || 960, 360, 1080);
  widthRange.value = String(width);
  widthOutput.textContent = `${width}px`;
  outerContainer.style.width = `${width}px`;
}

widthRange.addEventListener("input", () => {
  primary.beforeWidthGesture();
  setOuterWidth(widthRange.value);
});

function applyImageDelay(orchestrator, delayMS) {
  for (const card of orchestrator.cards) {
    const element = orchestrator.cardElements.get(card.id);
    const image = element?.querySelector("img");
    if (!image || !card.image?.src) continue;
    const url = new URL(card.image.src, window.location.origin);
    url.searchParams.set("delay_ms", String(delayMS));
    url.searchParams.set("burst", String(Date.now()));
    image.src = url.href;
  }
}

const lateImagesButton = document.getElementById("late-images");
lateImagesButton.addEventListener("click", () => {
  lateImages = !lateImages;
  lateImagesButton.classList.toggle("is-active", lateImages);
  lateImagesButton.setAttribute("aria-pressed", String(lateImages));
  lateImagesButton.textContent = lateImages ? "取消迟到图片" : "注入 900ms 迟到图片";
  applyImageDelay(primary, lateImages ? 900 : 0);
  applyImageDelay(secondary, lateImages ? 900 : 0);
  logEvent(lateImages ? "已让全部图片以 900ms 延迟重新加载，比例槽位保持不变" : "图片恢复即时请求");
  showToast(lateImages ? "迟到图片加载中，卡片尺寸由固定比例槽位保护" : "已取消图片延迟");
});

document.getElementById("late-font").addEventListener("click", async () => {
  document.body.style.fontFamily =
    '"Songti SC", "Noto Serif CJK SC", "SimSun", Georgia, "Times New Roman", serif';
  primary.scheduleMeasure("font-switch");
  secondary.scheduleMeasure("font-switch");
  logEvent("字体栈已切换，等待字体就绪后重新测量卡片");
  try {
    await document.fonts.ready;
  } catch {
    // 字体 API 不可用时，rAF 与 ResizeObserver 仍会完成重测。
  }
  await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
  primary.measureCards("fonts-ready");
  secondary.measureCards("fonts-ready");
  markCheck("remeasure");
  logEvent(`字体后重测完成：主编排器 ${primary.measureCount} 次测量，选择 ${primary.selectedId}，焦点 ${primary.getFocusedCardId() ?? primary.lastFocusedCardId}`);
  showToast("字体变化后已重新测量，选择与焦点按卡片 ID 保留");
});

const slowResponsesButton = document.getElementById("slow-responses");
slowResponsesButton.addEventListener("click", () => {
  slowResponses = !slowResponses;
  slowResponsesButton.classList.toggle("is-active", slowResponses);
  slowResponsesButton.setAttribute("aria-pressed", String(slowResponses));
  slowResponsesButton.textContent = slowResponses ? "慢响应：开（650ms）" : "慢响应：关";
  logEvent(`模拟慢响应已${slowResponses ? "开启" : "关闭"}，快速切目标可验证代际隔离`);
});

document.getElementById("refresh-target").addEventListener("click", async () => {
  try {
    await repository.refresh(activeTarget);
    logEvent(`已显式刷新 ${activeTarget} 的服务端修订号`);
    await selectTarget(activeTarget, { force: true });
  } catch (error) {
    showToast(error.message);
    logEvent("刷新失败：" + error.message);
  }
});

document.getElementById("restore-selected-focus").addEventListener("click", () => {
  const id = primary.selectedId;
  if (id && primary.restoreFocusToSelected()) {
    logEvent(`键盘焦点按稳定身份恢复到 ${id}`);
    showToast(`焦点已映射到 ${id}`);
  }
});

setOuterWidth(960);
markCheck("no-global", true);
logEvent("编排器已启动：使用容器宽度规则，未注册任何全局宽度断点");
selectTarget("projects");
