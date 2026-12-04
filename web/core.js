(() => {
  const RTL = window.RTL = window.RTL || {};

  RTL.state = {
    direction: "ltr",
    filter: "all",
    selectedTaskId: "T-2048",
    taskOverrides: {},
    menuOpen: false,
    menuIndex: 0,
    page: 3,
    calendarYear: 2026,
    calendarMonth: 12,
    selectedDate: "2026-12-05",
    calendarOpen: false,
    treeSelectedId: "design-system",
    expandedNodeIds: new Set(["workspace", "design-system", "release"]),
  };

  RTL.data = null;
  RTL.sourceTasks = null;
  RTL.previewOpen = false;
  RTL.$ = (selector, root = document) => root.querySelector(selector);
  RTL.$$ = (selector, root = document) => [...root.querySelectorAll(selector)];

  RTL.icon = (name, extraClass = "") => {
    const clean = String(name || "").replace(/[^a-z0-9-]/gi, "");
    return `<svg class="${extraClass}" aria-hidden="true"><use href="#i-${clean}"/></svg>`;
  };

  RTL.escape = (value = "") => String(value)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");

  RTL.statusLabel = (status) => ({
    active: "进行中",
    review: "待复核",
    done: "已完成",
    canceled: "已取消",
  }[status] || status);

  RTL.priorityLabel = (priority) => ({
    high: "HIGH",
    medium: "MED",
    low: "LOW",
  }[priority] || priority);

  RTL.effectiveTasks = () => {
    return (RTL.data?.tasks || []).map((task) => ({
      ...task,
      status: RTL.state.taskOverrides[task.id] || task.status,
    }));
  };

  RTL.filteredTasks = () => {
    const tasks = RTL.effectiveTasks();
    if (RTL.state.filter === "open") {
      return tasks.filter((task) => task.status === "active" || task.status === "review");
    }
    if (RTL.state.filter === "canceled") {
      return tasks.filter((task) => task.status === "canceled");
    }
    return tasks;
  };

  RTL.selectedTask = () => {
    return RTL.effectiveTasks().find((task) => task.id === RTL.state.selectedTaskId) || null;
  };

  RTL.notify = (message, tone = "info") => {
    const region = RTL.$("#toastRegion");
    if (!region) return;
    const toast = document.createElement("div");
    toast.className = `toast ${tone}`;
    toast.textContent = message;
    region.append(toast);
    window.setTimeout(() => toast.remove(), 4200);
  };

  RTL.formatLongDate = (iso) => {
    const [year, month, day] = iso.split("-").map(Number);
    return `${year}年${month}月${day}日`;
  };

  RTL.dateToISO = (year, month, day) => {
    return `${year}-${String(month).padStart(2, "0")}-${String(day).padStart(2, "0")}`;
  };

  RTL.parseISO = (iso) => {
    const [year, month, day] = iso.split("-").map(Number);
    return { year, month, day };
  };

  RTL.utcDate = (year, month, day) => new Date(Date.UTC(year, month - 1, day));

  RTL.setDirection = (direction) => {
    if (direction !== "ltr" && direction !== "rtl") return;
    RTL.state.direction = direction;
    document.documentElement.dir = direction;
    document.documentElement.lang = "zh-CN";
    RTL.$$("[data-set-direction]").forEach((button) => {
      button.setAttribute("aria-pressed", String(button.dataset.setDirection === direction));
    });
    const label = RTL.$("#currentDirectionLabel");
    if (label) {
      label.textContent = direction === "rtl" ? "RTL · 从右至左" : "LTR · 从左至右";
    }
    RTL.renderAll();
  };

  RTL.resetSharedState = ({ keepDirection = true, announce = true } = {}) => {
    const direction = keepDirection ? RTL.state.direction : "ltr";
    Object.assign(RTL.state, {
      direction,
      filter: "all",
      selectedTaskId: "T-2048",
      taskOverrides: {},
      menuOpen: false,
      menuIndex: 0,
      page: 3,
      calendarYear: 2026,
      calendarMonth: 12,
      selectedDate: "2026-12-05",
      calendarOpen: false,
      treeSelectedId: "design-system",
      expandedNodeIds: new Set(["workspace", "design-system", "release"]),
    });
    RTL.closeAnchoredLayers?.({ restoreFocus: false });
    RTL.renderAll();
    if (announce) RTL.notify("共享状态已重置；Go 样例数据未改动");
  };

  RTL.renderContract = () => {
    const grid = RTL.$("#contractGrid");
    if (!grid || !RTL.data) return;
    const taskIDs = RTL.data.order.tasks.slice(0, 3).map((id) => `<span class="order-chip">${RTL.escape(id)}</span>`).join('<span class="order-arrow">→</span>');
    const names = RTL.data.accessibleNames.slice(0, 5).map((entry) => (
      `<div class="contract-row"><span>${RTL.escape(entry.id)}</span><code>${RTL.escape(entry.name)}</code></div>`
    )).join("");
    const shortcuts = RTL.data.shortcuts.slice(0, 6).map((entry) => (
      `<div class="contract-row"><span>${RTL.escape(entry.action)}</span><code>${RTL.escape(entry.keys)}</code></div>`
    )).join("");
    grid.innerHTML = `
      <div class="contract-block">
        <h3>数据顺序 / 冻结</h3>
        <div class="order-flow">${taskIDs}</div>
        <div class="contract-status">${RTL.icon("check")} LTR 与 RTL 返回相同任务序</div>
      </div>
      <div class="contract-block">
        <h3>可访问名称 / 冻结</h3>
        <div class="contract-list">${names}</div>
      </div>
      <div class="contract-block">
        <h3>快捷键 / 冻结</h3>
        <div class="contract-list">${shortcuts}</div>
        <div class="contract-status">${RTL.icon("check")} 键位映射不参与镜像</div>
      </div>`;
  };

  RTL.renderAll = () => {
    RTL.renderTasks?.();
    RTL.renderMenu?.();
    RTL.renderCalendar?.();
    RTL.renderPagination?.();
    RTL.renderTree?.();
    RTL.renderContract?.();
    RTL.renderPreview?.();
  };

  RTL.updateSampleMeta = () => {
    if (!RTL.data) return;
    const revision = RTL.$("#sampleRevision");
    const fingerprint = RTL.$("#sampleFingerprint");
    if (revision) revision.textContent = RTL.data.revision;
    if (fingerprint) {
      fingerprint.textContent = RTL.data.fingerprint.replace("sha256:", "").slice(0, 18) + "…";
      fingerprint.title = RTL.data.fingerprint;
    }
  };

  RTL.loadSample = async () => {
    const response = await fetch("/api/gallery?direction=ltr", {
      headers: { Accept: "application/json" },
      cache: "no-store",
    });
    if (!response.ok) throw new Error(`样例服务返回 ${response.status}`);
    RTL.data = await response.json();
    RTL.sourceTasks = Object.freeze(RTL.data.tasks.map((task) => Object.freeze({ ...task })));
    RTL.updateSampleMeta();
  };

  RTL.boot = async () => {
    RTL.bindDirections?.();
    try {
      await RTL.loadSample();
      RTL.installComponents?.();
      RTL.installReconcile?.();
      RTL.installPreview?.();
      RTL.setDirection("ltr");
    } catch (error) {
      RTL.notify(`无法加载本地 Go 样例：${error.message}`, "error");
      const status = RTL.$("#reconcileStatus");
      if (status) {
        status.textContent = "服务不可用";
        status.dataset.tone = "error";
      }
    }
  };

  RTL.bindDirections = () => {
    RTL.$$("[data-set-direction]").forEach((button) => {
      button.addEventListener("click", () => RTL.setDirection(button.dataset.setDirection));
    });
    RTL.$("#resetState")?.addEventListener("click", () => RTL.resetSharedState());
  };

  window.addEventListener("DOMContentLoaded", RTL.boot, { once: true });
})();
