"use strict";

const API = "/api/v1";
const state = {
  layoutId: "us-qwerty",
  language: "zh-CN",
  imeActive: false,
  scope: "page",
  dialogId: "settings",
  layouts: [],
  hints: [],
};

const $ = (sel) => document.querySelector(sel);
const $$ = (sel) => Array.from(document.querySelectorAll(sel));

async function api(path, options = {}) {
  const res = await fetch(API + path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const body = await res.json();
  if (!res.ok || body.error) {
    throw new Error(body.error ? body.error.message : "请求失败");
  }
  // 对账：每次响应都携带服务名与版本。
  $("#service-meta").textContent =
    `${body.service} v${body.version} · 接口 ${body.apiVersion}`;
  return body.data;
}

async function init() {
  try {
    const saved = await api("/state");
    if (saved && saved.prefs && saved.prefs.layoutId) {
      state.layoutId = saved.prefs.layoutId;
      state.language = saved.prefs.language || state.language;
      state.imeActive = !!saved.prefs.imeActive;
      state.scope = saved.prefs.scope || state.scope;
      state.dialogId = saved.prefs.dialogId || state.dialogId;
      $("#recovery-line").textContent =
        "已从本地状态恢复：布局 " + state.layoutId + "，作用域 " + state.scope;
    }
    const layouts = await api("/layouts");
    state.layouts = layouts;
    renderLayoutOptions();
    syncControls();
    bindEvents();
    await refresh();
  } catch (err) {
    $("#service-meta").textContent = "后端连接失败：" + err.message;
  }
}

function renderLayoutOptions() {
  const sel = $("#layout-select");
  sel.innerHTML = "";
  for (const ly of state.layouts) {
    const opt = document.createElement("option");
    opt.value = ly.id;
    opt.textContent = ly.name;
    sel.appendChild(opt);
  }
}

function syncControls() {
  $("#layout-select").value = state.layoutId;
  $("#language-select").value = state.language;
  $("#ime-toggle").checked = state.imeActive;
  $("#ime-state").textContent = state.imeActive ? "激活" : "未激活";
  $("#dialog-select").value = state.dialogId;
  $$(".scope-btn").forEach((btn) =>
    btn.classList.toggle("active", btn.dataset.scope === state.scope)
  );
}

function bindEvents() {
  $("#layout-select").addEventListener("change", async (e) => {
    state.layoutId = e.target.value;
    await refresh();
  });
  $("#language-select").addEventListener("change", async (e) => {
    state.language = e.target.value;
    await refresh();
  });
  $("#ime-toggle").addEventListener("change", async (e) => {
    state.imeActive = e.target.checked;
    syncControls();
    await refresh();
  });
  $("#dialog-select").addEventListener("change", async (e) => {
    state.dialogId = e.target.value;
    if (state.scope === "dialog") await refresh();
  });
  $$(".scope-btn").forEach((btn) =>
    btn.addEventListener("click", async () => {
      state.scope = btn.dataset.scope;
      syncControls();
      await refresh();
    })
  );
  $("#close-dialog").addEventListener("click", async () => {
    $("#dialog-overlay").classList.add("hidden");
    state.scope = "page";
    syncControls();
    await refresh(); // 关闭弹窗后重新计算，恢复页面级提示
  });
}

async function refresh() {
  const payload = {
    layoutId: state.layoutId,
    language: state.language,
    imeActive: state.imeActive,
    scope: state.scope,
    dialogId: state.dialogId,
  };
  const data = await api("/resolve", {
    method: "POST",
    body: JSON.stringify(payload),
  });
  state.hints = data.hints;
  renderKeyboard();
  renderHints($("#hints"), state.hints);
  renderConflicts(state.hints);
  if (state.scope === "dialog") {
    $("#dialog-overlay").classList.remove("hidden");
    renderHints($("#dialog-hints"), state.hints.filter((h) => h.scope === "dialog"));
  } else {
    $("#dialog-overlay").classList.add("hidden");
  }
}

function currentLayout() {
  return state.layouts.find((ly) => ly.id === state.layoutId) || state.layouts[0];
}

function renderKeyboard() {
  const ly = currentLayout();
  const board = $("#keyboard");
  board.innerHTML = "";
  if (!ly) return;

  const hitCodes = new Set(state.hints.map((h) => h.combo.physicalCode));
  const conflictCodes = new Set();
  for (const h of state.hints) {
    if (h.conflicts && h.conflicts.length) conflictCodes.add(h.combo.physicalCode);
  }

  const rows = new Map();
  for (const key of ly.keys) {
    if (!rows.has(key.row)) rows.set(key.row, []);
    rows.get(key.row).push(key);
  }
  const rowNums = Array.from(rows.keys()).sort((a, b) => a - b);
  for (const rowNum of rowNums) {
    const rowEl = document.createElement("div");
    rowEl.className = "kb-row";
    for (const key of rows.get(rowNum).sort((a, b) => a.col - b.col)) {
      const keyEl = document.createElement("div");
      keyEl.className = "key";
      if (conflictCodes.has(key.code)) keyEl.classList.add("conflict");
      else if (hitCodes.has(key.code)) keyEl.classList.add("hit");
      keyEl.innerHTML = `<span>${labelFor(key.code)}</span><span class="code">${key.code}</span>`;
      rowEl.appendChild(keyEl);
    }
    board.appendChild(rowEl);
  }
}

// 键帽文案来自后端布局数据的简化展示：直接用提示里出现过的 display，否则回退物理码。
function labelFor(code) {
  const hit = state.hints.find((h) => h.combo.physicalCode === code);
  if (hit) {
    const parts = hit.combo.display.split("+");
    return parts[parts.length - 1];
  }
  return code.replace(/^(Key|Digit)/, "");
}

function renderHints(container, hints) {
  container.innerHTML = "";
  if (!hints.length) {
    container.innerHTML = '<p class="empty">当前作用域暂无提示</p>';
    return;
  }
  for (const hint of hints) {
    const card = document.createElement("div");
    card.className = "hint-card";

    const head = document.createElement("div");
    head.className = "hint-head";
    head.innerHTML =
      `<span class="combo">${hint.combo.display}</span>` +
      `<span><span class="badge ${hint.scope}">${scopeLabel(hint.scope)}</span></span>`;
    card.appendChild(head);

    const text = document.createElement("div");
    text.textContent = hint.hintText;
    card.appendChild(text);

    const meta = document.createElement("div");
    meta.className = "meta";
    meta.textContent =
      `物理位置 [${hint.combo.physicalPos[0]}, ${hint.combo.physicalPos[1]}] · ` +
      `物理码 ${hint.combo.physicalCode}`;
    card.appendChild(meta);

    const ime = document.createElement("div");
    ime.className = "meta " + (hint.imeEffect === "swallowed" ? "ime-swallowed" :
      hint.imeEffect === "passthrough" ? "ime-passthrough" : "");
    ime.textContent = imeLabel(hint.imeEffect);
    card.appendChild(ime);

    for (const conflict of hint.conflicts || []) {
      const c = document.createElement("div");
      c.className = "conflict-item";
      c.textContent =
        `[${conflictLevelLabel(conflict.level)}] ${conflict.reason}` +
        (conflict.bindingB ? `（${conflict.bindingA} ↔ ${conflict.bindingB}）` : `（${conflict.bindingA}）`);
      card.appendChild(c);
    }

    if (hint.alternatives && hint.alternatives.length) {
      const list = document.createElement("ul");
      list.className = "alt-list";
      for (const alt of hint.alternatives) {
        const li = document.createElement("li");
        li.textContent = `${alt.display} — ${altNote(alt.noteKey)}`;
        list.appendChild(li);
      }
      card.appendChild(list);
    }

    const editRow = document.createElement("div");
    editRow.className = "edit-row";
    const input = document.createElement("input");
    input.type = "text";
    input.value = hint.hintText;
    input.setAttribute("aria-label", "修改提示文案");
    const saveBtn = document.createElement("button");
    saveBtn.textContent = "改文案（不改键位）";
    saveBtn.addEventListener("click", () => saveHintText(hint.bindingId, input.value));
    editRow.appendChild(input);
    editRow.appendChild(saveBtn);
    card.appendChild(editRow);

    container.appendChild(card);
  }
}

function renderConflicts(hints) {
  const box = $("#conflicts");
  const all = [];
  for (const h of hints) {
    for (const c of h.conflicts || []) all.push(c);
  }
  const dedup = new Map();
  for (const c of all) {
    dedup.set(c.bindingA + "|" + (c.bindingB || "") + "|" + c.level, c);
  }
  box.innerHTML = "";
  if (!dedup.size) {
    box.innerHTML = '<p class="empty">未检测到冲突</p>';
    return;
  }
  for (const c of dedup.values()) {
    const item = document.createElement("div");
    item.className = "conflict-item";
    item.textContent =
      `[${conflictLevelLabel(c.level)}] ${c.combo.display || c.combo.key} · ${c.reason}` +
      (c.bindingB ? `（${c.bindingA} ↔ ${c.bindingB}）` : `（${c.bindingA}，浏览器/系统占用）`);
    box.appendChild(item);
  }
}

async function saveHintText(bindingId, text) {
  await api("/hints", {
    method: "POST",
    body: JSON.stringify({ bindingId, language: state.language, text }),
  });
  await refresh(); // 文案刷新，组合键与物理位置保持不变
}

function scopeLabel(scope) {
  return { global: "全局", page: "页面", dialog: "弹窗" }[scope] || scope;
}
function conflictLevelLabel(level) {
  return { global: "全局级", page: "页面级", dialog: "弹窗级", reserved: "保留键" }[level] || level;
}
function imeLabel(effect) {
  if (effect === "swallowed") return "输入法激活：组合键被输入法吞掉，应用收不到";
  if (effect === "passthrough") return "输入法激活：含命令修饰符，组合键透传给应用";
  return "输入法未激活";
}
function altNote(key) {
  return {
    "alt.modifier": "替换修饰符，避开占用",
    "alt.physical": "保留修饰符，改用相邻物理键",
  }[key] || key;
}

init();
