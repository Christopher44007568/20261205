// Small escaping / formatting helpers for safe DOM rendering.

export function esc(value) {
  if (value === null || value === undefined) return "";
  return String(value)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

export function fmtTime(value) {
  if (!value) return "—";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return String(value);
  const pad = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function statusBadge(status) {
  const map = {
    active: ["badge-ok", "有效"],
    valid: ["badge-ok", "有效"],
    resolved: ["badge-ok", "已确认"],
    committed: ["badge-ok", "已提交"],
    migrated: ["badge-ok", "已迁移"],
    archived: ["badge-muted", "已归档"],
    pending: ["badge-warn", "待确认"],
    open: ["badge-warn", "待处理"],
    invalid: ["badge-bad", "无效代码"],
    invalid_code: ["badge-bad", "无效代码"],
    expired: ["badge-warn", "已过期"],
    failed: ["badge-bad", "失败"],
    partial_failed: ["badge-bad", "部分失败"],
    rolled_back: ["badge-bad", "已回滚"],
    superseded: ["badge-muted", "已被取代"],
    completed: ["badge-ok", "完成"],
    running: ["badge-info", "进行中"],
    ready: ["badge-info", "可迁移"],
  };
  const [cls, label] = map[status] || ["badge-muted", status || "—"];
  return `<span class="badge ${cls}">${esc(label)}</span>`;
}

export function kindLabel(kind) {
  if (kind === "regional_variant_conflict") return "地区变体冲突";
  if (kind === "language_mismatch_conflict") return "语言不一致";
  if (kind === "invalid_code") return "无效代码";
  if (kind === "expired") return "过期设置";
  if (kind === "migration_failure") return "迁移失败";
  return kind || "";
}
