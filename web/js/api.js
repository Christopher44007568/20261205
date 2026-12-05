// Thin JSON client for the Go local service. Every request carries a unique
// id so the server-side audit trail can be cross-checked against UI actions.
export class Api {
  constructor(base = "") {
    this.base = base;
    this.seq = 0;
  }

  async request(method, path, body) {
    this.seq += 1;
    const requestId = `ui-${Date.now()}-${this.seq}`;
    const opts = {
      method,
      headers: {
        "Content-Type": "application/json",
        "X-Request-Id": requestId,
      },
    };
    if (body !== undefined) {
      opts.body = JSON.stringify(body);
    }
    const resp = await fetch(this.base + path, opts);
    const text = await resp.text();
    const data = text ? JSON.parse(text) : {};
    if (!resp.ok) {
      const err = new Error(data.error || `HTTP ${resp.status}`);
      err.status = resp.status;
      err.requestId = requestId;
      throw err;
    }
    return { data, requestId };
  }

  state() {
    return this.request("GET", "/api/state");
  }
  audit() {
    return this.request("GET", "/api/audit");
  }
  filter(filter) {
    return this.request("POST", "/api/filter", { filter });
  }
  navigate(key) {
    return this.request("POST", "/api/navigate", { key });
  }
  expand(id) {
    return this.request("POST", "/api/expand", { id });
  }
  toggle(id) {
    return this.request("POST", "/api/toggle", { id });
  }
  batch(batchId, ids, target) {
    return this.request("POST", "/api/batch", { batchId, ids, target });
  }
  undoBatch(batchId) {
    return this.request("POST", "/api/batch/undo", { batchId });
  }
  addNode(node) {
    return this.request("POST", "/api/nodes", node);
  }
  updateNode(id, patch) {
    return this.request("PUT", `/api/nodes/${encodeURIComponent(id)}`, patch);
  }
  deleteNode(id) {
    return this.request("DELETE", `/api/nodes/${encodeURIComponent(id)}`);
  }
  stage(changes) {
    return this.request("POST", "/api/stage", { changes });
  }
  discardStage() {
    return this.request("DELETE", "/api/stage");
  }
  commitStage() {
    return this.request("POST", "/api/stage/commit");
  }
}
