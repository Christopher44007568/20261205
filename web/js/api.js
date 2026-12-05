// Thin fetch client for the Go inheritance API. All responses use the
// unified envelope { service, version, apiVersion, data, error }.

export class ApiError extends Error {
  constructor(errorPayload, status, envelope) {
    super(errorPayload?.message || `HTTP ${status}`);
    this.name = "ApiError";
    this.code = errorPayload?.code || `http_${status}`;
    this.status = status;
    this.retryable = Boolean(errorPayload?.retryable);
    this.details = errorPayload?.details || {};
    this.envelope = envelope || null;
    this.data = envelope?.data || null;
  }
}

async function request(path, options = {}) {
  const init = { headers: {}, ...options };
  if (init.body && typeof init.body !== "string") {
    init.body = JSON.stringify(init.body);
  }
  if (init.body) {
    init.headers["Content-Type"] = "application/json";
  }
  let res;
  try {
    res = await fetch(path, init);
  } catch (cause) {
    throw new ApiError({ code: "network_error", message: "无法连接本地 Go 服务：" + cause.message, retryable: true }, 0, null);
  }
  let envelope = null;
  try {
    envelope = await res.json();
  } catch {
    envelope = null;
  }
  if (!res.ok || envelope?.error) {
    throw new ApiError(envelope?.error || { code: `http_${res.status}`, message: `请求失败（HTTP ${res.status}）` }, res.status, envelope);
  }
  return envelope.data;
}

export const api = {
  health: () => request("/api/health"),
  state: () => request("/api/v1/inherit/state"),
  run: (body = {}) => request("/api/v1/inherit/run", { method: "POST", body }),
  retry: (body) => request("/api/v1/inherit/retry", { method: "POST", body }),
  resolve: (body) => request("/api/v1/inherit/resolve", { method: "POST", body }),
  reset: () => request("/api/v1/inherit/reset", { method: "POST" }),
  scenarios: () => request("/api/v1/inherit/scenarios"),
  sample: (scenario, options = {}) => {
    const query = new URLSearchParams({ scenario });
    if (options.simulateMigration) query.set("simulate_migration", "true");
    if (options.injectFailures?.length) query.set("inject_failures", options.injectFailures.join(","));
    return request(`/api/v1/inherit/sample?${query.toString()}`);
  },
  samplePost: (body) => request("/api/v1/inherit/sample", { method: "POST", body }),
  writeback: (body) => request("/api/v1/preferences/writeback", { method: "POST", body }),
  migrationPlan: () => request("/api/v1/migration/plan"),
  migrationRun: (injectFailures = []) =>
    request("/api/v1/migration/run", { method: "POST", body: { inject_failures: injectFailures } }),
  migrationRetry: (taskId) =>
    request("/api/v1/migration/retry", { method: "POST", body: { task_id: taskId || "" } }),
  tasks: () => request("/api/v1/tasks"),
  i18nLanguages: () => request("/api/v1/i18n/languages"),
  i18nBundle: (lang) => request(`/api/v1/i18n/bundle?lang=${encodeURIComponent(lang)}`),
};
