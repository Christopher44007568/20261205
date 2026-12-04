/* 长说明渐进展开器面板。
 * 关键点：
 * - 面板是单一 DOM 节点，在桌面侧栏与移动抽屉之间“移动”而非复制，
 *   因此 #help-panel / #help-panel-desc 始终唯一，不产生重复可访问描述。
 * - 打开时保存焦点与页面滚动，关闭时恢复。
 * - 切换宿主时保留阅读位置（scrollTop）。
 */
(function () {
  "use strict";

  const MOBILE_QUERY = "(max-width: 56rem)";

  class HelpPanel {
    constructor() {
      this.media = window.matchMedia(MOBILE_QUERY);
      this.currentField = null;
      this.currentTrigger = null;
      this.savedFocus = null;
      this.savedScrollY = 0;
      this.collapsedForPrint = null;
      this.record = null; // 当前字段响应：{ fieldId, label, versions, current, record }
      this.buildDom();
      this.media.addEventListener("change", () => this.rehost());
      window.addEventListener("beforeprint", () => this.expandForPrint());
      window.addEventListener("afterprint", () => this.restoreAfterPrint());
    }

    buildDom() {
      const panel = document.createElement("section");
      panel.id = "help-panel";
      panel.className = "help-panel";
      panel.setAttribute("aria-labelledby", "help-panel-title");
      panel.hidden = true;

      const header = document.createElement("div");
      header.className = "help-panel-header";
      this.titleEl = document.createElement("h2");
      this.titleEl.className = "help-panel-title";
      this.titleEl.id = "help-panel-title";
      this.versionBadge = document.createElement("span");
      this.versionBadge.className = "version-badge";
      this.closeBtn = document.createElement("button");
      this.closeBtn.type = "button";
      this.closeBtn.className = "help-close";
      this.closeBtn.setAttribute("aria-label", "关闭帮助");
      this.closeBtn.textContent = "×";
      this.closeBtn.addEventListener("click", () => this.close());
      header.append(this.titleEl, this.versionBadge, this.closeBtn);

      // 唯一可访问描述节点：触发按钮的 aria-describedby 指向它。
      this.descEl = document.createElement("p");
      this.descEl.id = "help-panel-desc";
      this.descEl.className = "help-panel-desc";
      this.descEl.hidden = true;

      this.searchHost = document.createElement("div");
      this.searchHost.className = "help-search";

      this.contentEl = document.createElement("div");
      this.contentEl.className = "help-content";
      this.contentEl.addEventListener("scroll", () => this.rememberPosition());

      panel.append(header, this.descEl, this.searchHost, this.contentEl);
      this.panel = panel;
      this.rehost();
    }

    /* 依据断点把同一节点挂到侧栏或抽屉，保留阅读位置与唯一描述关系。 */
    rehost() {
      const sidebar = document.getElementById("help-sidebar");
      const drawer = document.getElementById("help-drawer");
      const slot = document.getElementById("drawer-slot");
      const scrollTop = this.contentEl ? this.contentEl.scrollTop : 0;
      if (this.media.matches) {
        slot.appendChild(this.panel);
        this.panel.setAttribute("role", "dialog");
        this.panel.setAttribute("aria-modal", "true");
        drawer.hidden = this.panel.hidden;
      } else {
        sidebar.appendChild(this.panel);
        this.panel.setAttribute("role", "complementary");
        this.panel.removeAttribute("aria-modal");
        drawer.hidden = true;
      }
      // 宿主切换后恢复阅读位置。
      requestAnimationFrame(() => { this.contentEl.scrollTop = scrollTop; });
    }

    positionKey(fieldId, version) {
      return `helppos:${fieldId}@v${version}`;
    }

    rememberPosition() {
      if (!this.record) return;
      try {
        sessionStorage.setItem(
          this.positionKey(this.record.fieldId, this.record.current),
          String(this.contentEl.scrollTop)
        );
      } catch (_) { /* 隐私模式下忽略 */ }
    }

    savedPosition(fieldId, version) {
      try {
        const raw = sessionStorage.getItem(this.positionKey(fieldId, version));
        return raw === null ? null : Number(raw);
      } catch (_) {
        return null;
      }
    }

    /* 检测同一字段是否存在其它版本的阅读位置（用于版本冲突并列核查）。 */
    staleVersions(fieldId, currentVersion) {
      const out = [];
      try {
        for (let i = 0; i < sessionStorage.length; i++) {
          const key = sessionStorage.key(i);
          const m = key && key.match(/^helppos:(.+)@v(\d+)$/);
          if (m && m[1] === fieldId && Number(m[2]) !== currentVersion) {
            out.push(Number(m[2]));
          }
        }
      } catch (_) { /* ignore */ }
      return out.sort((a, b) => a - b);
    }

    async open(fieldId, trigger) {
      if (this.currentTrigger) {
        this.currentTrigger.setAttribute("aria-expanded", "false");
        this.currentTrigger.removeAttribute("aria-describedby");
      }
      this.savedFocus = trigger || document.activeElement;
      this.savedScrollY = window.scrollY;
      this.currentTrigger = trigger || null;

      let data;
      try {
        const res = await fetch(`/api/help/field/${encodeURIComponent(fieldId)}`);
        data = await res.json();
        if (!res.ok) throw new Error(data.reason || "未知错误");
      } catch (err) {
        this.renderError(fieldId, err.message);
        return;
      }
      this.record = data;
      this.currentField = fieldId;
      this.render();

      if (trigger) {
        trigger.setAttribute("aria-expanded", "true");
        // 唯一描述关系：同一时刻只有一个触发按钮引用唯一描述节点。
        trigger.setAttribute("aria-describedby", "help-panel-desc");
      }
      this.panel.hidden = false;
      this.rehost();

      const pos = this.savedPosition(fieldId, data.current);
      this.contentEl.scrollTop = pos === null ? 0 : pos;
      if (pos === null) this.closeBtn.focus();
    }

    close() {
      this.panel.hidden = true;
      document.getElementById("help-drawer").hidden = true;
      if (this.currentTrigger) {
        this.currentTrigger.setAttribute("aria-expanded", "false");
        this.currentTrigger.removeAttribute("aria-describedby");
      }
      this.record = null;
      this.currentField = null;
      // 恢复打开前的页面滚动与焦点。
      window.scrollTo({ top: this.savedScrollY });
      if (this.savedFocus && document.contains(this.savedFocus)) {
        this.savedFocus.focus();
      }
      this.currentTrigger = null;
    }

    renderError(fieldId, reason) {
      this.record = null;
      this.titleEl.textContent = `无法加载说明：${fieldId}`;
      this.versionBadge.textContent = "";
      this.descEl.textContent = "";
      this.contentEl.textContent = "";
      const box = document.createElement("div");
      box.className = "help-error";
      box.setAttribute("role", "alert");
      box.textContent = `原因：${reason}`;
      this.contentEl.append(box);
      this.panel.hidden = false;
      this.rehost();
    }

    sectionEl(sec) {
      const wrap = document.createElement("section");
      wrap.className = "help-section";
      wrap.dataset.kind = sec.kind;
      const h = document.createElement("h3");
      h.textContent = sec.title;
      const p = document.createElement("p");
      p.textContent = sec.body;
      wrap.append(h, p);
      if (sec.kind === "related" && sec.setting) {
        const jump = document.createElement("button");
        jump.type = "button";
        jump.className = "related-link";
        jump.textContent = `转到关联设置：${sec.setting}`;
        jump.addEventListener("click", () => {
          const target = document.querySelector(`.help-trigger[data-field="${sec.setting}"]`);
          if (target) this.open(sec.setting, target);
        });
        wrap.append(jump);
      }
      return wrap;
    }

    /* 渐进展开：先摘要，点击后展开示例/限制/关联设置。 */
    renderVersionInto(container, rv, { progressive }) {
      const summary = this.sectionEl({ kind: "summary", title: "摘要", body: rv.summary });
      container.append(summary);
      const rest = rv.sections || [];
      if (!rest.length) return;
      if (!progressive) {
        rest.forEach((sec) => container.append(this.sectionEl(sec)));
        return;
      }
      const more = document.createElement("div");
      more.dataset.collapsible = "1";
      rest.forEach((sec) => more.append(this.sectionEl(sec)));
      const toggle = document.createElement("button");
      toggle.type = "button";
      toggle.className = "expander-toggle";
      toggle.setAttribute("aria-expanded", "false");
      toggle.textContent = "展开示例、限制与关联设置";
      toggle.addEventListener("click", () => {
        const opening = more.hidden;
        more.hidden = !opening;
        toggle.setAttribute("aria-expanded", String(opening));
        toggle.textContent = opening ? "收起详细说明" : "展开示例、限制与关联设置";
      });
      more.hidden = true;
      container.append(toggle, more);
    }

    render() {
      const { label, current, record } = this.record;
      this.titleEl.textContent = label;
      this.versionBadge.textContent = `内容 v${current}`;
      this.descEl.textContent = `${label}的长说明：${record.summary}`;
      this.contentEl.textContent = "";

      const stale = this.staleVersions(this.record.fieldId, current);
      if (stale.length > 0) {
        this.renderConflict(stale[stale.length - 1]);
        return;
      }
      this.renderVersionInto(this.contentEl, record, { progressive: true });
    }

    /* 版本冲突：旧版本与当前版本并列展示，便于核查恢复的阅读位置。 */
    async renderConflict(oldVersion) {
      const banner = document.createElement("div");
      banner.className = "conflict-banner";
      banner.setAttribute("role", "status");
      banner.textContent =
        `检测到内容版本冲突：你上次阅读的是 v${oldVersion}，当前为 v${this.record.current}。` +
        "两个版本并列如下，可核查后再继续。";
      this.contentEl.append(banner);

      let oldData = null;
      try {
        const res = await fetch(
          `/api/help/field/${encodeURIComponent(this.record.fieldId)}?version=${oldVersion}`
        );
        oldData = await res.json();
        if (!res.ok) throw new Error(oldData.reason || "未知错误");
      } catch (err) {
        const box = document.createElement("div");
        box.className = "help-error";
        box.textContent = `旧版本不可核查，原因：${err.message}`;
        this.contentEl.append(box);
      }

      const grid = document.createElement("div");
      grid.className = "conflict-compare";
      const mkCol = (title, rv) => {
        const col = document.createElement("div");
        col.className = "conflict-col";
        const h = document.createElement("h4");
        h.textContent = title;
        col.append(h);
        if (rv) this.renderVersionInto(col, rv, { progressive: false });
        return col;
      };
      grid.append(
        mkCol(`旧版本 v${oldVersion}`, oldData && oldData.record),
        mkCol(`当前版本 v${this.record.current}`, this.record.record)
      );
      this.contentEl.append(grid);

      const ack = document.createElement("button");
      ack.type = "button";
      ack.className = "expander-toggle";
      ack.textContent = "已核查，按当前版本继续阅读";
      ack.addEventListener("click", () => {
        try { sessionStorage.removeItem(this.positionKey(this.record.fieldId, oldVersion)); } catch (_) {}
        this.contentEl.textContent = "";
        this.renderVersionInto(this.contentEl, this.record.record, { progressive: true });
        this.contentEl.scrollTop = 0;
      });
      this.contentEl.append(ack);
    }

    /* 打印前展开全部渐进区块、把面板移到可打印宿主，打印后恢复原状。 */
    expandForPrint() {
      if (this.panel.hidden) return;
      this.printHostWasDrawer = this.panel.parentElement
        && this.panel.parentElement.id === "drawer-slot";
      if (this.printHostWasDrawer) {
        document.getElementById("help-sidebar").appendChild(this.panel);
      }
      this.collapsedForPrint = [];
      this.contentEl.querySelectorAll("[data-collapsible][hidden]").forEach((el) => {
        this.collapsedForPrint.push(el);
        el.hidden = false;
      });
    }

    restoreAfterPrint() {
      if (this.printHostWasDrawer) {
        this.printHostWasDrawer = false;
        this.rehost();
      }
      if (!this.collapsedForPrint) return;
      this.collapsedForPrint.forEach((el) => { el.hidden = true; });
      this.collapsedForPrint = null;
    }
  }

  window.HelpPanel = HelpPanel;
})();
