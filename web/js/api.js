// Thin fetch wrapper. Every response (including failures) is returned as a
// structured object so the UI can reconcile with the backend field codes.

async function request(method, path, ownerId, body) {
  const options = {
    method,
    headers: {
      'Content-Type': 'application/json',
      'X-User-Id': ownerId,
    },
  };
  if (body !== undefined) options.body = JSON.stringify(body);

  const response = await fetch(path, options);
  const payload = await response.json().catch(() => ({}));
  return { ok: response.ok, status: response.status, payload };
}

export const api = {
  query(ownerId, range) {
    return request('POST', '/api/daterange/query', ownerId, range);
  },
  validate(ownerId, range) {
    return request('POST', '/api/daterange/validate', ownerId, range);
  },
  history(ownerId) {
    return request('GET', '/api/daterange/history', ownerId);
  },
  saveDraft(ownerId, draft) {
    return request('POST', '/api/daterange/drafts', ownerId, draft);
  },
  importLegacy(ownerId, operation) {
    return request('POST', '/api/daterange/import', ownerId, operation);
  },
};
