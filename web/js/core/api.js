// 后端交互：取样例、历史、校验、确认选择。

async function request(path, options = {}) {
  const res = await fetch(path, {
    headers: { 'Content-Type': 'application/json' },
    ...options,
  });
  let body = null;
  try {
    body = await res.json();
  } catch {
    body = {};
  }
  return { ok: res.ok, status: res.status, body };
}

// 取样例：明确区分 成功 / 无记录(not_found) / 接口失败(upstream_failure)。
export async function fetchSample(bizId) {
  const { ok, status, body } = await request(`/api/samples?bizId=${encodeURIComponent(bizId)}`);
  if (ok) return { kind: 'ok', sample: body.sample };
  if (status === 404 && body.error === 'not_found') {
    return { kind: 'empty', message: body.message };
  }
  if (status === 502 && body.error === 'upstream_failure') {
    return { kind: 'failure', message: body.message };
  }
  return { kind: 'failure', message: body.message || `请求失败 (${status})` };
}

export async function fetchHistory(bizId) {
  const { ok, body } = await request(`/api/samples/history?bizId=${encodeURIComponent(bizId)}`);
  return ok ? body.history : [];
}

export async function validateQuery(query) {
  return request('/api/queries/validate', {
    method: 'POST',
    body: JSON.stringify({ query }),
  });
}

export async function confirmSelection(payload) {
  const { ok, status, body } = await request('/api/selections', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  if (ok) return { ok: true, selection: body.selection };
  return { ok: false, status, error: body.error, message: body.message };
}

export async function releaseSelection(bizId, componentId) {
  return request(`/api/selections/${encodeURIComponent(bizId)}/${encodeURIComponent(componentId)}`, {
    method: 'DELETE',
  });
}

export async function listSelections(bizId) {
  const { ok, body } = await request(`/api/selections?bizId=${encodeURIComponent(bizId)}`);
  return ok ? (body.selections ?? []) : [];
}
