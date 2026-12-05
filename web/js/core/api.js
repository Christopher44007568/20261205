// Thin client for the Go request handlers. Responses always carry the fixed
// envelope { status, code, message, policy, themes, issues }.

async function request(path, options = {}) {
  let response;
  try {
    response = await fetch(path, {
      headers: { 'Content-Type': 'application/json' },
      ...options,
    });
  } catch (err) {
    throw new Error(`local editor unreachable (${path}): ${err.message}`);
  }
  let body;
  try {
    body = await response.json();
  } catch {
    throw new Error(`malformed JSON response from ${path}`);
  }
  if (!response.ok || body.status !== 'ok') {
    const error = new Error(body.message || `request failed with ${response.status}`);
    error.status = body.code || response.status;
    error.issues = body.issues || [];
    error.policy = body.policy || null;
    throw error;
  }
  return body;
}

export const api = {
  health: () => request('/api/health'),
  getPolicy: () => request('/api/policy'),
  putPolicy: (policy) => request('/api/policy', { method: 'PUT', body: JSON.stringify(policy) }),
  importPolicy: (text) =>
    request('/api/policy/import', { method: 'POST', body: text }),
  resetPolicy: () => request('/api/policy/reset', { method: 'POST' }),
  themes: () => request('/api/themes'),
};
