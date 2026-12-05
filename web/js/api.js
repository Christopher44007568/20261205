export class ApiError extends Error {
  constructor(message, { status = 0, code = 'network_error', envelope = null } = {}) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.envelope = envelope;
  }
}

async function readJSON(response) {
  const text = await response.text();
  if (!text) return null;
  try {
    return JSON.parse(text);
  } catch (error) {
    throw new ApiError(`服务返回了无法解析的 JSON（HTTP ${response.status}）`, {
      status: response.status,
      code: 'invalid_json',
    });
  }
}

export async function fetchManifest() {
  const response = await fetch('/api/v1/manifest', { headers: { Accept: 'application/json' } });
  const envelope = await readJSON(response);
  if (!response.ok || !envelope?.ok) {
    throw new ApiError(envelope?.error?.message || `加载清单失败（HTTP ${response.status}）`, {
      status: response.status,
      code: envelope?.error?.code || 'manifest_load_failed',
      envelope,
    });
  }
  return envelope.data;
}

export async function fetchVersion() {
  const response = await fetch('/api/v1/version', { headers: { Accept: 'application/json' } });
  const envelope = await readJSON(response);
  if (!response.ok || !envelope?.ok) {
    throw new ApiError(envelope?.error?.message || `加载版本信息失败（HTTP ${response.status}）`, {
      status: response.status,
      code: 'version_load_failed',
    });
  }
  return envelope;
}

export async function analyzeFontFallback(body, signal) {
  const response = await fetch('/api/v1/fallback/analyze', {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'application/json',
    },
    body: JSON.stringify(body),
    signal,
  });
  const envelope = await readJSON(response);
  if (!response.ok || !envelope?.ok) {
    throw new ApiError(envelope?.error?.message || `字体回退分析失败（HTTP ${response.status}）`, {
      status: response.status,
      code: envelope?.error?.code || 'analyze_failed',
      envelope,
    });
  }
  return envelope;
}

export async function fetchRunRecord(runId) {
  const response = await fetch(`/api/v1/runs/${encodeURIComponent(runId)}`, {
    headers: { Accept: 'application/json' },
    cache: 'no-store',
  });
  const record = await readJSON(response);
  if (!response.ok) {
    throw new ApiError(record?.error?.message || `回读运行记录失败（HTTP ${response.status}）`, {
      status: response.status,
      code: record?.error?.code || 'run_read_failed',
    });
  }
  return record;
}
