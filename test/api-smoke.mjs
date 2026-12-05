#!/usr/bin/env node
// End-to-end API contract smoke for the user-language preference inheritor.
// Runs against a live Go server: BASE_URL=http://127.0.0.1:18016 node test/api-smoke.mjs
import assert from "node:assert/strict";

const BASE = process.env.BASE_URL || "http://127.0.0.1:18016";
let passed = 0;
function check(name, fn) {
  try {
    const out = fn();
    if (out instanceof Promise) {
      throw new Error("use await checkAsync");
    }
    passed += 1;
    console.log(`  ✓ ${name}`);
  } catch (err) {
    console.error(`  ✗ ${name}\n    ${err.stack || err.message}`);
    process.exitCode = 1;
  }
}
async function checkAsync(name, fn) {
  try {
    await fn();
    passed += 1;
    console.log(`  ✓ ${name}`);
  } catch (err) {
    console.error(`  ✗ ${name}\n    ${err.stack || err.message}`);
    process.exitCode = 1;
  }
}

async function call(path, options = {}) {
  const res = await fetch(BASE + path, {
    headers: { "Content-Type": "application/json" },
    ...options,
    body: options.body ? JSON.stringify(options.body) : undefined,
  });
  let envelope = null;
  try { envelope = await res.json(); } catch { /* non-json */ }
  return { status: res.status, envelope, data: envelope?.data ?? null, error: envelope?.error ?? null };
}
const get = (path) => call(path);
const post = (path, body) => call(path, { method: "POST", body });

console.log(`API smoke against ${BASE}`);

await checkAsync("health reports contract and version", async () => {
  const r = await get("/api/health");
  assert.equal(r.status, 200);
  assert.equal(r.data.contract, "user-language-preference-inheritance");
  assert.ok(r.data.store_version >= 1);
});

await checkAsync("sample endpoint lists six switchable scenarios with contract fields", async () => {
  const r = await get("/api/v1/inherit/sample");
  assert.equal(r.status, 200);
  assert.equal(r.data.contract, "user-language-preference-inheritance");
  const names = r.data.scenarios.map((s) => s.name);
  for (const expected of ["all-agree", "variant-conflict", "invalid-code", "expired-setting", "migration-partial", "mixed"]) {
    assert.ok(names.includes(expected), `missing scenario ${expected}`);
  }
  assert.ok(r.data.fields["conflicts[]"]);
  assert.deepEqual(r.data.source_ids, ["anonymous_session", "device_region", "account"]);
});

await checkAsync("all-agree merges to zh-CN with no conflicts", async () => {
  const r = await get("/api/v1/inherit/sample?scenario=all-agree");
  assert.equal(r.status, 200);
  const d = r.data;
  assert.equal(d.sources.length, 3);
  assert.ok(d.sources.every((s) => s.included && s.valid && s.status === "active"));
  assert.equal(d.conflicts.length, 0);
  assert.equal(d.final.code, "zh-CN");
  assert.equal(d.final.can_write_back, true);
  assert.equal(d.final.basis, "account");
  assert.equal(d.legacy_guard.overrides_new_value, false);
});

await checkAsync("variant-conflict exposes two field conflicts with source options", async () => {
  const r = await get("/api/v1/inherit/sample?scenario=variant-conflict");
  const d = r.data;
  assert.equal(d.conflicts.length, 2);
  const locale = d.conflicts.find((c) => c.field === "locale");
  assert.equal(locale.kind, "regional_variant_conflict");
  assert.equal(locale.status, "pending");
  assert.deepEqual(locale.options.map((o) => o.value).sort(), ["zh-CN", "zh-HK", "zh-TW"]);
  assert.deepEqual(locale.options.map((o) => o.source).sort(), ["account", "anonymous_session", "device_region"]);
  assert.equal(d.final.can_write_back, false);
  assert.equal(d.final.pending_conflicts, 2);
  assert.equal(d.final.code, "");
});

await checkAsync("sample POST applies item-by-item resolutions and reaches zh-TW", async () => {
  const r = await post("/api/v1/inherit/sample?scenario=variant-conflict", {
    scenario: "variant-conflict",
    resolutions: {
      "cf-locale-zh": { item_key: "cf-locale-zh", field: "locale", value: "zh-TW", source: "anonymous_session" },
      "cf-fallback-en": { item_key: "cf-fallback-en", field: "fallback", value: "en-GB", source: "anonymous_session" },
    },
  });
  assert.equal(r.status, 200, JSON.stringify(r.error));
  const d = r.data;
  assert.equal(d.conflicts.every((c) => c.status === "resolved"), true);
  assert.equal(d.final.code, "zh-TW");
  assert.equal(d.final.basis, "user_confirmation");
  assert.equal(d.final.can_write_back, true);
  assert.equal(d.final.resolved_fields.fallback, "en-GB");
});

await checkAsync("invalid-code item is flagged and excluded; merge still yields zh-CN", async () => {
  const r = await get("/api/v1/inherit/sample?scenario=invalid-code");
  const d = r.data;
  const device = d.sources.find((s) => s.source === "device_region");
  assert.equal(device.valid, false);
  assert.equal(device.status, "invalid");
  assert.equal(device.included, false);
  assert.ok(d.issues.some((i) => i.kind === "invalid_code" && i.raw_value === "xx-YY"));
  assert.ok(d.issues.some((i) => i.kind === "invalid_code" && i.record_id === "leg-inv-1"));
  assert.equal(d.final.code, "zh-CN");
});

await checkAsync("expired settings are excluded from the final language", async () => {
  const r = await get("/api/v1/inherit/sample?scenario=expired-setting");
  const d = r.data;
  const session = d.sources.find((s) => s.source === "anonymous_session");
  assert.equal(session.status, "expired");
  assert.equal(session.included, false);
  assert.ok(d.issues.some((i) => i.kind === "expired" && i.source === "anonymous_session"));
  assert.ok(d.issues.some((i) => i.kind === "expired" && i.record_id === "leg-exp-1"));
  assert.equal(d.final.code, "zh-CN");
});

await checkAsync("migration-partial simulates atomic rollback with two failed items", async () => {
  const r = await get("/api/v1/inherit/sample?scenario=migration-partial");
  const m = r.data.migration;
  assert.ok(m, "migration result expected");
  assert.equal(m.simulated, true);
  assert.equal(m.status, "partial_failed");
  assert.equal(m.committed, false);
  assert.equal(m.rolled_back, true);
  assert.equal(m.failed_count, 2);
  assert.deepEqual(m.failed_items.map((i) => i.id).sort(), ["leg-mix-2", "leg-mix-4"]);
  const plan = r.data.migration_plan.items;
  assert.ok(plan.some((i) => i.id === "leg-mix-3" && i.status === "invalid"));
  assert.ok(plan.some((i) => i.id === "leg-mix-5" && i.status === "expired"));
});

await checkAsync("unknown scenario and legacy alias endpoint behave", async () => {
  const bad = await get("/api/v1/inherit/sample?scenario=nope");
  assert.equal(bad.status, 400);
  assert.equal(bad.error.code, "unknown_scenario");
  const alias = await get("/api/v1/test/language-inheritance?scenario=all-agree");
  assert.equal(alias.status, 200);
  assert.equal(alias.data.final.code, "zh-CN");
});

await checkAsync("local i18n bundles are served for all shipped languages", async () => {
  for (const lang of ["zh-CN", "zh-TW", "en-US", "en-GB", "ja-JP"]) {
    const r = await get(`/api/v1/i18n/bundle?lang=${lang}`);
    assert.equal(r.status, 200, `${lang} bundle`);
    assert.ok(r.data.strings["app.title"], `${lang} app.title`);
  }
  const bad = await get("/api/v1/i18n/bundle?lang=zz-ZZ");
  assert.equal(bad.status, 400);
});

console.log("\n-- stateful workbench flow --");

await checkAsync("reset restores baseline with two pending conflict fields", async () => {
  const r = await post("/api/v1/inherit/reset", {});
  assert.equal(r.status, 200);
  assert.equal(r.data.store_version, 1);
  assert.equal(r.data.conflicts.length, 2);
  assert.equal(r.data.final.can_write_back, false);
});

let task1;
await checkAsync("POST /inherit/run creates a task bound to current version", async () => {
  const r = await post("/api/v1/inherit/run", {});
  assert.equal(r.status, 200, JSON.stringify(r.error));
  task1 = r.data.task;
  assert.ok(task1?.task_id?.startsWith("task-"));
  assert.equal(task1.version, 1);
  assert.equal(task1.kind, "inheritance");
  assert.equal(r.data.task.task_id, task1.task_id);
});

await checkAsync("item-by-item resolution: locale then fallback unlocks write-back", async () => {
  const r1 = await post("/api/v1/inherit/resolve", {
    item_key: "cf-locale-zh", value: "zh-TW", source: "anonymous_session", confirmed_by: "smoke",
  });
  assert.equal(r1.status, 200, JSON.stringify(r1.error));
  assert.equal(r1.data.conflicts.find((c) => c.id === "cf-locale-zh").status, "resolved");
  assert.equal(r1.data.final.can_write_back, false, "fallback still pending");

  const r2 = await post("/api/v1/inherit/resolve", {
    item_key: "cf-fallback-en", value: "en-GB", source: "anonymous_session", confirmed_by: "smoke",
  });
  assert.equal(r2.status, 200, JSON.stringify(r2.error));
  assert.equal(r2.data.final.can_write_back, true);
  assert.equal(r2.data.final.code, "zh-TW");

  const bad = await post("/api/v1/inherit/resolve", { item_key: "cf-locale-zh", value: "not-a-code" });
  assert.equal(bad.status, 400);
  assert.equal(bad.error.code, "invalid_resolution");
});

let writeback;
await checkAsync("write-back persists confirmed preference and bumps store version", async () => {
  const r = await post("/api/v1/preferences/writeback", { task_id: task1.task_id, confirmed_by: "smoke" });
  assert.equal(r.status, 200, JSON.stringify(r.error));
  writeback = r.data;
  assert.equal(writeback.preference.language, "zh-TW");
  assert.equal(writeback.writeback.from_version, 1);
  assert.equal(writeback.writeback.to_version, 2);
  assert.equal(writeback.report.store_version, 2);
  assert.equal(writeback.report.current_preference.language, "zh-TW");
});

await checkAsync("reusing the old task after write-back is rejected as stale binding", async () => {
  const r = await post("/api/v1/preferences/writeback", { task_id: task1.task_id });
  assert.equal(r.status, 409);
  assert.equal(r.error.code, "stale_task_binding");
  assert.equal(r.error.details.current_version, 2);
  assert.equal(r.error.details.task_version, 1);
});

let retryReport;
await checkAsync("retry after write-back binds a NEW task at the CURRENT version", async () => {
  const r = await post("/api/v1/inherit/retry", { task_id: task1.task_id });
  assert.equal(r.status, 200, JSON.stringify(r.error));
  retryReport = r.data;
  assert.ok(retryReport.task.task_id !== task1.task_id, "new task id required");
  assert.equal(retryReport.task.version, 2);
  assert.equal(retryReport.task.kind, "inheritance_retry");
  assert.equal(retryReport.retry_binding.rebound, true);
  assert.equal(retryReport.retry_binding.previous_task_id, task1.task_id);
  assert.equal(retryReport.retry_binding.previous_version, 1);
  assert.equal(retryReport.retry_binding.current_version, 2);
  assert.equal(retryReport.store_version, 2);
  // The confirmed decisions survive the retry and the new task carries them.
  assert.equal(retryReport.final.code, "zh-TW");
  assert.equal(retryReport.final.can_write_back, true);
});

await checkAsync("retry without task id still binds a current-version new task", async () => {
  const r = await post("/api/v1/inherit/retry", {});
  assert.equal(r.status, 200);
  assert.equal(r.data.task.version, 2);
  assert.ok(r.data.task.task_id.startsWith("task-"));
  assert.equal(r.data.retry_binding.rebound, true);
});

console.log("\n-- migration failure / retry / history --");

await checkAsync("reset before migration drill restores untouched legacy batch", async () => {
  const r = await post("/api/v1/inherit/reset", {});
  assert.equal(r.status, 200);
  assert.equal(r.data.store_version, 1);
  assert.equal(r.data.migration_plan.items.length, 5);
  assert.ok(r.data.migration_plan.items.every((i) => i.status !== "archived"));
});

let failedMigrationTask;
await checkAsync("injected partial migration returns 422 and rolls back atomically", async () => {
  const r = await post("/api/v1/migration/run", { inject_failures: ["leg-mix-2", "leg-mix-4"] });
  assert.equal(r.status, 422);
  assert.equal(r.error.code, "partial_failure");
  assert.equal(r.error.retryable, true);
  const m = r.data.migration;
  assert.equal(m.committed, false);
  assert.equal(m.rolled_back, true);
  assert.equal(m.failed_count, 2);
  failedMigrationTask = m.task_id;
  assert.ok(failedMigrationTask);
});

await checkAsync("after partial failure the current preference and version remain", async () => {
  const r = await get("/api/v1/inherit/state");
  assert.equal(r.status, 200);
  assert.equal(r.data.store_version, 1);
  assert.equal(r.data.current_preference.language, "zh-CN");
  assert.equal((r.data.migration_history || []).length, 0);
  // Legacy records are still pending (not archived, not migrated).
  assert.ok(r.data.migration_plan.items.every((i) => i.status !== "archived"));
});

await checkAsync("migration retry binds a new task and commits successfully", async () => {
  const r = await post("/api/v1/migration/retry", { task_id: failedMigrationTask });
  assert.equal(r.status, 200, JSON.stringify(r.error));
  const d = r.data;
  assert.equal(d.migration.committed, true);
  assert.equal(d.migration.status, "succeeded");
  assert.equal(d.store_version, 2);
  assert.notEqual(d.migration.task_id, failedMigrationTask, "retry uses a new task");
  assert.equal(d.task.kind, "migration_retry");
  assert.equal(d.task.version, 1, "retry task was created against pre-commit version");
});

await checkAsync("after success old settings only exist in history and stop overriding", async () => {
  const r = await get("/api/v1/inherit/state");
  const d = r.data;
  assert.equal(d.migration_history.length, 1);
  const archived = d.migration_history[0].archived_settings;
  assert.equal(archived.length, 5);
  assert.ok(archived.every((l) => l.status === "archived"));
  assert.equal(d.legacy_guard.status, "archived_to_history");
  assert.equal(d.legacy_guard.overrides_new_value, false);
  // The live merge still sees exactly the three provenance sources.
  assert.deepEqual(d.sources.map((s) => s.source).sort(), ["account", "anonymous_session", "device_region"]);
  assert.equal(d.current_preference.language, "zh-CN");
});

await checkAsync("tasks endpoint lists version-bound task records", async () => {
  const r = await get("/api/v1/tasks");
  assert.equal(r.status, 200);
  assert.ok(r.data.tasks.length >= 2);
  assert.ok(r.data.tasks.some((t) => t.kind === "migration_retry"));
  assert.ok(r.data.tasks.some((t) => t.kind === "migration"));
});

await checkAsync("embedded web UI and static assets are served", async () => {
  const index = await fetch(BASE + "/");
  assert.equal(index.status, 200);
  const html = await index.text();
  assert.ok(html.includes("用户语言偏好继承器"));
  const js = await fetch(BASE + "/js/main.js");
  assert.equal(js.status, 200);
  const css = await fetch(BASE + "/styles.css");
  assert.equal(css.status, 200);
});

await checkAsync("reset at the end restores pristine demo baseline", async () => {
  const r = await post("/api/v1/inherit/reset", {});
  assert.equal(r.status, 200);
  assert.equal(r.data.store_version, 1);
  assert.equal((r.data.migration_history || []).length, 0);
});

console.log(`\n${passed} check groups completed; exitCode=${process.exitCode || 0}`);
if (process.exitCode) process.exit(process.exitCode);
console.log("API SMOKE PASSED");
