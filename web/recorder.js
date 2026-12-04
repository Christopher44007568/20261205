/* 键盘演示动作录制器与回放器。
 * 动作类型：focus / input / shortcut / popup。
 * 回放前核对目标版本；元素消失或选择器变化时暂停并允许重新绑定；
 * 危险提交步骤必须再次确认；取消回放清理全部监听与临时状态。 */
"use strict";

const KB = {};

/* 为元素生成稳定且可读的选择器。 */
KB.selectorFor = function (el) {
  if (!(el instanceof Element)) return "body";
  if (el.id) return "#" + CSS.escape(el.id);
  const parts = [];
  let node = el;
  while (node && node !== document.body) {
    let part = node.tagName.toLowerCase();
    if (node.id) { parts.unshift("#" + CSS.escape(node.id)); break; }
    const parent = node.parentElement;
    if (parent) {
      const same = [...parent.children].filter(
        (c) => c.tagName === node.tagName);
      if (same.length > 1) part += `:nth-of-type(${same.indexOf(node) + 1})`;
    }
    parts.unshift(part);
    node = parent;
  }
  return parts.join(" > ") || "body";
};

KB.isShortcut = function (e) {
  if (e.ctrlKey || e.metaKey || e.altKey) return true;
  return ["Escape", "F1", "F2", "F3", "F4"].includes(e.key);
};

/* ---------------- 录制器 ---------------- */
KB.Recorder = class {
  constructor(onStep) {
    this.onStep = onStep;
    this.steps = [];
    this.seq = 0;
    this.listeners = [];
  }
  listen(target, type, fn, opts) {
    target.addEventListener(type, fn, opts);
    this.listeners.push([target, type, fn, opts]);
  }
  push(step) {
    step.id = "r" + (++this.seq);
    this.steps.push(step);
    this.onStep && this.onStep(step);
  }
  start() {
    this.listen(document, "focusin", (e) => {
      this.push({ type: "focus", selector: KB.selectorFor(e.target),
        danger: !!(e.target.dataset && e.target.dataset.danger) });
    });
    this.listen(document, "input", (e) => {
      this.push({ type: "input", selector: KB.selectorFor(e.target),
        value: e.target.value });
    });
    this.listen(document, "keydown", (e) => {
      if (!KB.isShortcut(e)) return;
      const keys = [];
      if (e.ctrlKey) keys.push("Control");
      if (e.metaKey) keys.push("Meta");
      if (e.altKey) keys.push("Alt");
      if (e.shiftKey) keys.push("Shift");
      if (!keys.includes(e.key)) keys.push(e.key);
      this.push({ type: "shortcut",
        selector: KB.selectorFor(e.target), keys });
    });
    this.listen(document, "toggle", (e) => {
      if (e.target.tagName !== "DIALOG") return;
      this.push({ type: "popup", selector: KB.selectorFor(e.target),
        popupState: e.target.open ? "open" : "closed" });
    }, true);
  }
  /* 停止并清理全部监听，不留临时状态。 */
  stop() {
    for (const [t, type, fn, opts] of this.listeners) {
      t.removeEventListener(type, fn, opts);
    }
    this.listeners = [];
  }
};

/* ---------------- 回放器 ---------------- */
KB.Replayer = class {
  constructor(steps, hooks) {
    this.steps = steps;          // 与录制数组共享引用，重绑只改对应步骤
    this.hooks = hooks || {};
    this.version = null;         // 录制/加载时所属版本
    this.cancelled = false;
    this.paused = false;
    this.rebindTarget = null;    // 临时状态：等待重绑的步骤
    this.cleanupFns = [];
  }
  log(msg) { this.hooks.onLog && this.hooks.onLog(msg); }

  /* 回放前检查目标版本：与当前版本不一致时先核对。 */
  async checkVersion() {
    const res = await fetch("/api/orchestrator/actions");
    const current = await res.json();
    if (this.version && this.version !== current.version) {
      this.log(`版本不一致：录制于 ${this.version}，当前 ${current.version}`);
      const ok = this.hooks.onVersionMismatch
        ? await this.hooks.onVersionMismatch(this.version, current.version)
        : false;
      if (!ok) throw new Error("版本核对未通过，回放中止");
    }
    return current;
  }

  resolve(step) {
    try { return document.querySelector(step.selector); }
    catch { return null; }
  }

  async play() {
    this.cancelled = false;
    await this.checkVersion();
    for (const step of this.steps) {
      if (this.cancelled) break;
      let el = this.resolve(step);
      if (!el && step.selector !== "body") {
        /* 元素消失或选择器变化：暂停，等待重新绑定，绝不继续错误控件。 */
        el = await this.pauseForRebind(step);
        if (!el) break; // 用户在重绑期间取消
      }
      if (step.danger) {
        /* 真实危险提交：每次回放都必须再次确认。 */
        const ok = this.hooks.confirmDanger
          ? await this.hooks.confirmDanger(step) : false;
        if (!ok) { this.log(`已跳过危险步骤 ${step.id}`); continue; }
      }
      if (this.cancelled) break;
      this.execute(step, el || document.body);
      await new Promise((r) => setTimeout(r, 300));
    }
    const done = !this.cancelled;
    this.cleanup();
    this.hooks.onDone && this.hooks.onDone(done);
  }

  /* 暂停并进入重绑模式：用户聚焦/点击新元素，只更新该步骤的选择器。 */
  pauseForRebind(step) {
    this.paused = true;
    this.rebindTarget = step;
    this.log(`步骤 ${step.id} 目标缺失（${step.selector}），请聚焦新元素以重新绑定`);
    this.hooks.onPause && this.hooks.onPause(step);
    return new Promise((resolve) => {
      const handler = (e) => {
        e.preventDefault();
        step.selector = KB.selectorFor(e.target); // 只修改该步骤
        this.log(`步骤 ${step.id} 已重新绑定到 ${step.selector}`);
        finish(e.target);
      };
      const finish = (el) => {
        document.removeEventListener("focusin", handler, true);
        document.removeEventListener("click", handler, true);
        this.paused = false;
        this.rebindTarget = null;
        this.hooks.onResume && this.hooks.onResume(step);
        resolve(this.cancelled ? null : el);
      };
      document.addEventListener("focusin", handler, true);
      document.addEventListener("click", handler, true);
      this.cleanupFns.push(() => {
        document.removeEventListener("focusin", handler, true);
        document.removeEventListener("click", handler, true);
        resolve(null);
      });
    });
  }

  execute(step, el) {
    this.log(`回放 ${step.id} [${step.type}] -> ${step.selector}`);
    switch (step.type) {
      case "focus":
        el.focus && el.focus();
        break;
      case "input":
        el.value = step.value;
        el.dispatchEvent(new Event("input", { bubbles: true }));
        break;
      case "shortcut":
        el.dispatchEvent(new KeyboardEvent("keydown", {
          key: step.keys[step.keys.length - 1],
          ctrlKey: step.keys.includes("Control"),
          metaKey: step.keys.includes("Meta"),
          altKey: step.keys.includes("Alt"),
          shiftKey: step.keys.includes("Shift"),
          bubbles: true,
        }));
        break;
      case "popup":
        if (step.popupState === "open" && el.showModal && !el.open) el.showModal();
        if (step.popupState === "closed" && el.open) el.close();
        break;
    }
  }

  /* 取消回放：清理全部监听与临时状态。 */
  cancel() {
    this.cancelled = true;
    this.cleanup();
    this.log("回放已取消，监听与临时状态已清理");
  }
  cleanup() {
    for (const fn of this.cleanupFns.splice(0)) fn();
    this.paused = false;
    this.rebindTarget = null;
  }
};

/* ---------------- 导入与同步 ---------------- */

/* 导入旧数据：旧检查点与当前版本冲突时先核对，确认后才强制导入。 */
KB.importActions = async function (data, confirmFn) {
  let res = await fetch("/api/orchestrator/import", {
    method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
  if (res.status === 409) {
    const info = await res.json();
    const ok = confirmFn
      ? await confirmFn(info) : false;
    if (!ok) return { status: "rejected", detail: info };
    res = await fetch("/api/orchestrator/import?force=true", {
      method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify(data),
    });
  }
  return { status: "imported", detail: await res.json() };
};

/* 同步两个视图：并发冲突时返回双方版本，绝不悄悄选一个。 */
KB.syncView = async function (baseVersion, view) {
  const res = await fetch("/api/orchestrator/sync", {
    method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ baseVersion, view }),
  });
  const body = await res.json();
  if (res.status === 409) return { status: "conflict", detail: body };
  return { status: body.status, detail: body };
};
