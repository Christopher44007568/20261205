// Thin REST client for the Go backend. All endpoints use no-store so test
// simulations (timeout / missing / jitter) are always re-evaluated.

export class ApiClient {
  constructor(base = '') {
    this.base = base;
  }

  async #request(path, options = {}) {
    const response = await fetch(this.base + path, {
      headers: { 'Content-Type': 'application/json', ...(options.headers || {}) },
      ...options,
    });
    const text = await response.text();
    const payload = text ? JSON.parse(text) : null;
    if (!response.ok) {
      const error = new Error(payload?.error?.message || `HTTP ${response.status}`);
      error.status = response.status;
      error.code = payload?.error?.code;
      error.meta = payload?.error;
      throw error;
    }
    return payload;
  }

  listResources(includeDeleted = false) {
    return this.#request(`/api/resources?includeDeleted=${includeDeleted ? 1 : 0}`);
  }

  createResource(resource) {
    return this.#request('/api/resources', { method: 'POST', body: JSON.stringify(resource) });
  }

  deleteResource(id) {
    return this.#request(`/api/resources/${encodeURIComponent(id)}`, { method: 'DELETE' });
  }

  listMeasurements(resourceId = '') {
    const qs = resourceId ? `?resourceId=${encodeURIComponent(resourceId)}` : '';
    return this.#request(`/api/measurements${qs}`);
  }

  // Upsert: backend keys on resource/strategy/region so repeated detection
  // replaces rather than stacks timings.
  putMeasurement(measurement) {
    return this.#request('/api/measurements', {
      method: 'POST',
      body: JSON.stringify(measurement),
    });
  }

  confirm(id) {
    return this.#request(`/api/measurements/${encodeURIComponent(id)}/confirm`, { method: 'PUT' });
  }

  postStep(step) {
    return this.#request('/api/steps', { method: 'POST', body: JSON.stringify(step) });
  }

  listSteps(runId = '') {
    const qs = runId ? `?runId=${encodeURIComponent(runId)}` : '';
    return this.#request(`/api/steps${qs}`);
  }

  // Exercise the Go timeout-retry test endpoint with an idempotency token.
  async timeoutRetry({ token, sim = '', timeoutMs = 1500 }) {
    const params = new URLSearchParams({ token, timeoutMs: String(timeoutMs) });
    if (sim) params.set('sim', sim);
    return this.#request(`/api/test/timeout-retry?${params}`);
  }
}
