(() => {
  const RTL = window.RTL;
  if (!RTL) return;

  let opener = null;

  const previewTaskRows = () => RTL.filteredTasks().map((task) => `
    <button class="mini-task" type="button" data-preview-task="${RTL.escape(task.id)}"
      aria-pressed="${String(task.id === RTL.state.selectedTaskId)}">
      <i aria-hidden="true"></i><span>${RTL.escape(task.title)}</span>
      <em>${RTL.escape(task.id)}</em>
    </button>`).join("");

  const previewTreeRows = () => RTL.walkTree().map(({ node, depth }) => {
    const hasChildren = RTL.treeHasChildren(node);
    const expanded = RTL.treeIsExpanded(node.id);
    return `
      <button class="mini-tree-node" type="button" data-preview-tree="${RTL.escape(node.id)}"
        data-depth="${Math.min(depth, 3)}" aria-pressed="${String(node.id === RTL.state.treeSelectedId)}">
        ${hasChildren
          ? `<span data-preview-tree-toggle="${RTL.escape(node.id)}" role="button" tabindex="-1"
              aria-label="${expanded ? "收起" : "展开"} ${RTL.escape(node.label)}">${RTL.icon(expanded ? "chevron-down" : "chevron-right")}</span>`
          : `<span class="mini-tree-spacer"></span>`}
        <span>${RTL.escape(node.label)}</span>
      </button>`;
  }).join("");

  const renderPane = (direction) => {
    const pages = RTL.data.pages.map((page) => `
      <button type="button" data-preview-page="${page}" aria-current="${page === RTL.state.page ? "page" : "false"}"
        aria-label="${direction.toUpperCase()} 第 ${page} 页">${page}</button>`).join("");
    const menu = RTL.data.menu.map((item) => `
      <button type="button" data-preview-menu="${RTL.escape(item.id)}">
        ${RTL.icon(item.icon)}<span>${RTL.escape(item.label)}</span><kbd>${RTL.escape(item.shortcut)}</kbd>
      </button>`).join("");
    return `
      <div class="mini-card wide">
        <div class="mini-label"><b>任务列表</b><span>源 ${RTL.sourceTasks.length} · 视图 ${RTL.filteredTasks().length}</span></div>
        <div class="mini-list">${previewTaskRows() || '<span class="mini-empty">无可见任务</span>'}</div>
      </div>
      <div class="mini-card">
        <div class="mini-label"><b>分页</b><span>${RTL.state.page} / ${RTL.data.pages.length}</span></div>
        <div class="mini-pagination">
          <button type="button" data-preview-page="${RTL.state.page - 1}" aria-label="${direction.toUpperCase()} 上一页"
            ${RTL.state.page <= 1 ? "disabled" : ""}>${RTL.icon("arrow-left", "directional")}</button>
          ${pages}
          <button type="button" data-preview-page="${RTL.state.page + 1}" aria-label="${direction.toUpperCase()} 下一页"
            ${RTL.state.page >= RTL.data.pages.length ? "disabled" : ""}>${RTL.icon("arrow-right", "directional")}</button>
        </div>
      </div>
      <div class="mini-card">
        <div class="mini-label"><b>日期</b><span>时间顺序固定</span></div>
        <div class="mini-date">
          <button type="button" class="mini-date-nav" data-preview-date="-1" aria-label="${direction.toUpperCase()} 前一天">${RTL.icon("arrow-left", "directional")}</button>
          ${RTL.icon("calendar")}<span dir="ltr">${RTL.escape(RTL.state.selectedDate)}</span>
          <button type="button" class="mini-date-nav" data-preview-date="1" aria-label="${direction.toUpperCase()} 后一天">${RTL.icon("arrow-right", "directional")}</button>
        </div>
      </div>
      <div class="mini-card">
        <div class="mini-label"><b>菜单</b><span>${RTL.state.menuOpen ? "展开" : "收起"}</span></div>
        <button class="mini-menu-toggle" type="button" data-preview-menu-toggle
          aria-expanded="${String(RTL.state.menuOpen)}">${RTL.state.menuOpen ? "关闭菜单" : "打开菜单"}</button>
        ${RTL.state.menuOpen ? `<div class="mini-menu">${menu}</div>` : ""}
      </div>
      <div class="mini-card wide">
        <div class="mini-label"><b>树形结构</b><span>${RTL.state.expandedNodeIds.size} 个展开</span></div>
        <div class="mini-tree">${previewTreeRows()}</div>
      </div>`;
  };

  RTL.renderPreview = () => {
    if (!RTL.previewOpen || !RTL.data) return;
    const ltr = RTL.$("#previewLtr");
    const rtl = RTL.$("#previewRtl");
    if (ltr) ltr.innerHTML = renderPane("ltr");
    if (rtl) rtl.innerHTML = renderPane("rtl");
  };

  RTL.shiftPreviewDate = (delta) => {
    const selected = RTL.parseISO(RTL.state.selectedDate);
    const date = RTL.utcDate(selected.year, selected.month, selected.day);
    date.setUTCDate(date.getUTCDate() + delta);
    RTL.selectDate(RTL.dateToISO(date.getUTCFullYear(), date.getUTCMonth() + 1, date.getUTCDate()));
  };

  RTL.installPreview = () => {
    const dialog = RTL.$("#compareDialog");
    if (!dialog) return;
    RTL.$("#openCompare")?.addEventListener("click", () => {
      opener = document.activeElement;
      RTL.previewOpen = true;
      dialog.showModal();
      RTL.renderPreview();
      requestAnimationFrame(() => RTL.$("#closeCompare")?.focus());
    });
    RTL.$("#closeCompare")?.addEventListener("click", () => dialog.close());
    RTL.$("#dialogReset")?.addEventListener("click", () => RTL.resetSharedState());
    dialog.addEventListener("close", () => {
      RTL.previewOpen = false;
      const restore = opener?.isConnected ? opener : RTL.$("#openCompare");
      restore?.focus();
      opener = null;
    });
    dialog.addEventListener("click", (event) => {
      if (event.target === dialog) dialog.close();
    });
    dialog.addEventListener("click", (event) => {
      const pane = event.target.closest("[data-preview-pane]");
      if (!pane) return;
      const task = event.target.closest("[data-preview-task]");
      if (task) {
        RTL.selectTask(task.dataset.previewTask);
        requestAnimationFrame(() => pane.querySelector(`[data-preview-task="${task.dataset.previewTask}"]`)?.focus());
        return;
      }
      const tree = event.target.closest("[data-preview-tree]");
      if (tree) {
        const toggle = event.target.closest("[data-preview-tree-toggle]");
        if (toggle) {
          RTL.toggleTreeNode(toggle.dataset.previewTreeToggle);
          requestAnimationFrame(() => pane.querySelector(`[data-preview-tree-toggle="${toggle.dataset.previewTreeToggle}"]`)?.focus());
        } else {
          RTL.selectTreeNode(tree.dataset.previewTree);
          requestAnimationFrame(() => pane.querySelector(`[data-preview-tree="${tree.dataset.previewTree}"]`)?.focus());
        }
        return;
      }
      const page = event.target.closest("[data-preview-page]");
      if (page) {
        RTL.setPage(Number(page.dataset.previewPage), { focus: false });
        requestAnimationFrame(() => pane.querySelector(`[data-preview-page="${RTL.state.page}"]`)?.focus());
        return;
      }
      const date = event.target.closest("[data-preview-date]");
      if (date) {
        RTL.shiftPreviewDate(Number(date.dataset.previewDate));
        requestAnimationFrame(() => pane.querySelector(`[data-preview-date="${date.dataset.previewDate}"]`)?.focus());
        return;
      }
      if (event.target.closest("[data-preview-menu-toggle]")) {
        RTL.state.menuOpen = !RTL.state.menuOpen;
        RTL.renderMenu();
        RTL.renderPreview();
        requestAnimationFrame(() => pane.querySelector("[data-preview-menu-toggle]")?.focus());
      }
    });
  };
})();
