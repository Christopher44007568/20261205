(() => {
  const RTL = window.RTL;
  if (!RTL) return;

  const taskStatusText = (task) => RTL.statusLabel(task.status);
  const isOpenStatus = (status) => status === "active" || status === "review";

  RTL.installComponents = () => {
    RTL.bindTaskList();
    RTL.bindMenu();
    RTL.bindCalendar();
    RTL.bindPagination();
    RTL.bindTree();
    document.addEventListener("pointerdown", RTL.handleOutsidePointer);
    document.addEventListener("keydown", RTL.handleGlobalEscape);
  };

  RTL.renderTasks = () => {
    const list = RTL.$("#taskList");
    if (!list || !RTL.data) return;
    let tasks = RTL.filteredTasks();
    if (!tasks.some((task) => task.id === RTL.state.selectedTaskId)) {
      RTL.state.selectedTaskId = tasks[0]?.id || RTL.data.tasks[0]?.id || "";
    }
    const selected = RTL.state.selectedTaskId;
    list.innerHTML = tasks.length ? tasks.map((task) => {
      const source = RTL.sourceTasks.find((item) => item.id === task.id);
      const canChange = source?.status !== "canceled";
      const action = task.status === "canceled" && canChange ? "恢复" : "取消";
      return `
        <div class="task-row" id="task-opt-${RTL.escape(task.id)}" role="option"
          data-task-id="${RTL.escape(task.id)}" tabindex="-1"
          aria-selected="${String(task.id === selected)}"
          aria-label="任务 ${RTL.escape(task.id)}，${RTL.escape(task.title)}，${taskStatusText(task)}">
          <span class="task-check" aria-hidden="true">${RTL.icon("check")}</span>
          <div class="task-copy">
            <span class="task-title-line"><strong>${RTL.escape(task.title)}</strong>
              <span class="priority-tag priority-${RTL.escape(task.priority)}">${RTL.priorityLabel(task.priority)}</span>
            </span>
            <small>${RTL.escape(task.description)} · ${RTL.escape(task.assignee)}</small>
          </div>
          <div class="task-side">
            <span class="task-id">${RTL.escape(task.id)}</span>
            <span class="task-status status-${RTL.escape(task.status)}"><i></i>${taskStatusText(task)}</span>
            ${canChange ? `<button class="task-action" type="button" data-task-action="${RTL.escape(task.id)}"
              aria-label="${action}任务 ${RTL.escape(task.id)}">${action}</button>` : ""}
          </div>
        </div>`;
    }).join("") : `<div class="empty-list">当前过滤条件下没有任务<br>源数据仍保留 ${RTL.sourceTasks.length} 条</div>`;
    list.setAttribute("aria-activedescendant", selected ? `task-opt-${selected}` : "");
    const count = RTL.$("#taskCount");
    if (count) count.textContent = String(tasks.length);
    const stamp = RTL.$("#taskDataStamp");
    if (stamp) stamp.textContent = `视图 ${tasks.length} · 源 ${RTL.sourceTasks.length}`;
    const note = RTL.$("#taskFootNote");
    const selectedTask = RTL.selectedTask();
    if (note) note.textContent = selectedTask ? `选中 ${selectedTask.id} · ${selectedTask.updatedAt}` : "仅过滤视图变化";
    RTL.$$(".filter-tabs [data-task-filter]").forEach((button) => {
      button.setAttribute("aria-pressed", String(button.dataset.taskFilter === RTL.state.filter));
    });
  };

  RTL.bindTaskList = () => {
    const list = RTL.$("#taskList");
    if (!list) return;
    RTL.$$(".filter-tabs [data-task-filter]").forEach((button) => {
      button.addEventListener("click", () => {
        RTL.state.filter = button.dataset.taskFilter;
        RTL.renderAll();
      });
    });
    list.addEventListener("click", (event) => {
      const action = event.target.closest("[data-task-action]");
      if (action) {
        event.stopPropagation();
        RTL.changeTaskStatus(action.dataset.taskAction);
        return;
      }
      const row = event.target.closest("[data-task-id]");
      if (!row) return;
      RTL.selectTask(row.dataset.taskId, { focus: true });
    });
    list.addEventListener("keydown", (event) => {
      const tasks = RTL.filteredTasks();
      if (!tasks.length) return;
      const current = Math.max(0, tasks.findIndex((task) => task.id === RTL.state.selectedTaskId));
      let next = current;
      if (event.key === "ArrowDown") next = Math.min(tasks.length - 1, current + 1);
      else if (event.key === "ArrowUp") next = Math.max(0, current - 1);
      else if (event.key === "Home") next = 0;
      else if (event.key === "End") next = tasks.length - 1;
      else if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        RTL.openMenuAtTrigger?.();
        return;
      } else return;
      event.preventDefault();
      RTL.selectTask(tasks[next].id, { focus: true });
    });
  };

  RTL.selectTask = (id, { focus = false } = {}) => {
    if (!RTL.effectiveTasks().some((task) => task.id === id)) return;
    RTL.state.selectedTaskId = id;
    RTL.renderAll();
    if (focus) RTL.$("#taskList")?.focus();
  };

  RTL.changeTaskStatus = (id) => {
    const task = RTL.effectiveTasks().find((item) => item.id === id);
    if (!task) return;
    const source = RTL.sourceTasks.find((item) => item.id === id);
    if (!source || source.status === "canceled") return;
    if (task.status === "canceled") {
      delete RTL.state.taskOverrides[id];
      RTL.notify(`已恢复 ${id} 的工作副本状态；源数据未改动`);
    } else {
      RTL.state.taskOverrides[id] = "canceled";
      RTL.notify(`已取消 ${id} 的工作副本；过滤仅改变视图，源数据未改动`);
      if (!RTL.filteredTasks().some((item) => item.id === id)) {
        RTL.state.selectedTaskId = RTL.filteredTasks()[0]?.id || id;
      }
    }
    RTL.renderAll();
  };

  RTL.renderMenu = () => {
    const trigger = RTL.$("#menuTrigger");
    const layer = RTL.$("#actionMenu");
    if (!trigger || !layer || !RTL.data) return;
    trigger.setAttribute("aria-expanded", String(RTL.state.menuOpen));
    layer.hidden = !RTL.state.menuOpen;
    const target = RTL.$("#menuTargetLabel");
    if (target) {
      target.textContent = `任务列表 / ${RTL.state.filter === "all" ? "全部" : RTL.state.filter === "open" ? "进行中" : "已取消"}`;
    }
    layer.innerHTML = RTL.data.menu.map((item, index) => `
      <button class="menu-item" type="button" role="menuitem" data-menu-id="${RTL.escape(item.id)}"
        data-menu-index="${index}" ${item.id === "delete" ? 'aria-disabled="true"' : ""}>
        ${RTL.icon(item.icon)}
        <span class="menu-item-copy"><strong>${RTL.escape(item.label)}</strong><small>${RTL.escape(item.description)}</small></span>
        <kbd>${RTL.escape(item.shortcut)}</kbd>
      </button>`).join("");
  };

  RTL.bindMenu = () => {
    const trigger = RTL.$("#menuTrigger");
    const layer = RTL.$("#actionMenu");
    if (!trigger || !layer) return;
    trigger.addEventListener("click", () => {
      RTL.state.menuOpen = !RTL.state.menuOpen;
      RTL.renderMenu();
      if (RTL.state.menuOpen) RTL.focusMenuItem(0);
      else trigger.focus();
    });
    trigger.addEventListener("keydown", (event) => {
      if (event.key === "ArrowDown") {
        event.preventDefault();
        RTL.state.menuOpen = true;
        RTL.renderMenu();
        RTL.focusMenuItem(0);
      }
    });
    layer.addEventListener("click", (event) => {
      const item = event.target.closest("[data-menu-id]");
      if (item) RTL.activateMenuItem(item.dataset.menuId);
    });
    layer.addEventListener("keydown", (event) => {
      const items = RTL.$$("[data-menu-index]", layer);
      if (!items.length) return;
      const current = Math.max(0, items.indexOf(document.activeElement));
      let next = current;
      if (event.key === "ArrowDown") next = (current + 1) % items.length;
      else if (event.key === "ArrowUp") next = (current - 1 + items.length) % items.length;
      else if (event.key === "Home") next = 0;
      else if (event.key === "End") next = items.length - 1;
      else if (event.key === "Escape") {
        event.preventDefault();
        RTL.closeMenu(true);
        return;
      } else if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        RTL.activateMenuItem(items[current].dataset.menuId);
        return;
      } else return;
      event.preventDefault();
      RTL.focusMenuItem(next);
    });
  };

  RTL.focusMenuItem = (index) => {
    const items = RTL.$$("#actionMenu [data-menu-index]");
    if (!items.length) return;
    const safe = Math.max(0, Math.min(index, items.length - 1));
    RTL.state.menuIndex = safe;
    items[safe].focus();
  };

  RTL.openMenuAtTrigger = () => {
    RTL.state.menuOpen = true;
    RTL.renderMenu();
    RTL.$("#menuTrigger")?.focus();
    RTL.focusMenuItem(0);
  };

  RTL.closeMenu = (restoreFocus = false) => {
    RTL.state.menuOpen = false;
    RTL.renderMenu();
    if (restoreFocus) RTL.$("#menuTrigger")?.focus();
  };

  RTL.activateMenuItem = (id) => {
    const item = RTL.data.menu.find((entry) => entry.id === id);
    if (!item) return;
    if (item.id === "delete") {
      RTL.notify("删除是危险操作：样例已拦截，未修改任何底层数据", "error");
    } else {
      RTL.notify(`已执行「${item.label}」；图标与快捷键语义保持不变`);
    }
    RTL.closeMenu(true);
  };

  RTL.renderCalendar = () => {
    const field = RTL.$("#dateField");
    const popover = RTL.$("#datePopover");
    const grid = RTL.$("#calendarGrid");
    const weekdays = RTL.$("#calendarWeekdays");
    if (!field || !popover || !grid || !RTL.data) return;
    const focusedDate = document.activeElement?.dataset?.date;
    field.setAttribute("aria-expanded", String(RTL.state.calendarOpen));
    popover.hidden = !RTL.state.calendarOpen;
    const value = RTL.$("#dateFieldValue");
    if (value) value.textContent = RTL.formatLongDate(RTL.state.selectedDate);
    const monthLabel = RTL.$("#calendarMonthLabel");
    if (monthLabel) monthLabel.textContent = `${RTL.state.calendarYear}年${RTL.state.calendarMonth}月`;
    if (weekdays) {
      weekdays.innerHTML = ["日", "一", "二", "三", "四", "五", "六"].map((day) => `<span>${day}</span>`).join("");
    }
    const first = RTL.utcDate(RTL.state.calendarYear, RTL.state.calendarMonth, 1);
    const start = new Date(first);
    start.setUTCDate(1 - first.getUTCDay());
    const marked = new Set(RTL.data.calendar.marked);
    const cells = [];
    for (let offset = 0; offset < 42; offset += 1) {
      const date = new Date(start);
      date.setUTCDate(start.getUTCDate() + offset);
      const year = date.getUTCFullYear();
      const month = date.getUTCMonth() + 1;
      const day = date.getUTCDate();
      const iso = RTL.dateToISO(year, month, day);
      const classes = [
        "calendar-day",
        month !== RTL.state.calendarMonth ? "is-outside" : "",
        marked.has(iso) ? "is-marked" : "",
        iso === "2026-12-05" ? "" : "",
      ].filter(Boolean).join(" ");
      const selected = iso === RTL.state.selectedDate;
      cells.push(`<button class="${classes}" type="button" role="gridcell" data-date="${iso}"
        aria-selected="${String(selected)}" aria-label="${RTL.formatLongDate(iso)}"
        tabindex="${selected ? "0" : "-1"}" ${iso === "2026-12-05" ? 'data-today="true"' : ""}>${day}</button>`);
    }
    grid.innerHTML = cells.join("");
    const foot = RTL.$("#dateFootNote");
    if (foot) foot.textContent = RTL.state.calendarOpen ? "键盘 ← → 逐日移动" : "由样例数据固定";
    if (focusedDate && RTL.state.calendarOpen) {
      requestAnimationFrame(() => {
        RTL.$(`[data-date="${focusedDate}"]`)?.focus();
      });
    }
  };

  RTL.bindCalendar = () => {
    const field = RTL.$("#dateField");
    const popover = RTL.$("#datePopover");
    const grid = RTL.$("#calendarGrid");
    if (!field || !popover || !grid) return;
    field.addEventListener("click", () => {
      RTL.state.calendarOpen = !RTL.state.calendarOpen;
      RTL.renderCalendar();
      if (RTL.state.calendarOpen) {
        requestAnimationFrame(() => {
          (grid.querySelector('[aria-selected="true"]') || field).focus();
        });
      }
    });
    field.addEventListener("keydown", (event) => {
      if (event.key === "Escape" && RTL.state.calendarOpen) {
        event.preventDefault();
        RTL.closeCalendar(true);
      }
    });
    RTL.$("#calendarPrev")?.addEventListener("click", () => RTL.shiftCalendarMonth(-1));
    RTL.$("#calendarNext")?.addEventListener("click", () => RTL.shiftCalendarMonth(1));
    grid.addEventListener("click", (event) => {
      const day = event.target.closest("[data-date]");
      if (day) RTL.selectDate(day.dataset.date, { close: true });
    });
    grid.addEventListener("keydown", (event) => {
      if (!RTL.state.calendarOpen) return;
      if (event.key === "Escape") {
        event.preventDefault();
        RTL.closeCalendar(true);
        return;
      }
      if (event.key === "Enter" || event.key === " ") return;
      const offset = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7 }[event.key];
      if (!offset) return;
      event.preventDefault();
      const selected = RTL.parseISO(RTL.state.selectedDate);
      const current = RTL.utcDate(selected.year, selected.month, selected.day);
      current.setUTCDate(current.getUTCDate() + offset);
      RTL.selectDate(RTL.dateToISO(current.getUTCFullYear(), current.getUTCMonth() + 1, current.getUTCDate()), { close: false });
      requestAnimationFrame(() => RTL.$(`[data-date="${RTL.state.selectedDate}"]`)?.focus());
    });
  };

  RTL.shiftCalendarMonth = (delta) => {
    let month = RTL.state.calendarMonth + delta;
    let year = RTL.state.calendarYear;
    if (month < 1) { month = 12; year -= 1; }
    if (month > 12) { month = 1; year += 1; }
    RTL.state.calendarMonth = month;
    RTL.state.calendarYear = year;
    RTL.renderCalendar();
  };

  RTL.selectDate = (iso, { close = false } = {}) => {
    const { year, month } = RTL.parseISO(iso);
    RTL.state.selectedDate = iso;
    RTL.state.calendarYear = year;
    RTL.state.calendarMonth = month;
    if (close) RTL.state.calendarOpen = false;
    RTL.renderAll();
    if (close) RTL.$("#dateField")?.focus();
  };

  RTL.closeCalendar = (restoreFocus = false) => {
    RTL.state.calendarOpen = false;
    RTL.renderCalendar();
    if (restoreFocus) RTL.$("#dateField")?.focus();
  };

  RTL.renderPagination = () => {
    if (!RTL.data) return;
    const numbers = RTL.$("#pageNumbers");
    if (!numbers) return;
    numbers.innerHTML = RTL.data.pages.map((page) => `
      <button class="page-number" type="button" data-page="${page}"
        aria-label="第 ${page} 页" aria-current="${page === RTL.state.page ? "page" : "false"}">${page}</button>`).join("");
    const prev = RTL.$("#pagePrev");
    const next = RTL.$("#pageNext");
    if (prev) prev.disabled = RTL.state.page <= 1;
    if (next) next.disabled = RTL.state.page >= RTL.data.pages.length;
    const pill = RTL.$("#pagePositionPill");
    if (pill) pill.textContent = `${RTL.state.page} / ${RTL.data.pages.length}`;
    const start = (RTL.state.page - 1) * 4 + 1;
    const end = start + 3;
    const startNode = RTL.$("#pageRangeStart");
    const endNode = RTL.$("#pageRangeEnd");
    if (startNode) startNode.textContent = String(start);
    if (endNode) endNode.textContent = String(end);
    const logic = RTL.$(".logic-step:not([data-logic]) b");
    if (logic) logic.textContent = String(RTL.state.page);
  };

  RTL.setPage = (page, { focus = true } = {}) => {
    const max = RTL.data?.pages.length || 1;
    const next = Math.max(1, Math.min(max, page));
    if (next === RTL.state.page) return;
    RTL.state.page = next;
    RTL.renderAll();
    if (focus) {
      requestAnimationFrame(() => RTL.$(`[data-page="${next}"]`)?.focus());
    }
  };

  RTL.bindPagination = () => {
    RTL.$("#pageNumbers")?.addEventListener("click", (event) => {
      const button = event.target.closest("[data-page]");
      if (button) RTL.setPage(Number(button.dataset.page));
    });
    RTL.$("#pagePrev")?.addEventListener("click", () => RTL.setPage(RTL.state.page - 1, { focus: false }));
    RTL.$("#pageNext")?.addEventListener("click", () => RTL.setPage(RTL.state.page + 1, { focus: false }));
  };

  RTL.walkTree = () => {
    const rows = [];
    const visit = (nodes, depth, parentId) => {
      nodes.forEach((node, index) => {
        rows.push({ node, depth, parentId, index, siblings: nodes.length });
        if (node.children?.length && RTL.state.expandedNodeIds.has(node.id)) {
          visit(node.children, depth + 1, node.id);
        }
      });
    };
    visit(RTL.data?.tree || [], 1, null);
    return rows;
  };

  RTL.treeIsExpanded = (id) => RTL.state.expandedNodeIds.has(id);
  RTL.treeHasChildren = (node) => Boolean(node.children?.length);

  RTL.renderTree = () => {
    const tree = RTL.$("#projectTree");
    if (!tree || !RTL.data) return;
    const rows = RTL.walkTree();
    if (!rows.some((row) => row.node.id === RTL.state.treeSelectedId)) {
      RTL.state.treeSelectedId = rows[0]?.node.id || "";
    }
    tree.innerHTML = rows.map(({ node, depth, index, siblings }) => {
      const expanded = RTL.treeIsExpanded(node.id);
      const hasChildren = RTL.treeHasChildren(node);
      return `
        <div class="tree-node" id="tree-node-${RTL.escape(node.id)}" role="treeitem"
          data-tree-id="${RTL.escape(node.id)}" data-kind="${RTL.escape(node.kind)}"
          aria-level="${depth}" aria-posinset="${index + 1}" aria-setsize="${siblings}"
          aria-selected="${String(node.id === RTL.state.treeSelectedId)}"
          ${hasChildren ? `aria-expanded="${String(expanded)}"` : ""}>
          <span class="tree-indent" style="width:${Math.max(0, depth - 1) * 14}px" aria-hidden="true"></span>
          ${hasChildren ? `<button class="tree-toggle" type="button" data-tree-toggle="${RTL.escape(node.id)}"
            aria-label="${expanded ? "收起" : "展开"} ${RTL.escape(node.label)}">
            ${RTL.icon(expanded ? "chevron-down" : "chevron-right")}</button>` : `<span class="tree-toggle is-leaf"></span>`}
          <span class="tree-icon">${RTL.icon(node.kind === "file" ? "file" : "folder")}</span>
          <span class="tree-label">${RTL.escape(node.label)}</span>
          <span class="tree-meta">${RTL.escape(node.meta || "")}</span>
        </div>`;
    }).join("");
    tree.setAttribute("aria-activedescendant", `tree-node-${RTL.state.treeSelectedId}`);
    const count = RTL.$("#treeExpandedCount");
    if (count) count.textContent = String(RTL.state.expandedNodeIds.size);
  };

  RTL.selectTreeNode = (id, { focus = false } = {}) => {
    if (!RTL.walkTree().some((row) => row.node.id === id)) return;
    RTL.state.treeSelectedId = id;
    RTL.renderAll();
    if (focus) RTL.$("#projectTree")?.focus();
  };

  RTL.toggleTreeNode = (id) => {
    const row = RTL.walkTree().find((entry) => entry.node.id === id);
    if (!row || !RTL.treeHasChildren(row.node)) return;
    if (RTL.state.expandedNodeIds.has(id)) {
      RTL.state.expandedNodeIds.delete(id);
      if (RTL.isDescendant(id, RTL.state.treeSelectedId)) RTL.state.treeSelectedId = id;
    } else {
      RTL.state.expandedNodeIds.add(id);
    }
    RTL.renderAll();
  };

  RTL.isDescendant = (ancestorId, nodeId) => {
    const search = (nodes) => nodes.some((node) => {
      if (node.id !== ancestorId) return search(node.children || []);
      return RTL.containsTreeNode(node.children || [], nodeId);
    });
    return search(RTL.data?.tree || []);
  };

  RTL.containsTreeNode = (nodes, id) => nodes.some((node) => node.id === id || RTL.containsTreeNode(node.children || [], id));

  RTL.bindTree = () => {
    const tree = RTL.$("#projectTree");
    if (!tree) return;
    tree.addEventListener("click", (event) => {
      const toggle = event.target.closest("[data-tree-toggle]");
      if (toggle) {
        event.stopPropagation();
        RTL.toggleTreeNode(toggle.dataset.treeToggle);
        return;
      }
      const node = event.target.closest("[data-tree-id]");
      if (node) RTL.selectTreeNode(node.dataset.treeId, { focus: true });
    });
    tree.addEventListener("keydown", (event) => {
      const rows = RTL.walkTree();
      if (!rows.length) return;
      let index = Math.max(0, rows.findIndex((row) => row.node.id === RTL.state.treeSelectedId));
      const current = rows[index];
      if (event.key === "ArrowDown") index = Math.min(rows.length - 1, index + 1);
      else if (event.key === "ArrowUp") index = Math.max(0, index - 1);
      else if (event.key === "Home") index = 0;
      else if (event.key === "End") index = rows.length - 1;
      else if (event.key === "ArrowRight") {
        event.preventDefault();
        if (RTL.treeHasChildren(current.node) && !RTL.treeIsExpanded(current.node.id)) {
          RTL.toggleTreeNode(current.node.id);
        } else if (RTL.treeHasChildren(current.node)) {
          const child = rows[index + 1];
          if (child) RTL.selectTreeNode(child.node.id, { focus: true });
        }
        return;
      } else if (event.key === "ArrowLeft") {
        event.preventDefault();
        if (RTL.treeHasChildren(current.node) && RTL.treeIsExpanded(current.node.id)) {
          RTL.toggleTreeNode(current.node.id);
        } else if (current.parentId) {
          RTL.selectTreeNode(current.parentId, { focus: true });
        }
        return;
      } else if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        RTL.selectTreeNode(current.node.id, { focus: true });
        return;
      } else return;
      event.preventDefault();
      RTL.selectTreeNode(rows[index].node.id, { focus: true });
    });
  };

  RTL.handleOutsidePointer = (event) => {
    if (RTL.state.menuOpen && !event.target.closest("#actionMenu, #menuTrigger")) {
      RTL.closeMenu(false);
    }
    if (RTL.state.calendarOpen && !event.target.closest("#datePopover, #dateField")) {
      RTL.closeCalendar(false);
    }
  };

  RTL.handleGlobalEscape = (event) => {
    if (event.key !== "Escape") return;
    if (RTL.state.menuOpen) {
      event.preventDefault();
      RTL.closeMenu(true);
    } else if (RTL.state.calendarOpen) {
      event.preventDefault();
      RTL.closeCalendar(true);
    }
  };

  RTL.closeAnchoredLayers = ({ restoreFocus = false } = {}) => {
    if (RTL.state.menuOpen) RTL.closeMenu(restoreFocus);
    if (RTL.state.calendarOpen) RTL.closeCalendar(restoreFocus);
  };
})();
