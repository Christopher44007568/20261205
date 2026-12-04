(() => {
  const RTL = window.RTL;
  if (!RTL) return;

  RTL.reconcile = {
    status: "idle",
    result: null,
    controller: null,
    sequence: 0,
    startedAt: 0,
    confirmed: false,
    stateVersion: 0,
  };

  const nodes = () => ({
    badge: RTL.$("#reconcileStatus"),
    message: RTL.$("#reconcileMessage"),
    check: RTL.$("#checkNow"),
    late: RTL.$("#simulateLate"),
    cancel: RTL.$("#cancelCheck"),
    confirm: RTL.$("#confirmResult"),
    bar: RTL.$("#latencyBar"),
  });

  RTL.setReconcileVisual = () => {
    const el = nodes();
    const status = RTL.reconcile.status;
    if (!el.badge) return;
    const visual = {
      idle: ["未核对", "idle"],
      loading: ["核对中", "loading"],
      pending: ["待确认", "pending"],
      success: ["已确认", "success"],
      error: ["请求失败", "error"],
      canceled: ["已取消", "idle"],
    }[status] || ["未核对", "idle"];
    el.badge.textContent = visual[0];
    el.badge.dataset.tone = visual[1];
    if (el.cancel) el.cancel.hidden = status !== "loading";
    if (el.confirm) el.confirm.disabled = !(status === "pending" && RTL.reconcile.result);
    if (el.check) el.check.disabled = status === "loading";
    if (el.late) el.late.disabled = status === "loading";
  };

  RTL.setReconcileMessage = (message) => {
    const el = nodes();
    if (el.message) el.message.textContent = message;
  };

  RTL.currentCheckpoint = () => ({
    direction: RTL.state.direction,
    selectedTaskId: RTL.state.selectedTaskId,
    page: RTL.state.page,
    date: RTL.state.selectedDate,
    expandedNodeIds: [...RTL.state.expandedNodeIds].sort(),
    selectedNodeId: RTL.state.treeSelectedId,
  });

  RTL.startReconcile = async ({ delayMs = 0 } = {}) => {
    if (RTL.reconcile.status === "loading") {
      RTL.reconcile.controller?.abort();
      RTL.reconcile.sequence += 1;
    }
    const requestID = ++RTL.reconcile.sequence;
    const controller = new AbortController();
    const checkpoint = RTL.currentCheckpoint();
    RTL.reconcile.controller = controller;
    RTL.reconcile.status = "loading";
    RTL.reconcile.result = null;
    RTL.reconcile.confirmed = false;
    RTL.reconcile.startedAt = performance.now();
    RTL.reconcile.stateVersion = RTL.stateVersion || 0;
    RTL.setReconcileVisual();
    RTL.setReconcileMessage("正在读取本地 Go 样例并核对方向契约…");
    const bar = nodes().bar;
    if (bar) {
      bar.style.width = "4%";
      requestAnimationFrame(() => { bar.style.width = "68%"; });
    }

    const query = new URLSearchParams({
      direction: checkpoint.direction,
      selectedTaskId: checkpoint.selectedTaskId,
      page: String(checkpoint.page),
      date: checkpoint.date,
      expandedNodeIds: checkpoint.expandedNodeIds.join(","),
      selectedNodeId: checkpoint.selectedNodeId,
    });
    if (delayMs > 0) query.set("delay_ms", String(delayMs));
    try {
      const response = await fetch(`/api/reconcile?${query}`, {
        headers: { Accept: "application/json" },
        cache: "no-store",
        signal: controller.signal,
      });
      if (!response.ok) throw new Error(`服务返回 ${response.status}`);
      const result = await response.json();
      if (requestID !== RTL.reconcile.sequence) return;
      const elapsed = Math.round(performance.now() - RTL.reconcile.startedAt);
      const lateByTime = elapsed >= 900;
      const lateByState = RTL.reconcile.stateVersion !== (RTL.stateVersion || 0);
      const fingerprintMismatch = result.fingerprint !== RTL.data?.fingerprint;
      RTL.reconcile.result = result;
      RTL.reconcile.status = "pending";
      RTL.reconcile.confirmed = false;
      RTL.reconcile.late = lateByTime || lateByState || fingerprintMismatch;
      const reasons = [];
      if (lateByTime) reasons.push(`${elapsed}ms 迟到响应`);
      if (lateByState) reasons.push("请求期间状态已变化");
      if (fingerprintMismatch) reasons.push("样例指纹不一致");
      if (!result.ok && result.difference) reasons.push(result.difference);
      const summary = reasons.length
        ? `结果已隔离待确认：${reasons.join("；")}`
        : `方向 ${checkpoint.direction.toUpperCase()} · 顺序与名称契约匹配，等待人工确认`;
      RTL.setReconcileVisual();
      RTL.setReconcileMessage(summary);
      if (bar) bar.style.width = "100%";
      RTL.notify(reasons.length ? "迟到/异常结果已隔离，尚未标记成功" : "服务端核对已返回，等待你确认", reasons.length ? "error" : "info");
    } catch (error) {
      if (error.name === "AbortError") {
        if (requestID === RTL.reconcile.sequence) {
          RTL.reconcile.status = "canceled";
          RTL.reconcile.result = null;
          RTL.setReconcileVisual();
          RTL.setReconcileMessage("请求已取消；样例数据与工作副本均未修改");
        }
      } else if (requestID === RTL.reconcile.sequence) {
        RTL.reconcile.status = "error";
        RTL.reconcile.result = null;
        RTL.setReconcileVisual();
        RTL.setReconcileMessage(`核对失败：${error.message}`);
      }
      if (bar) bar.style.width = "0%";
    } finally {
      if (requestID === RTL.reconcile.sequence) RTL.setReconcileVisual();
    }
  };

  RTL.confirmReconcile = () => {
    if (RTL.reconcile.status !== "pending" || !RTL.reconcile.result) return;
    RTL.reconcile.status = "success";
    RTL.reconcile.confirmed = true;
    RTL.setReconcileVisual();
    const result = RTL.reconcile.result;
    RTL.setReconcileMessage(`已人工确认 ${result.direction.toUpperCase()} 契约 · ${result.checked.selectedTaskId} · 第 ${result.checked.page} 页 · ${result.checked.date}`);
    RTL.notify("核对结果已确认；仅此操作会标记成功");
  };

  RTL.cancelReconcile = () => {
    if (RTL.reconcile.status !== "loading") return;
    RTL.reconcile.sequence += 1;
    RTL.reconcile.controller?.abort();
    RTL.reconcile.status = "canceled";
    RTL.reconcile.result = null;
    RTL.setReconcileVisual();
    RTL.setReconcileMessage("请求已取消；样例数据与工作副本均未修改");
    const bar = nodes().bar;
    if (bar) bar.style.width = "0%";
  };

  RTL.invalidateReconcile = () => {
    if (RTL.reconcile.status === "pending" || RTL.reconcile.status === "success") {
      RTL.reconcile.status = "idle";
      RTL.reconcile.result = null;
      RTL.reconcile.confirmed = false;
      RTL.setReconcileVisual();
      RTL.setReconcileMessage("状态或方向已变化，请重新核对");
    }
  };

  RTL.installReconcile = () => {
    RTL.$("#checkNow")?.addEventListener("click", () => RTL.startReconcile());
    RTL.$("#simulateLate")?.addEventListener("click", () => RTL.startReconcile({ delayMs: 1400 }));
    RTL.$("#cancelCheck")?.addEventListener("click", RTL.cancelReconcile);
    RTL.$("#confirmResult")?.addEventListener("click", RTL.confirmReconcile);
    RTL.setReconcileVisual();

    const originalRender = RTL.renderAll;
    RTL.renderAll = () => {
      originalRender();
      RTL.stateVersion = (RTL.stateVersion || 0) + 1;
      RTL.invalidateReconcile();
    };
  };
})();
