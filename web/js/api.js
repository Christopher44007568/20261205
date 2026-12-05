export class ApiError extends Error {
  constructor(message, code, status) {
    super(message);
    this.name = "ApiError";
    this.code = code;
    this.status = status;
  }
}

async function request(path, options = {}) {
  const response = await fetch(path, {
    cache: "no-store",
    headers: { Accept: "application/json", ...(options.headers || {}) },
    ...options,
  });
  let payload;
  try {
    payload = await response.json();
  } catch {
    throw new ApiError("服务返回了无法解析的响应", "invalid_response", response.status);
  }
  if (!response.ok || payload?.ok !== true) {
    throw new ApiError(
      payload?.error?.message || "请求失败",
      payload?.error?.code || "request_failed",
      response.status,
    );
  }
  return payload;
}

export async function createInstance(sampleId) {
  const query = sampleId ? `?sample_id=${encodeURIComponent(sampleId)}` : "";
  return request(`/api/instances${query}`);
}

export async function updateSample(sampleId, html, expectedRevision) {
  return request(`/api/samples/${encodeURIComponent(sampleId)}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      html,
      expected_revision: expectedRevision,
    }),
  });
}
