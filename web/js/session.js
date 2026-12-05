let fallbackIdentity = 0;

export function newIdentity(prefix = "run") {
  const cryptoApi = globalThis.crypto;
  if (cryptoApi && typeof cryptoApi.randomUUID === "function") {
    return `${prefix}-${cryptoApi.randomUUID()}`;
  }
  fallbackIdentity += 1;
  return `${prefix}-${Date.now()}-${fallbackIdentity}`;
}

export class WorkbenchSession {
  constructor({ idFactory = newIdentity } = {}) {
    this.idFactory = idFactory;
    this.state = "closed";
    this.runId = null;
    this.openedAt = null;
    this.closedAt = null;
    this.sampleId = null;
    this.sampleRevision = null;
    this.sampleHash = null;
    this.viewport = { width: 320, height: 640, fontScale: 2 };
    this.results = new Map();
    this.lastInvalidation = null;
    this.listeners = new Set();
  }

  open() {
    if (this.state === "open") {
      return this.runId;
    }
    this.state = "open";
    this.runId = this.idFactory("run");
    this.openedAt = new Date().toISOString();
    this.closedAt = null;
    this.results.clear();
    this.lastInvalidation = null;
    this.notify();
    return this.runId;
  }

  close() {
    if (this.state === "closed") {
      return null;
    }
    const closedRun = this.runId;
    this.state = "closed";
    this.closedAt = new Date().toISOString();
    this.runId = null;
    this.results.clear();
    this.notify();
    return closedRun;
  }

  subscribe(listener) {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }

  selectSample(sample) {
    const changed = this.sampleId !== sample.id ||
      this.sampleRevision !== sample.revision ||
      this.sampleHash !== sample.content_hash;
    if (!changed) return false;
    const cleared = this.results.size;
    this.sampleId = sample.id;
    this.sampleRevision = sample.revision;
    this.sampleHash = sample.content_hash;
    this.results.clear();
    this.lastInvalidation = { reason: "sample-switched", cleared };
    this.notify();
    return true;
  }

  configureViewport(next) {
    const normalized = {
      width: Number(next.width) || this.viewport.width,
      height: Number(next.height) || this.viewport.height,
      fontScale: Number(next.fontScale) || this.viewport.fontScale,
    };
    const previous = this.viewport;
    if (previous.width === normalized.width &&
        previous.height === normalized.height &&
        previous.fontScale === normalized.fontScale) {
      return false;
    }
    const cleared = this.results.size;
    this.viewport = normalized;
    this.results.clear();
    this.lastInvalidation = { reason: "viewport-changed", cleared };
    this.notify();
    return true;
  }

  markSampleEdited(sample) {
    const cleared = this.results.size;
    this.sampleRevision = sample.revision;
    this.sampleHash = sample.content_hash;
    this.results.clear();
    this.lastInvalidation = { reason: "sample-edited", cleared };
    this.notify();
    return cleared;
  }

  invalidate(reason) {
    const cleared = this.results.size;
    this.results.clear();
    this.lastInvalidation = { reason, cleared };
    this.notify();
    return cleared;
  }

  putResult(locale, result) {
    this.assertOpen();
    this.results.set(locale, {
      ...result,
      runId: this.runId,
      sampleRevision: result.sampleRevision ?? this.sampleRevision,
      sampleHash: result.sampleHash ?? this.sampleHash,
    });
    this.notify();
    return this.results.get(locale);
  }

  putResults(entries) {
    this.assertOpen();
    for (const [locale, result] of entries) {
      this.results.set(locale, {
        ...result,
        runId: this.runId,
        sampleRevision: result.sampleRevision ?? this.sampleRevision,
        sampleHash: result.sampleHash ?? this.sampleHash,
      });
    }
    this.notify();
    return this.snapshot();
  }

  resultFor(locale) {
    return this.results.get(locale) || null;
  }

  snapshot() {
    return {
      state: this.state,
      runId: this.runId,
      openedAt: this.openedAt,
      sampleId: this.sampleId,
      sampleRevision: this.sampleRevision,
      sampleHash: this.sampleHash,
      viewport: { ...this.viewport },
      results: new Map(this.results),
      lastInvalidation: this.lastInvalidation,
    };
  }

  isEvidenceCurrent(result) {
    if (!result || this.state !== "open") return false;
    const viewportMatches =
      result.viewport?.width === this.viewport.width &&
      result.viewport?.height === this.viewport.height &&
      result.viewport?.fontScale === this.viewport.fontScale;
    return viewportMatches &&
      result.sampleId === this.sampleId &&
      result.sampleRevision === this.sampleRevision &&
      result.sampleHash === this.sampleHash;
  }

  assertOpen() {
    if (this.state !== "open" || !this.runId) {
      throw new Error("压力测试模块尚未打开，不能写入测量结果");
    }
  }

  notify() {
    for (const listener of this.listeners) {
      listener(this);
    }
  }
}

export function resultStatusLabel(session, result) {
  if (!result) return "未测量";
  return session.isEvidenceCurrent(result) ? "证据有效" : "证据已过期";
}

export function viewportKey(viewport) {
  return `${viewport.width}x${viewport.height}@${Math.round(viewport.fontScale * 100)}%`;
}
