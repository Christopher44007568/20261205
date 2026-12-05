// Thin HTTP client. Every request carries a unique id so concurrent calls keep
// their outputs isolated even when the network reorders responses.
let counter = 0;

function nextRequestId() {
  counter += 1;
  return `web-${Date.now().toString(36)}-${counter}`;
}

async function send(method, path, body) {
  const requestId = nextRequestId();
  const response = await fetch(path, {
    method,
    headers: {
      "Content-Type": "application/json",
      "X-Request-ID": requestId,
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const payload = await response.json();
  if (!response.ok || payload.ok === false) {
    const error = new Error(payload.error || `HTTP ${response.status}`);
    error.payload = payload;
    throw error;
  }
  return { requestId, ...payload };
}

export const api = {
  docs: () => send("GET", "/api/docs"),
  createSession: (id, leftDocId, rightDocId) =>
    send("POST", "/api/sessions", { id, leftDocId, rightDocId }),
  session: (id) => send("GET", `/api/sessions/${id}`),
  traces: (id) => send("GET", `/api/sessions/${id}/traces`),
  strategy: (id, strategy) =>
    send("PUT", `/api/sessions/${id}/strategy`, { strategy }),
  object: (id, side, docId) =>
    send("PUT", `/api/sessions/${id}/object`, { side, docId }),
  pause: (id, paused) =>
    send("PUT", `/api/sessions/${id}/pause`, { paused }),
  collapse: (id, side, blockId, collapsed) =>
    send("PUT", `/api/sessions/${id}/collapse`, { side, blockId, collapsed }),
  mapOffset: (id, side, offset) =>
    send("POST", `/api/sessions/${id}/map-offset`, { side, offset }),
  jump: (id, side, blockId) =>
    send("POST", `/api/sessions/${id}/jump`, { side, blockId }),
  footnote: (id, side, blockId) =>
    send("POST", `/api/sessions/${id}/footnote`, { side, blockId }),
  search: (id, requestId, side, query, delayMs = 400) =>
    send("POST", `/api/sessions/${id}/search`, { requestId, side, query, delayMs }),
  searchStatus: (id, requestId) =>
    send("GET", `/api/sessions/${id}/search?requestId=${encodeURIComponent(requestId)}`),
};
