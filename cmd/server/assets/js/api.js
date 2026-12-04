// Thin JSON client. All endpoints are same-origin; no external services.

async function request(path, options = {}) {
  const res = await fetch(path, {
    headers: { 'Content-Type': 'application/json' },
    ...options,
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(body.error || `HTTP ${res.status}`);
    err.status = res.status;
    err.body = body;
    throw err;
  }
  return body;
}

export const api = {
  getMessages(version) {
    const qs = version ? `?version=${encodeURIComponent(version)}` : '';
    return request(`/api/messages${qs}`);
  },
  commit(baseVersion, defaultLocale, messages) {
    return request('/api/messages', {
      method: 'POST',
      body: JSON.stringify({ baseVersion, defaultLocale, messages }),
    });
  },
};
