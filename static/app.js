// 无障碍错误恢复中心 —— 客户端逻辑。
// 关键约束：
//  - 暂存内容（输入值、忽略理由、选中项、筛选）按对象隔离，切换对象绝不混用。
//  - 校验请求带序号；迟到响应只渲染为只读快照，不打断当前操作。
//  - 问题列表按表单字段顺序稳定排序，修复/忽略后其他问题位置不变。
"use strict";

const FIELD_ORDER = ["title", "amount", "email", "phone", "due", "priority"];
const GROUPS = [
  { key: "blocking", title: "阻止提交的错误" },
  { key: "suggestion", title: "建议修复" },
  { key: "warning", title: "可忽略警告" },
];

const state = {
  objects: [],
  currentObject: null,
  staged: {}, // objectId -> { values, ignores, selectedIssue, filter }
  issues: [],
  seq: 0, // 最新校验请求序号
};

function stagedFor(objectId) {
  if (!state.staged[objectId]) {
    state.staged[objectId] = {
      values: {},
      ignores: {},
      selectedIssue: null,
      filter: "all",
    };
  }
  return state.staged[objectId];
}

const $ = (sel) => document.querySelector(sel);

function fieldInput(name) {
  return document.querySelector(`#f-${name}`);
}

// ---------- 表单分区 ----------

function setSectionOpen(section, open) {
  const toggle = document.querySelector(`[data-section-toggle="${section}"]`);
  const panel = document.getElementById(`panel-${section}`);
  if (!toggle || !panel) return;
  toggle.setAttribute("aria-expanded", String(open));
  panel.hidden = !open;
}

function isSectionOpen(section) {
  const toggle = document.querySelector(`[data-section-toggle="${section}"]`);
  return toggle && toggle.getAttribute("aria-expanded") === "true";
}

function initSectionToggles() {
  document.querySelectorAll("[data-section-toggle]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const section = btn.dataset.sectionToggle;
      setSectionOpen(section, !isSectionOpen(section));
    });
  });
}

// ---------- 表单值 <-> 当前对象暂存 ----------

function readFormValues() {
  const values = {};
  for (const name of FIELD_ORDER) {
    values[name] = fieldInput(name).value;
  }
  return values;
}

function saveFormToStash() {
  if (!state.currentObject) return;
  stagedFor(state.currentObject).values = readFormValues();
}

function loadStashIntoForm(objectId) {
  const stash = stagedFor(objectId);
  for (const name of FIELD_ORDER) {
    fieldInput(name).value = stash.values[name] || "";
  }
  $("#severityFilter").value = stash.filter;
}

function initFieldListeners() {
  for (const name of FIELD_ORDER) {
    fieldInput(name).addEventListener("input", () => {
      saveFormToStash(); // 保留当前输入到当前对象的暂存
    });
  }
}

// ---------- 校验请求与迟到结果 ----------

async function requestValidate({ slow = false } = {}) {
  const object = state.currentObject;
  if (!object) return;
  saveFormToStash();
  const stash = stagedFor(object);
  const seq = ++state.seq;
  const body = {
    object,
    values: stash.values,
    ignores: stash.ignores,
    slow,
  };
  setStatus(slow ? "慢速校验进行中…" : "校验中…");
  let resp;
  try {
    resp = await fetch("/api/validate", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
  } catch (err) {
    if (seq === state.seq) setStatus("校验请求失败：" + err.message);
    return;
  }
  const data = await resp.json();
  if (seq !== state.seq || data.object !== state.currentObject) {
    // 迟到结果：旧记录只读展示，当前操作不中断。
    renderStaleSnapshot(data);
    return;
  }
  applyValidation(data.issues);
}

function applyValidation(issues) {
  state.issues = sortIssues(issues || []);
  $("#staleNotice").hidden = true; // 新结果生效后收起迟到快照
  renderIssueGroups();
  renderFieldMessages();
  const n = state.issues.length;
  setStatus(n === 0 ? "校验通过，没有待处理问题。" : `发现 ${n} 个问题。`);
}

// 稳定排序：先按组顺序，再按表单字段顺序。修复或忽略一条后，
// 其余问题的相对位置保持不变。
function sortIssues(issues) {
  const groupRank = { blocking: 0, suggestion: 1, warning: 2 };
  return [...issues].sort((a, b) => {
    const g = groupRank[a.severity] - groupRank[b.severity];
    if (g !== 0) return g;
    return FIELD_ORDER.indexOf(a.field) - FIELD_ORDER.indexOf(b.field);
  });
}

function setStatus(text) {
  $("#centerStatus").textContent = text;
}

// ---------- 问题分组渲染 ----------

function renderIssueGroups() {
  const stash = stagedFor(state.currentObject);
  const filter = stash.filter;
  const host = $("#issueGroups");
  host.innerHTML = "";

  for (const group of GROUPS) {
    const issues = state.issues.filter(
      (i) => i.severity === group.key && (filter === "all" || filter === group.key)
    );
    const section = document.createElement("section");
    section.className = `group group-${group.key}`;
    const heading = document.createElement("h3");
    heading.textContent = `${group.title}（${issues.length}）`;
    section.appendChild(heading);

    const list = document.createElement("ul");
    list.className = "issue-list";
    for (const issue of issues) {
      list.appendChild(renderIssueItem(issue, stash));
    }
    section.appendChild(list);
    host.appendChild(section);
  }
  renderIgnoredList(stash);
}

function renderIssueItem(issue, stash) {
  const li = document.createElement("li");
  li.className = "issue";
  li.dataset.issueId = issue.id;
  if (stash.selectedIssue === issue.id) li.classList.add("selected");

  const msg = document.createElement("p");
  msg.className = "msg";
  msg.textContent = issue.message;
  li.appendChild(msg);

  const row = document.createElement("div");
  row.className = "row";

  const jump = document.createElement("button");
  jump.type = "button";
  jump.textContent = "定位到字段";
  jump.addEventListener("click", () => selectAndJump(issue));
  row.appendChild(jump);

  if (issue.fixValue !== undefined && issue.fixValue !== "") {
    const fix = document.createElement("button");
    fix.type = "button";
    fix.textContent = issue.suggestion
      ? `一键修复：${issue.suggestion}`
      : "一键修复";
    fix.addEventListener("click", () => applyFix(issue));
    row.appendChild(fix);
  }

  if (issue.severity === "warning") {
    const ignore = document.createElement("button");
    ignore.type = "button";
    ignore.textContent = "忽略…";
    ignore.addEventListener("click", () => toggleIgnoreForm(li, issue));
    row.appendChild(ignore);
  }

  li.appendChild(row);
  return li;
}

// ---------- 跳转：先展开分区，再聚焦字段，保留当前输入 ----------

function selectAndJump(issue) {
  const stash = stagedFor(state.currentObject);
  stash.selectedIssue = issue.id;
  saveFormToStash(); // 跳转前保留当前输入

  // 目标在隐藏分区时先展开。
  if (!isSectionOpen(issue.section)) {
    setSectionOpen(issue.section, true);
  }

  document.querySelectorAll(".field.jump-target").forEach((el) => {
    el.classList.remove("jump-target");
  });
  const fieldBox = document.querySelector(`.field[data-field="${issue.field}"]`);
  const input = fieldInput(issue.field);
  if (fieldBox) fieldBox.classList.add("jump-target");
  if (input) {
    input.scrollIntoView({ block: "center", behavior: "smooth" });
    input.focus({ preventScroll: true });
  }
  renderIssueGroups(); // 刷新选中高亮，其他问题位置不变
}

// ---------- 一键修复 ----------

async function applyFix(issue) {
  const input = fieldInput(issue.field);
  if (input) input.value = issue.fixValue;
  saveFormToStash();
  const stash = stagedFor(state.currentObject);
  // 修复后选中项移到下一未解决问题，其余问题位置保持稳定。
  const remaining = state.issues.filter((i) => i.id !== issue.id);
  stash.selectedIssue = remaining.length ? remaining[0].id : null;
  await requestValidate();
}

// ---------- 忽略警告（必须记录理由） ----------

function toggleIgnoreForm(li, issue) {
  const existing = li.querySelector(".ignore-reason");
  if (existing) {
    existing.remove();
    return;
  }
  const box = document.createElement("div");
  box.className = "ignore-reason";

  const input = document.createElement("input");
  input.type = "text";
  input.placeholder = "请填写忽略理由（必填）";
  input.setAttribute("aria-label", `忽略「${issue.message}」的理由`);

  const confirm = document.createElement("button");
  confirm.type = "button";
  confirm.textContent = "确认忽略";
  confirm.addEventListener("click", async () => {
    const reason = input.value.trim();
    if (!reason) {
      input.setAttribute("aria-invalid", "true");
      input.focus();
      return;
    }
    const stash = stagedFor(state.currentObject);
    stash.ignores[issue.id] = reason; // 记录理由到当前对象暂存
    if (stash.selectedIssue === issue.id) stash.selectedIssue = null;
    await requestValidate();
  });

  box.appendChild(input);
  box.appendChild(confirm);
  li.appendChild(box);
  input.focus();
}

function renderIgnoredList(stash) {
  const entries = Object.entries(stash.ignores);
  if (!entries.length) return;
  const box = document.createElement("section");
  box.className = "ignored-list";
  const heading = document.createElement("h3");
  heading.textContent = `已忽略的警告（${entries.length}）`;
  box.appendChild(heading);
  const list = document.createElement("ul");
  for (const [id, reason] of entries) {
    const li = document.createElement("li");
    li.textContent = `${id} —— 理由：${reason}`;
    list.appendChild(li);
  }
  box.appendChild(list);
  $("#issueGroups").appendChild(box);
}

// ---------- 迟到结果：只读快照 ----------

function renderStaleSnapshot(data) {
  const notice = $("#staleNotice");
  const host = $("#staleSnapshot");
  host.innerHTML = "";
  const list = document.createElement("ul");
  list.className = "issue-list";
  for (const issue of sortIssues(data.issues || [])) {
    const li = document.createElement("li");
    li.className = "issue";
    li.setAttribute("aria-readonly", "true");
    const msg = document.createElement("p");
    msg.className = "msg";
    msg.textContent = `[${issue.severity}] ${issue.message}`;
    li.appendChild(msg);
    list.appendChild(li);
  }
  host.appendChild(list);
  notice.hidden = false;
}

// ---------- 字段级提示 ----------

function renderFieldMessages() {
  for (const name of FIELD_ORDER) {
    const box = document.querySelector(`.field[data-field="${name}"]`);
    const msgEl = document.getElementById(`msg-${name}`);
    const issue = state.issues.find((i) => i.field === name);
    if (issue) {
      box.classList.add("invalid");
      msgEl.textContent = issue.message;
      fieldInput(name).setAttribute("aria-invalid", "true");
      fieldInput(name).setAttribute("aria-describedby", `msg-${name}`);
    } else {
      box.classList.remove("invalid");
      msgEl.textContent = "";
      fieldInput(name).removeAttribute("aria-invalid");
    }
  }
}

// ---------- 提交：失败保留当前选择，不重新加载整页 ----------

async function submitForm() {
  const object = state.currentObject;
  if (!object) return;
  saveFormToStash();
  const stash = stagedFor(object);
  const seq = ++state.seq;
  $("#submitStatus").textContent = "";
  let resp;
  try {
    resp = await fetch("/api/submit", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        object,
        values: stash.values,
        ignores: stash.ignores,
      }),
    });
  } catch (err) {
    $("#submitStatus").textContent = "提交请求失败：" + err.message;
    return;
  }
  const data = await resp.json();
  if (seq !== state.seq || data.object !== state.currentObject) {
    renderStaleSnapshot(data); // 迟到的提交结果同样只读
    return;
  }
  if (resp.status === 422) {
    // 提交失败：更新问题列表，但保留当前选中项与输入，不刷新页面。
    state.issues = sortIssues(data.issues || []);
    renderIssueGroups();
    renderFieldMessages();
    $("#submitStatus").textContent =
      "提交失败：仍有阻止提交的错误，请处理后重试。";
    return;
  }
  $("#submitStatus").textContent = "";
  setStatus("提交成功。");
}

// ---------- 对象切换：暂存内容严格按对象隔离 ----------

async function switchObject(objectId) {
  if (objectId === state.currentObject) return;
  saveFormToStash(); // 旧对象的输入留在旧对象的暂存里
  state.currentObject = objectId;
  state.seq++; // 使旧对象在途请求全部失效（迟到则只读）
  state.issues = [];
  $("#staleNotice").hidden = true;
  $("#submitStatus").textContent = "";
  loadStashIntoForm(objectId); // 只加载该对象自己的暂存
  renderIssueGroups();
  renderFieldMessages();
  await requestValidate();
}

function initObjectSelect() {
  const select = $("#objectSelect");
  for (const obj of state.objects) {
    const option = document.createElement("option");
    option.value = obj.id;
    option.textContent = obj.name;
    select.appendChild(option);
  }
  select.addEventListener("change", () => switchObject(select.value));
}

function initFilter() {
  $("#severityFilter").addEventListener("change", (e) => {
    // 筛选记入当前对象暂存，切换对象后互不干扰。
    stagedFor(state.currentObject).filter = e.target.value;
    renderIssueGroups();
  });
}

// ---------- 初始化 ----------

async function init() {
  initSectionToggles();
  initFieldListeners();
  initFilter();
  $("#validateBtn").addEventListener("click", () => requestValidate());
  $("#slowValidateBtn").addEventListener("click", () =>
    requestValidate({ slow: true })
  );
  $("#submitBtn").addEventListener("click", submitForm);
  $("#mainForm").addEventListener("submit", (e) => e.preventDefault());

  const resp = await fetch("/api/objects");
  const data = await resp.json();
  state.objects = data.objects || [];
  initObjectSelect();
  if (state.objects.length) {
    state.currentObject = state.objects[0].id;
    $("#objectSelect").value = state.currentObject;
    loadStashIntoForm(state.currentObject);
    await requestValidate();
  }
}

init();
