// Thin client for the Go simulator. All endpoints return deterministic
// payloads so local runs are reproducible end to end.

async function request(path, options = {}) {
  const response = await fetch(path, {
    headers: { 'Content-Type': 'application/json' },
    ...options,
  });
  if (!response.ok) {
    const detail = await response.text();
    throw new Error(`simulator ${response.status}: ${detail}`);
  }
  return response.json();
}

export const api = {
  locales: () => request('/api/locales'),
  samples: () => request('/api/samples'),
  simulateBatch: (payload) =>
    request('/api/simulate/batch', { method: 'POST', body: JSON.stringify(payload) }),
};
