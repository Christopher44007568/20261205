import { api, ApiError } from "./api.js";
import * as R from "./render.js";
import { loadUiLanguage, applyI18n, t } from "./i18n.js";

export const app = {
  report: null,
  scenarios: [],
  activeScenario: "mixed",
  sample: null,
  uiLang: "zh-CN",
  lastFailedMigrationTask: "",
};

function renderAll(report) {
  app.report = report;
  R.renderBinding(report);
  R.renderSources(report);
  R.renderConflicts(report);
  R.renderIssues(report);
  R.renderFinal(report);
  R.renderMigration(report);
  R.renderTasks(report);
}

async function safe(fn, button) {
  if (button) {
    button.classList.add("loading");
    button.disabled = true;
  }
  try {
    return await fn();
  } catch (err) {
    if (err instanceof ApiError) {
      R.showToast(err.message || t("common.error"), true);
    } else {
      R.showToast(String(err?.message || err), true);
    }
    throw err;
  } finally {
    if (button) button.classList.remove("loading");
  }
}

export async function boot() {
  try {
    const health = await api.health();
    R.renderHealth(health);
  } catch {
    const badge = document.getElementById("health-badge");
    if (badge) {
      badge.className = "badge badge-bad";
      badge.textContent = "Go 服务未连接";
    }
  }
  const scenarioData = await api.scenarios();
  app.scenarios = scenarioData.scenarios || [];
  R.renderScenarioList(app.scenarios, app.activeScenario);

  await loadUiLanguage(app.uiLang);
  applyI18n();

  const langs = await api.i18nLanguages();
  R.renderResources(langs.languages || [], langs.bundle_files || [], app.uiLang);

  await establishTask();
  await loadScenario(app.activeScenario);
}

// Establish the first version-bound task for the workbench.
export async function establishTask(button) {
  return safe(async () => {
    const report = await api.run({});
    renderAll(report);
    return report;
  }, button);
}

export async function refreshState(button) {
  return safe(async () => {
    const report = await api.state();
    // A plain state read carries no task; keep the existing binding on screen.
    if (app.report?.task) report.task = app.report.task;
    renderAll(report);
    return report;
  }, button);
}

export async function resolveItem(button) {
  const itemKey = button.dataset.item;
  const value = button.dataset.value;
  const source = button.dataset.source || "";
  return safe(async () => {
    const report = await api.resolve({ item_key: itemKey, value, source, confirmed_by: "web-ui" });
    if (app.report?.task) report.task = app.report.task;
    renderAll(report);
    R.showToast(`✓ ${itemKey} → ${value}`);
    return report;
  }, button);
}

export async function writeback(button) {
  return safe(async () => {
    const taskId = app.report?.task?.task_id || "";
    const result = await api.writeback({ task_id: taskId, confirmed_by: "web-ui" });
    app.lastWriteback = result;
    renderAll(result.report);
    const host = document.getElementById("writeback-result");
    if (host) {
      host.innerHTML = `<div class="result-banner ok">✓ ${t("msg.writebackOk")}：<span class="mono">${result.preference.language}</span> · v${result.writeback.from_version} → v${result.writeback.to_version} · 账户文件 data/accounts.json 已更新</div>`;
    }
    R.showToast(t("msg.writebackOk"));
    return result;
  }, button);
}

export async function retryInheritance(button) {
  return safe(async () => {
    const taskId = app.report?.task?.task_id || "";
    const report = await api.retry({ task_id: taskId });
    renderAll(report);
    const binding = report.retry_binding;
    if (binding?.rebound) {
      R.showToast(`${t("msg.retryBound")}：${binding.new_task_id} @ v${binding.current_version}`);
    }
    return report;
  }, button);
}

export async function runMigration(inject, button) {
  return safe(async () => {
    let report;
    try {
      report = await api.migrationRun(inject);
      app.lastFailedMigrationTask = "";
      renderAll(report);
      R.showToast(t("msg.migrationOk"));
    } catch (err) {
      if (err instanceof ApiError && err.code === "partial_failure" && err.data) {
        report = err.data;
        app.lastFailedMigrationTask = report.migration?.task_id || err.details.task_id || "";
        renderAll(report);
        R.showToast(t("msg.migrationPartial"), true);
      } else {
        throw err;
      }
    }
    return report;
  }, button);
}

export async function retryMigration(button) {
  const taskId = button?.dataset?.taskId || app.lastFailedMigrationTask || "";
  return safe(async () => {
    let report;
    try {
      report = await api.migrationRetry(taskId);
      app.lastFailedMigrationTask = "";
      renderAll(report);
      R.showToast(t("msg.migrationOk"));
    } catch (err) {
      if (err instanceof ApiError && err.code === "partial_failure" && err.data) {
        report = err.data;
        app.lastFailedMigrationTask = report.migration?.task_id || "";
        renderAll(report);
        R.showToast(t("msg.migrationPartial"), true);
      } else {
        throw err;
      }
    }
    return report;
  }, button);
}

export async function resetDemo(button) {
  return safe(async () => {
    const report = await api.reset();
    app.lastFailedMigrationTask = "";
    const writebackHost = document.getElementById("writeback-result");
    if (writebackHost) writebackHost.innerHTML = "";
    renderAll(report);
    await establishTask();
    await loadScenario(app.activeScenario);
    R.showToast("已恢复本地演示基线");
  }, button);
}

export async function loadScenario(name) {
  app.activeScenario = name;
  R.renderScenarioList(app.scenarios, name);
  try {
    const report = await api.sample(name);
    app.sample = report;
    R.renderScenarioReport(report);
  } catch (err) {
    R.renderScenarioReport(null);
    R.showToast(err.message || "场景加载失败", true);
  }
}

export async function switchUiLang(lang) {
  app.uiLang = lang;
  await loadUiLanguage(lang);
  applyI18n();
  const langSelect = document.getElementById("ui-lang");
  if (langSelect && Array.from(langSelect.options).some((o) => o.value === lang)) {
    langSelect.value = lang;
  }
  try {
    const langs = await api.i18nLanguages();
    R.renderResources(langs.languages || [], langs.bundle_files || [], lang);
  } catch {
    /* resource panel keeps previous render */
  }
}

export async function handleAction(action, button) {
  switch (action) {
    case "refresh": return refreshState(button);
    case "run": return establishTask(button);
    case "resolve": return resolveItem(button);
    case "writeback": return writeback(button);
    case "retry": return retryInheritance(button);
    case "migrate": return runMigration([], button);
    case "migrate-inject": return runMigration(["leg-mix-2", "leg-mix-4"], button);
    case "migrate-retry": return retryMigration(button);
    case "reset": return resetDemo(button);
    case "scenario": return loadScenario(button.dataset.scenario);
    case "ui-lang": return switchUiLang(button.dataset.lang);
    default: return undefined;
  }
}
