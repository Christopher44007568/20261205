// api.js — client for the Go mock API.
//
// Role-check semantics:
//  - Each logical check operation carries an operationId; the server applies
//    it only once. Re-sending the same operationId returns the cached result
//    flagged as duplicate.
//  - Retries submit ONLY the previously failed items (under a fresh
//    operationId); successful items are kept from earlier attempts.
(function (global) {
  "use strict";

  async function fetchEmptySample() {
    const res = await fetch("/api/aria/empty-sample");
    if (!res.ok) throw new Error("empty-sample failed: " + res.status);
    return res.json();
  }

  async function postRoleCheck(operationId, attempt, items) {
    const res = await fetch("/api/aria/role-check", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ operationId, attempt, items }),
    });
    if (!res.ok) throw new Error("role-check failed: " + res.status);
    return res.json();
  }

  let opCounter = 0;
  function newOperationId() {
    opCounter += 1;
    return "op-" + Date.now().toString(36) + "-" + opCounter;
  }

  class RoleCheckSession {
    constructor(items) {
      this.items = items; // [{id, role, attributes}]
      this.attempt = 0;
      this.results = new Map(); // item id -> ItemResult
      this.lastOperationId = null;
      this.lastDuplicate = false;
    }

    get failedItems() {
      return this.items.filter((it) => {
        const r = this.results.get(it.id);
        return r && r.status === "failed";
      });
    }

    get pendingItems() {
      return this.items.filter((it) => !this.results.has(it.id));
    }

    // Run pending items (first pass) or, when retrying, only failed items.
    async run() {
      const isRetry = this.attempt > 0;
      const batch = isRetry ? this.failedItems : this.pendingItems;
      if (!batch.length) return this.summary();
      this.attempt += 1;
      this.lastOperationId = newOperationId();
      const resp = await postRoleCheck(this.lastOperationId, this.attempt, batch);
      this.lastDuplicate = !!resp.duplicate;
      for (const r of resp.results) this.results.set(r.id, r);
      return this.summary();
    }

    // Re-issue the last operation verbatim to demonstrate idempotency: the
    // server must answer with the cached result and duplicate=true, and the
    // local result table must not change.
    async resendLastOperation() {
      if (!this.lastOperationId) return null;
      const batch = this.attempt > 1 ? this.failedItems : this.items;
      const resp = await postRoleCheck(this.lastOperationId, this.attempt, batch);
      this.lastDuplicate = !!resp.duplicate;
      return resp;
    }

    summary() {
      const results = this.items.map((it) =>
        this.results.get(it.id) || { id: it.id, role: it.role, status: "pending" });
      return {
        attempt: this.attempt,
        duplicate: this.lastDuplicate,
        results,
        ok: results.filter((r) => r.status === "ok").length,
        failed: results.filter((r) => r.status === "failed").length,
        pending: results.filter((r) => r.status === "pending").length,
      };
    }
  }

  // Compare a page-produced scan result against the empty sample shape.
  function compareWithEmptySample(scanJson, sample) {
    const diffs = [];
    const scanKeys = Object.keys(scanJson.stats || {}).sort();
    const sampleKeys = Object.keys(sample.stats || {}).sort();
    if (JSON.stringify(scanKeys) !== JSON.stringify(sampleKeys)) {
      diffs.push(`stats keys differ: page=[${scanKeys}] sample=[${sampleKeys}]`);
    }
    if (!Array.isArray(scanJson.diagnostics)) {
      diffs.push("diagnostics is not an array");
    }
    if (scanJson.version !== sample.version) {
      diffs.push(`version differs: page=${scanJson.version} sample=${sample.version}`);
    }
    return { matches: diffs.length === 0, diffs };
  }

  global.InspectorAPI = {
    fetchEmptySample, postRoleCheck, RoleCheckSession, compareWithEmptySample,
  };
})(typeof window !== "undefined" ? window : globalThis);
