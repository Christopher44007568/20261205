import { esc, fmtTime, statusBadge, kindLabel } from "./format.js";
import { t } from "./i18n.js";

function el(id) { return document.getElementById(id); }

export function renderBinding(report, note) {
  const host = el("binding-card");
  if (!host) return;
  const task = report?.task;
  const binding = report?.retry_binding;
  const version = report?.store_version ?? "—";
  let msg = note || "";
  let reboundClass = "";
  if (binding?.rebound) {
    msg = binding.message || t("msg.retryBound");
    reboundClass = "rebound";
  } else if (task) {
    msg = `当前归并任务 ${task.task_id} 绑定存储版本 v${task.version}；后台写回会递增版本，重试将绑定当前版本的新任务。`;
  } else {
    msg = "尚未建立归并任务：点击“重新归并（新建任务）”创建绑定当前版本的任务。";
  }
  host.innerHTML = `
    <div class="binding-grid">
      <div class="binding-item">存储版本 <b>v${esc(version)}</b></div>
      <div class="binding-item">当前任务 <b>${task ? esc(task.task_id) : "—"}</b></div>
      <div class="binding-item">任务绑定版本 <b>${task ? "v" + esc(task.version) : "—"}</b></div>
      ${binding?.previous_task_id ? `<div class="binding-item">重试自 <b>${esc(binding.previous_task_id)}</b>（v${esc(binding.previous_version)}）</div>` : ""}
      <div class="binding-msg ${reboundClass}">${esc(msg)}</div>
    </div>`;
}

export function renderSources(report) {
  const host = el("sources-grid");
  if (!host) return;
  const sources = report?.sources || [];
  if (!sources.length) {
    host.innerHTML = `<div class="empty">暂无来源数据</div>`;
    return;
  }
  host.innerHTML = sources.map((s) => {
    const excluded = !s.included;
    return `
    <article class="source-card ${excluded ? "is-excluded" : ""}" data-source="${esc(s.source)}">
      <div class="source-top">
        <span class="source-name"><span class="source-dot"></span>${esc(s.source_label)}</span>
        ${statusBadge(s.status)}
      </div>
      <div class="code-line"><span class="k">原始</span><span class="v">${esc(s.raw_code)}</span></div>
      <div class="code-line"><span class="k">规范化</span><span class="v">${esc(s.normalized_code || "—")}</span>${s.alias_used ? `<span class="badge badge-info">别名归一</span>` : ""}</div>
      <div class="source-meta">
        <span>记录：<span class="mono">${esc(s.record_id)}</span></span>
        <span>更新：${esc(fmtTime(s.updated_at))}${s.expires_at ? ` · 到期 ${esc(fmtTime(s.expires_at))}` : ""}</span>
        ${s.display_name ? `<span>${esc(s.display_name)}</span>` : ""}
        ${s.exclusion_reason ? `<span style="color:var(--bad)">${esc(s.exclusion_reason)}</span>` : ""}
      </div>
    </article>`;
  }).join("");
}

export function renderConflicts(report) {
  const host = el("conflicts-list");
  const countPill = el("conflict-count");
  const conflicts = report?.conflicts || [];
  const pending = conflicts.filter((c) => c.status === "pending").length;
  if (countPill) countPill.textContent = conflicts.length ? `${pending}/${conflicts.length} 待确认` : "无冲突";
  if (!host) return;
  if (!conflicts.length) {
    host.innerHTML = `<div class="empty">${t("status.resolved")}：三个来源没有需要逐项确认的冲突字段。</div>`;
    return;
  }
  host.innerHTML = conflicts.map((cf) => {
    const resolved = cf.status === "resolved";
    return `
    <article class="conflict-card ${resolved ? "resolved" : ""}" data-conflict="${esc(cf.item_key)}">
      <div class="conflict-head">
        <span class="conflict-field">${esc(cf.field_label)} <span class="mono" style="color:var(--ink-soft);font-weight:400">${esc(cf.field)}</span></span>
        <span class="kind-tag ${esc(cf.kind)}">${esc(kindLabel(cf.kind))}</span>
        ${statusBadge(cf.status)}
      </div>
      <p class="issue-msg" style="margin:0 0 8px">${esc(cf.message)}</p>
      <div class="options" role="group" aria-label="${esc(cf.field_label)}选项">
        ${cf.options.map((opt) => {
          const selected = cf.resolution?.value === opt.value;
          return `
          <button type="button" class="option ${selected ? "selected" : ""}"
            data-action="resolve" data-item="${esc(cf.item_key)}" data-value="${esc(opt.value)}" data-source="${esc(opt.source)}">
            <span class="opt-code">${esc(opt.value)}${opt.recommended ? ` <span class="rec">推荐·${esc(opt.source_label)}</span>` : ""}</span>
            <span class="opt-label">${esc(opt.label)}</span>
            <span class="opt-src">来源：${esc(opt.source_label)} · 原始 ${esc(opt.raw_code)}</span>
          </button>`;
        }).join("")}
      </div>
      <div class="resolve-row">
        ${resolved && cf.resolution
          ? `<span class="resolution-note">✓ 已逐项确认：${esc(cf.resolution.value)}（${esc(cf.resolution.source ? sourceLabelOf(cf, cf.resolution.source) : "用户")}）于 ${esc(fmtTime(cf.resolution.confirmed_at))}</span>`
          : `<span class="issue-msg">点击任一候选即完成该字段的逐项确认（可改选）。</span>`}
      </div>
    </article>`;
  }).join("");
}

function sourceLabelOf(cf, source) {
  const opt = cf.options.find((o) => o.source === source);
  return opt?.source_label || source;
}

export function renderIssues(report) {
  const host = el("issues-list");
  const pill = el("issue-count");
  const issues = report?.issues || [];
  if (pill) pill.textContent = issues.length ? `${issues.length} 项` : "无";
  if (!host) return;
  if (!issues.length) {
    host.innerHTML = `<div class="empty">没有无效代码、过期设置或迁移失败项。</div>`;
    return;
  }
  host.innerHTML = issues.map((issue) => `
    <div class="issue-card">
      <div class="issue-icon ${esc(issue.kind)}">${issue.kind === "invalid_code" ? "!" : issue.kind === "expired" ? "⏱" : "×"}</div>
      <div class="issue-body">
        <div class="issue-title">
          <span>${esc(kindLabel(issue.kind))}</span>
          <span class="mono" style="font-weight:400;color:var(--ink-soft)">${esc(issue.field)}</span>
          ${issue.source_label ? `<span class="badge badge-muted">${esc(issue.source_label)}</span>` : ""}
          ${statusBadge(issue.status)}
        </div>
        <div class="issue-msg">${esc(issue.message)}</div>
        ${issue.suggestion ? `<div class="issue-msg">建议修正为：<span class="mono">${esc(issue.suggestion)}</span>（该项已排除，不参与最终语言）</div>` : ""}
      </div>
    </div>`).join("");
}

export function renderFinal(report) {
  const host = el("final-panel");
  if (!host) return;
  const fin = report?.final;
  if (!fin) { host.innerHTML = ""; return; }
  if (fin.can_write_back && fin.code) {
    host.innerHTML = `
    <div class="final-box ready">
      <div class="final-code" dir="${esc(fin.direction)}">${esc(fin.display_name || fin.code)}</div>
      <div class="final-meta">
        约定代码 <span class="mono">${esc(fin.code)}</span> · 方向 ${esc(fin.direction)} · 取值依据：${esc(fin.basis_label || fin.basis)}
        <br>已确认字段：${Object.entries(fin.resolved_fields || {}).map(([k, v]) => `${esc(k)}=<span class="mono">${esc(v)}</span>`).join("，")}
      </div>
    </div>`;
  } else {
    host.innerHTML = `
    <div class="final-box blocked">
      <div class="final-code" style="font-size:18px">⏳ 等待 ${fin.pending_conflicts} 个冲突字段逐项确认</div>
      <div class="final-meta">所有冲突字段确认后，才能写回后台；过期与无效项不会进入最终语言。</div>
    </div>`;
  }
  const btn = el("writeback-btn");
  if (btn) btn.disabled = !fin.can_write_back;
}

export function renderMigration(report) {
  const host = el("migration-panel");
  if (!host) return;
  const plan = report?.migration_plan;
  const result = report?.migration;
  const items = plan?.items || [];
  const rows = items.map((it) => `
    <tr>
      <td class="mono">${esc(it.id)}</td>
      <td class="mono">${esc(it.raw_code)}</td>
      <td class="mono">${esc(it.normalized || "—")}</td>
      <td>${statusBadge(it.status)}</td>
      <td>${esc(it.reason || (it.status === "ready" ? "可迁移" : ""))}</td>
    </tr>`).join("");
  let banner = "";
  if (result) {
    const cls = result.committed ? "ok" : "fail";
    banner = `<div class="result-banner ${cls}">
      ${result.committed ? "✓" : "✕"} ${esc(result.message)}
      <div style="font-weight:400;margin-top:4px">
        任务 <span class="mono">${esc(result.task_id || "—")}</span> ·
        总数 ${result.total} · 迁移 ${result.migrated_count} · 无效 ${result.invalid_count} ·
        过期 ${result.expired_count} · 失败 ${result.failed_count} ·
        committed=${String(result.committed)} · rolled_back=${String(result.rolled_back)}
      </div>
    </div>`;
  }
  host.innerHTML = `
    <table class="migration-table">
      <thead><tr><th>旧设置 ID</th><th>原始代码</th><th>规范化</th><th>分类</th><th>说明</th></tr></thead>
      <tbody>${rows || `<tr><td colspan="5" class="empty">暂无旧设置</td></tr>`}</tbody>
    </table>
    ${banner}`;
  const retryBtn = el("migrate-retry-btn");
  if (retryBtn) {
    const failedTask = result && !result.committed ? result.task_id : "";
    retryBtn.disabled = !failedTask;
    retryBtn.dataset.taskId = failedTask || "";
  }
}

export function renderTasks(report, extraTasks = []) {
  const host = el("tasks-panel");
  if (!host) return;
  const tasks = [...(report?.tasks || []), ...extraTasks].slice(-8).reverse();
  const history = report?.migration_history || [];
  const writebacks = report?.writebacks || [];
  if (!tasks.length && !history.length && !writebacks.length) {
    host.innerHTML = `<div class="empty">暂无任务记录</div>`;
    return;
  }
  host.innerHTML = `
    ${tasks.map((task) => `
    <div class="task-row">
      <div><span class="task-id">${esc(task.task_id)}</span> ${statusBadge(task.status)}</div>
      <div class="task-meta">${esc(task.kind)} · 绑定版本 v${esc(task.version)}${task.retry_of ? ` · 重试自 <span class="mono">${esc(task.retry_of)}</span>` : ""} · ${esc(fmtTime(task.created_at))}</div>
      ${task.message ? `<div class="task-meta">${esc(task.message)}</div>` : ""}
    </div>`).join("")}
    ${writebacks.slice(-3).reverse().map((wb) => `
    <div class="task-row">
      <div><span class="task-id">${esc(wb.id)}</span> ${statusBadge("committed")}</div>
      <div class="task-meta">写回 ${esc(wb.language)} · v${esc(wb.from_version)}→v${esc(wb.to_version)} · 任务 <span class="mono">${esc(wb.task_id || "—")}</span> · ${esc(fmtTime(wb.at))}</div>
    </div>`).join("")}
    ${history.slice(-3).reverse().map((h) => `
    <div class="task-row">
      <div><span class="task-id">${esc(h.id)}</span> <span class="badge badge-muted">历史归档</span></div>
      <div class="task-meta">迁移 ${h.count} 条旧设置 → ${esc(h.new_language)} · v${esc(h.from_version)}→v${esc(h.to_version)} · ${esc(fmtTime(h.at))}</div>
    </div>`).join("")}`;
}

export function renderScenarioList(scenarios, active) {
  const host = el("scenario-list");
  if (!host) return;
  host.innerHTML = (scenarios || []).map((sc) => `
    <button type="button" class="scenario-card ${sc.name === active ? "active" : ""}" data-action="scenario" data-scenario="${esc(sc.name)}">
      <h3><span>${esc(sc.title)}</span><span class="mono" style="font-size:11px;color:var(--ink-soft)">${esc(sc.name)}</span></h3>
      <p>${esc(sc.description)}</p>
      <div class="scenario-tags">${(sc.highlights || []).map((h) => `<span class="scenario-tag">${esc(h)}</span>`).join("")}</div>
    </button>`).join("");
}

export function renderScenarioReport(report) {
  const host = el("scenario-report");
  if (!host) return;
  if (!report) { host.innerHTML = ""; return; }
  const summary = {
    contract: report.contract,
    contract_rev: report.contract_rev,
    scenario: report.scenario,
    title: report.scenario_title,
    store_version: report.store_version,
    sources: (report.sources || []).map((s) => ({
      source: s.source, raw: s.raw_code, normalized: s.normalized_code || null,
      valid: s.valid, status: s.status, included: s.included,
    })),
    conflicts: (report.conflicts || []).map((c) => ({
      id: c.id, field: c.field, kind: c.kind, status: c.status,
      options: c.options.map((o) => ({ value: o.value, source: o.source })),
      resolution: c.resolution ? { value: c.resolution.value, source: c.resolution.source } : null,
    })),
    issues: (report.issues || []).map((i) => ({ id: i.id, kind: i.kind, field: i.field, raw_value: i.raw_value, status: i.status })),
    final: report.final,
    migration: report.migration ? {
      status: report.migration.status, committed: report.migration.committed, rolled_back: report.migration.rolled_back,
      total: report.migration.total, failed_count: report.migration.failed_count,
      failed_items: (report.migration.failed_items || []).map((i) => ({ id: i.id, reason: i.reason })),
    } : null,
    legacy_guard: report.legacy_guard,
  };
  host.innerHTML = `<pre class="contract">${esc(JSON.stringify(summary, null, 2))}</pre>`;
}

export function renderResources(languages, bundleFiles, activeLang) {
  const host = el("resources-panel");
  if (!host) return;
  const files = new Set(bundleFiles || []);
  const list = (languages || []).filter((l) => l.resource_available || files.has(l.code));
  host.innerHTML = list.map((l) => `
    <div class="resource-row">
      <div>
        <div style="font-weight:700">${esc(l.native_name)}</div>
        <div class="task-meta mono">${esc(l.code)} · ${esc(l.direction)} · 本地资源 ${files.has(l.code) ? "已加载" : "注册表"}</div>
      </div>
      <button class="btn btn-sm ${l.code === activeLang ? "btn-primary" : ""}" data-action="ui-lang" data-lang="${esc(l.code)}">${l.code === activeLang ? "使用中" : "切换"}</button>
    </div>`).join("") || `<div class="empty">未发现本地资源包</div>`;
}

export function renderHealth(health) {
  const badge = el("health-badge");
  if (!badge || !health) return;
  badge.className = "badge badge-ok";
  badge.textContent = `服务正常 · v${health.version} · 存储 v${health.store_version}`;
}

export function showToast(message, isError = false) {
  const toast = el("toast");
  if (!toast) return;
  toast.textContent = message;
  toast.className = "toast" + (isError ? " error" : "");
  toast.hidden = false;
  clearTimeout(showToast._timer);
  showToast._timer = setTimeout(() => { toast.hidden = true; }, 3600);
}
