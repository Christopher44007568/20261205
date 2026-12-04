"use strict";

/* 本地格式实验台核心逻辑。
 * 设计要点：
 * - 不支持的 locale 明确回退并标明来源，绝不抛错退出。
 * - 日期跨时区、货币小数位、负数格式分别独立处理。
 * - 复制格式说明为纯函数，不修改当前预览状态。
 * - 历史对比独立于当前配置，切换配置后保留。
 * - 非法输入返回带字段定位的错误对象。
 * - 导入历史时按对象身份（identity key）去重。
 */

const state = {
  inputs: {
    date: null,      // Date 对象（合法时）
    number: null,    // Number
    amount: null,    // Number
    currency: "USD", // ISO 4217
  },
  configs: [],        // [{ id, locale, timeZone }]
  activeConfigId: null,
  history: [],        // 快照列表，切换配置不影响
  importedIds: new Set(), // 导入去重：对象身份集合
  errors: [],         // [{ field, message }]
};

let configSeq = 0;

/* ---------- 可定位错误 ---------- */

function clearErrors() {
  state.errors = [];
  document.querySelectorAll(".field-error").forEach((el) => (el.textContent = ""));
  document.querySelectorAll(".field input").forEach((el) => el.classList.remove("invalid"));
}

function pushError(field, message) {
  state.errors.push({ field, message });
  const slot = document.querySelector(`[data-error-for="${field}"]`);
  if (slot) slot.textContent = message;
  const input = document.getElementById(field);
  if (input) input.classList.add("invalid");
}

function renderErrors() {
  const list = document.getElementById("errorList");
  list.innerHTML = "";
  for (const err of state.errors) {
    const li = document.createElement("li");
    const code = document.createElement("code");
    code.textContent = err.field;
    li.appendChild(code);
    li.appendChild(document.createTextNode("： " + err.message));
    list.appendChild(li);
  }
}

/* ---------- locale 回退解析（不抛错） ---------- */

// 返回 { requested, resolved, fellBack, source }
function resolveLocale(requested) {
  const fallbackChain = [];
  let resolved = null;

  if (requested && typeof requested === "string") {
    try {
      const supported = Intl.NumberFormat.supportedLocalesOf([requested]);
      if (supported.length > 0) {
        resolved = supported[0];
      } else {
        fallbackChain.push(`运行时不支持 "${requested}"`);
      }
    } catch (e) {
      // 语法非法的 locale（如 "!!!"）：RangeError，捕获后回退
      fallbackChain.push(`locale 语法非法（${e.message}）`);
    }
  } else {
    fallbackChain.push("未提供 locale");
  }

  if (resolved === null) {
    resolved = new Intl.NumberFormat().resolvedOptions().locale;
    fallbackChain.push(`回退到运行时默认 locale "${resolved}"`);
  }

  return {
    requested: requested || "(空)",
    resolved,
    fellBack: fallbackChain.length > 0,
    source: fallbackChain.join("；") || "用户指定",
  };
}

// 返回 { requested, resolved, fellBack, source }
function resolveTimeZone(requested) {
  if (!requested) {
    const resolved = Intl.DateTimeFormat().resolvedOptions().timeZone;
    return { requested: "(空)", resolved, fellBack: true, source: `未提供时区，回退到系统时区 "${resolved}"` };
  }
  try {
    // 非法时区会抛 RangeError，这里捕获而不是退出
    new Intl.DateTimeFormat("en-US", { timeZone: requested });
    return { requested, resolved: requested, fellBack: false, source: "用户指定" };
  } catch (e) {
    const resolved = Intl.DateTimeFormat().resolvedOptions().timeZone;
    return { requested, resolved, fellBack: true, source: `时区 "${requested}" 无效（${e.message}），回退到系统时区 "${resolved}"` };
  }
}

/* ---------- 输入解析（返回可定位错误） ---------- */

function parseInputs(raw) {
  const errors = [];
  const parsed = { date: null, number: null, amount: null, currency: "USD" };

  if (raw.date && raw.date.trim()) {
    const d = new Date(raw.date.trim());
    if (Number.isNaN(d.getTime())) {
      errors.push({ field: "dateInput", message: `无法解析日期 "${raw.date}"，请使用 ISO 8601，如 2026-12-05T23:30:00Z` });
    } else {
      parsed.date = d;
    }
  } else {
    errors.push({ field: "dateInput", message: "日期为必填项" });
  }

  if (raw.number && raw.number.trim()) {
    const n = Number(raw.number.trim());
    if (!Number.isFinite(n)) {
      errors.push({ field: "numberInput", message: `"${raw.number}" 不是有限数字` });
    } else {
      parsed.number = n;
    }
  } else {
    errors.push({ field: "numberInput", message: "数字为必填项" });
  }

  if (raw.amount && raw.amount.trim()) {
    const a = Number(raw.amount.trim());
    if (!Number.isFinite(a)) {
      errors.push({ field: "amountInput", message: `"${raw.amount}" 不是有限金额` });
    } else {
      parsed.amount = a;
    }
  } else {
    errors.push({ field: "amountInput", message: "金额为必填项" });
  }

  const cur = (raw.currency || "").trim().toUpperCase();
  if (!/^[A-Z]{3}$/.test(cur)) {
    errors.push({ field: "currencyInput", message: `货币代码 "${raw.currency}" 不是 3 位字母的 ISO 4217 代码` });
  } else {
    parsed.currency = cur;
  }

  return { parsed, errors };
}

/* ---------- 格式化引擎：日期 / 数字 / 货币 / 负数 分别处理 ---------- */

// 日期：跨时区变化检测。返回各时区下的格式化结果与是否跨日。
function formatDateAcross(date, localeInfo, tzInfo, referenceTz) {
  const opts = { dateStyle: "full", timeStyle: "long", timeZone: tzInfo.resolved };
  let text;
  try {
    text = new Intl.DateTimeFormat(localeInfo.resolved, opts).format(date);
  } catch (e) {
    text = `(格式化失败：${e.message})`;
  }

  // 与参考时区比较“日历日”是否发生变化
  const dayOf = (tz) =>
    new Intl.DateTimeFormat("en-CA", { timeZone: tz, year: "numeric", month: "2-digit", day: "2-digit" }).format(date);
  let crossDay = false;
  let refDay = null;
  let localDay = null;
  try {
    localDay = dayOf(tzInfo.resolved);
    refDay = referenceTz ? dayOf(referenceTz) : null;
    crossDay = refDay !== null && localDay !== refDay;
  } catch (e) {
    /* 时区已回退，不会到这里；保底忽略 */
  }

  return { text, localDay, refDay, crossDay };
}

// 数字：标准十进制格式
function formatNumber(value, localeInfo) {
  try {
    return new Intl.NumberFormat(localeInfo.resolved, { maximumFractionDigits: 6 }).format(value);
  } catch (e) {
    return `(格式化失败：${e.message})`;
  }
}

// 货币：小数位由货币决定（JPY=0、BHD=3 等），单独暴露小数位信息
function formatCurrency(amount, currency, localeInfo) {
  let fractionDigits = null;
  let text;
  try {
    const fmt = new Intl.NumberFormat(localeInfo.resolved, { style: "currency", currency });
    const resolved = fmt.resolvedOptions();
    fractionDigits = resolved.maximumFractionDigits;
    text = fmt.format(amount);
  } catch (e) {
    return { text: `(货币 "${currency}" 格式化失败：${e.message})`, fractionDigits: null, failed: true };
  }
  return { text, fractionDigits, failed: false };
}

// 负数格式：单独处理，展示负金额的呈现方式
function formatNegative(amount, currency, localeInfo) {
  const negative = -Math.abs(amount);
  const currencyResult = formatCurrency(negative, currency, localeInfo);
  let plain;
  try {
    plain = new Intl.NumberFormat(localeInfo.resolved, { maximumFractionDigits: 6 }).format(negative);
  } catch (e) {
    plain = `(格式化失败：${e.message})`;
  }
  return { negative, plain, currency: currencyResult };
}

/* ---------- 单配置求值（纯函数，不触碰 state） ---------- */

function evaluateConfig(config, inputs) {
  const localeInfo = resolveLocale(config.locale);
  const tzInfo = resolveTimeZone(config.timeZone);
  const referenceTz = Intl.DateTimeFormat().resolvedOptions().timeZone;

  const result = {
    configId: config.id,
    locale: localeInfo,
    timeZone: tzInfo,
    date: null,
    number: null,
    currency: null,
    negative: null,
  };

  if (inputs.date) result.date = formatDateAcross(inputs.date, localeInfo, tzInfo, referenceTz);
  if (inputs.number !== null) result.number = formatNumber(inputs.number, localeInfo);
  if (inputs.amount !== null) {
    result.currency = formatCurrency(inputs.amount, inputs.currency, localeInfo);
    result.negative = formatNegative(inputs.amount, inputs.currency, localeInfo);
  }
  return result;
}

/* ---------- 渲染 ---------- */

function renderConfigList() {
  const list = document.getElementById("configList");
  list.innerHTML = "";
  for (const cfg of state.configs) {
    const li = document.createElement("li");
    if (cfg.id === state.activeConfigId) li.classList.add("active");
    const label = document.createElement("span");
    label.textContent = `${cfg.locale} @ ${cfg.timeZone || "(系统时区)"}`;
    li.appendChild(label);

    const localeInfo = resolveLocale(cfg.locale);
    if (localeInfo.fellBack) {
      const badge = document.createElement("span");
      badge.className = "badge";
      badge.title = localeInfo.source;
      badge.textContent = `回退→${localeInfo.resolved}`;
      li.appendChild(badge);
    }

    const removeBtn = document.createElement("button");
    removeBtn.type = "button";
    removeBtn.className = "secondary";
    removeBtn.textContent = "移除";
    removeBtn.addEventListener("click", (ev) => {
      ev.stopPropagation();
      state.configs = state.configs.filter((c) => c.id !== cfg.id);
      if (state.activeConfigId === cfg.id) {
        state.activeConfigId = state.configs.length ? state.configs[0].id : null;
      }
      renderAll();
    });
    li.appendChild(removeBtn);

    li.addEventListener("click", () => {
      // 切换配置只影响预览，历史对比保持不变
      state.activeConfigId = cfg.id;
      renderAll();
    });
    list.appendChild(li);
  }
}

function resultCard(result) {
  const card = document.createElement("div");
  card.className = "card";
  const h3 = document.createElement("h3");
  h3.textContent = `${result.locale.requested} @ ${result.timeZone.requested}`;
  card.appendChild(h3);

  const dl = document.createElement("dl");
  const row = (k, v, cls) => {
    const dt = document.createElement("dt");
    dt.textContent = k;
    const dd = document.createElement("dd");
    dd.textContent = v;
    if (cls) dd.className = cls;
    dl.appendChild(dt);
    dl.appendChild(dd);
  };

  if (result.locale.fellBack) row("locale 回退", `${result.locale.requested} → ${result.locale.resolved}（来源：${result.locale.source}）`, "fallback-note");
  if (result.timeZone.fellBack) row("时区回退", result.timeZone.source, "fallback-note");
  if (result.date) {
    row("日期", result.date.text);
    if (result.date.crossDay) {
      row("跨日", `参考时区日期 ${result.date.refDay} → 本时区 ${result.date.localDay}`, "crossday");
    }
  }
  if (result.number !== null) row("数字", result.number);
  if (result.currency) {
    row("金额", result.currency.text);
    if (result.currency.fractionDigits !== null) row("货币小数位", String(result.currency.fractionDigits));
  }
  if (result.negative) {
    row("负数(数字)", result.negative.plain);
    row("负数(货币)", result.negative.currency.text);
  }

  card.appendChild(dl);
  return card;
}

function renderPreview() {
  const grid = document.getElementById("previewGrid");
  grid.innerHTML = "";
  const active = state.configs.find((c) => c.id === state.activeConfigId);
  if (!active) {
    grid.textContent = "尚未选择配置，请先添加。";
    return;
  }
  grid.appendChild(resultCard(evaluateConfig(active, state.inputs)));
}

function renderHistory() {
  const box = document.getElementById("historyList");
  box.innerHTML = "";
  for (const snap of state.history) {
    const item = document.createElement("div");
    item.className = "history-item";
    const h4 = document.createElement("h4");
    h4.textContent = `${snap.id} · ${snap.savedAt} · ${snap.results.length} 组配置`;
    item.appendChild(h4);
    for (const r of snap.results) item.appendChild(resultCard(r));
    box.appendChild(item);
  }
}

function renderAll() {
  renderConfigList();
  renderPreview();
  renderHistory();
  renderErrors();
}

/* ---------- 格式说明（纯函数：复制不修改预览） ---------- */

function buildSpec() {
  const lines = [];
  lines.push("# 本地格式实验台 · 格式配置说明");
  lines.push(`生成时间: ${new Date().toISOString()}`);
  lines.push(`输入: date=${state.inputs.date ? state.inputs.date.toISOString() : "(未设置)"} number=${state.inputs.number} amount=${state.inputs.amount} currency=${state.inputs.currency}`);
  lines.push("");
  for (const cfg of state.configs) {
    const r = evaluateConfig(cfg, state.inputs);
    lines.push(`## ${cfg.locale} @ ${cfg.timeZone || "(系统时区)"}`);
    lines.push(`- locale: 请求=${r.locale.requested} 实际=${r.locale.resolved}${r.locale.fellBack ? `（回退，来源：${r.locale.source}）` : ""}`);
    lines.push(`- 时区: 请求=${r.timeZone.requested} 实际=${r.timeZone.resolved}${r.timeZone.fellBack ? `（回退，来源：${r.timeZone.source}）` : ""}`);
    if (r.date) {
      lines.push(`- 日期: ${r.date.text}`);
      if (r.date.crossDay) lines.push(`- 跨日: ${r.date.refDay} → ${r.date.localDay}`);
    }
    if (r.number !== null) lines.push(`- 数字: ${r.number}`);
    if (r.currency) {
      lines.push(`- 金额: ${r.currency.text}`);
      if (r.currency.fractionDigits !== null) lines.push(`- 货币小数位: ${r.currency.fractionDigits}`);
    }
    if (r.negative) {
      lines.push(`- 负数(数字): ${r.negative.plain}`);
      lines.push(`- 负数(货币): ${r.negative.currency.text}`);
    }
    lines.push("");
  }
  return lines.join("\n");
}

async function copySpec() {
  const spec = buildSpec(); // 纯函数，不触碰预览状态
  try {
    await navigator.clipboard.writeText(spec);
  } catch (e) {
    // 剪贴板不可用（如非安全上下文）时降级到临时 textarea
    const ta = document.createElement("textarea");
    ta.value = spec;
    document.body.appendChild(ta);
    ta.select();
    document.execCommand("copy");
    ta.remove();
  }
}

/* ---------- 历史快照与导入去重 ---------- */

function snapshotHistory() {
  const snap = {
    id: `snap-${Date.now()}-${state.history.length}`,
    savedAt: new Date().toISOString(),
    inputs: {
      date: state.inputs.date ? state.inputs.date.toISOString() : null,
      number: state.inputs.number,
      amount: state.inputs.amount,
      currency: state.inputs.currency,
    },
    results: state.configs.map((cfg) => evaluateConfig(cfg, state.inputs)),
  };
  state.history.push(snap);
  renderHistory();
}

// 对象身份：优先使用条目自带 id，否则用结构哈希作为身份键
function identityOf(entry) {
  if (entry && typeof entry.id === "string" && entry.id) return `id:${entry.id}`;
  return `struct:${JSON.stringify(entry)}`;
}

function importHistory(entries) {
  if (!Array.isArray(entries)) {
    pushError("importFile", "导入内容必须是快照数组");
    renderErrors();
    return { added: 0, skipped: 0 };
  }
  let added = 0;
  let skipped = 0;
  for (const entry of entries) {
    const key = identityOf(entry);
    if (state.importedIds.has(key)) {
      skipped += 1; // 同一对象身份已存在，去重跳过
      continue;
    }
    state.importedIds.add(key);
    state.history.push(entry);
    added += 1;
  }
  renderHistory();
  return { added, skipped };
}

function exportHistory() {
  const blob = new Blob([JSON.stringify(state.history, null, 2)], { type: "application/json" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = "format-lab-history.json";
  a.click();
  URL.revokeObjectURL(url);
}

/* ---------- 边界数据（由 Go 接口桩生成） ---------- */

async function loadBoundaryData() {
  clearErrors();
  let data;
  try {
    const resp = await fetch("boundary-data.json", { cache: "no-store" });
    if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
    data = await resp.json();
  } catch (e) {
    pushError("loadBoundaryBtn", `无法读取 boundary-data.json（请先在仓库根目录运行 Go 桩：go run ./stub -out web/boundary-data.json）：${e.message}`);
    renderErrors();
    return;
  }

  if (data.flow !== "本地格式实验流程" || !Array.isArray(data.cases)) {
    pushError("loadBoundaryBtn", "boundary-data.json 结构不符合“本地格式实验流程”约定");
    renderErrors();
    return;
  }

  // 应用第一条用例的输入，并把全部用例的 locale/时区加入对比配置
  const first = data.cases[0];
  if (first && first.inputs) {
    document.getElementById("dateInput").value = first.inputs.date || "";
    document.getElementById("numberInput").value = first.inputs.number ?? "";
    document.getElementById("amountInput").value = first.inputs.amount ?? "";
    document.getElementById("currencyInput").value = first.inputs.currency || "";
    applyInputs();
  }
  for (const c of data.cases) {
    for (const cfg of c.configs || []) {
      addConfig(cfg.locale, cfg.timeZone);
    }
  }
}

/* ---------- 动作与事件绑定 ---------- */

function applyInputs() {
  clearErrors();
  const { parsed, errors } = parseInputs({
    date: document.getElementById("dateInput").value,
    number: document.getElementById("numberInput").value,
    amount: document.getElementById("amountInput").value,
    currency: document.getElementById("currencyInput").value,
  });
  for (const err of errors) pushError(err.field, err.message);
  if (errors.length === 0) {
    state.inputs = parsed;
  }
  renderAll();
}

function addConfig(locale, timeZone) {
  const tzInfo = resolveTimeZone(timeZone);
  if (timeZone && tzInfo.fellBack) {
    // 不阻止添加：以回退形式呈现，并在错误区给出可定位提示
    pushError("tzInput", tzInfo.source);
  }
  const cfg = { id: `cfg-${++configSeq}`, locale: locale || "", timeZone: timeZone || "" };
  state.configs.push(cfg);
  state.activeConfigId = cfg.id;
  renderAll();
}

function init() {
  document.getElementById("applyBtn").addEventListener("click", applyInputs);
  document.getElementById("addConfigBtn").addEventListener("click", () => {
    clearErrors();
    addConfig(document.getElementById("localeInput").value.trim(), document.getElementById("tzInput").value.trim());
  });
  document.getElementById("snapshotBtn").addEventListener("click", snapshotHistory);
  document.getElementById("copySpecBtn").addEventListener("click", copySpec);
  document.getElementById("exportHistoryBtn").addEventListener("click", exportHistory);
  document.getElementById("loadBoundaryBtn").addEventListener("click", loadBoundaryData);
  document.getElementById("importHistoryBtn").addEventListener("click", () => {
    document.getElementById("importFile").click();
  });
  document.getElementById("importFile").addEventListener("change", async (ev) => {
    clearErrors();
    const file = ev.target.files[0];
    if (!file) return;
    try {
      const entries = JSON.parse(await file.text());
      importHistory(entries);
    } catch (e) {
      pushError("importFile", `JSON 解析失败：${e.message}`);
      renderErrors();
    }
    ev.target.value = "";
  });

  // 默认示例配置，便于打开即有内容
  addConfig("zh-CN", "Asia/Shanghai");
  addConfig("en-US", "America/New_York");
  applyInputs();
}

document.addEventListener("DOMContentLoaded", init);
