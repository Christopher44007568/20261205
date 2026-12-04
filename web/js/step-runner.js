// StepRunner executes a detection pipeline while guaranteeing:
//  - every step is traceable as success or failure,
//  - a failed step can be retried but never executed twice for one run,
//  - timed-out steps raise a timeout diagnostic instead of hanging.

import { DIAGNOSTIC } from './diagnostics.js';

export class StepTimeoutError extends Error {
  constructor(stepKey, timeoutMs) {
    super(`step ${stepKey} timed out after ${timeoutMs}ms`);
    this.name = 'StepTimeoutError';
    this.stepKey = stepKey;
    this.timeoutMs = timeoutMs;
  }
}

export class StepRunner {
  constructor({ runId, resourceId, sink, now = () => Date.now(), fetchImpl = fetch } = {}) {
    if (!runId || !resourceId) {
      throw new Error('runId and resourceId are required');
    }
    this.runId = runId;
    this.resourceId = resourceId;
    this.sink = sink;
    this.now = now;
    this.fetchImpl = fetchImpl;
    this.executed = new Map(); // stepKey -> recorded result
    this.attempts = new Map();
    this.history = []; // every recorded step, failure and success alike
  }

  // run executes stepKey unless it already succeeded for this run. A failed
  // step may be retried; the successful retry reuses the same stepKey so the
  // run keeps one failure record and one success record without duplication.
  async run(stepKey, fn, { timeoutMs = 5000, retries = 0 } = {}) {
    const prior = this.executed.get(stepKey);
    if (prior && prior.status === 'success') {
      return { ...prior, deduplicated: true };
    }
    const attempt = (this.attempts.get(stepKey) || 0) + 1;
    this.attempts.set(stepKey, attempt);
    const startedAt = this.now();

    try {
      const output = await this.#withTimeout(stepKey, fn, timeoutMs);
      const record = this.#buildRecord(stepKey, 'success', attempt, startedAt, { output });
      this.executed.set(stepKey, record);
      await this.#persist(record);
      return record;
    } catch (error) {
      const errorCode = error instanceof StepTimeoutError ? DIAGNOSTIC.TIMEOUT
        : (error.code || DIAGNOSTIC.MISSING_FONT);
      const record = this.#buildRecord(stepKey, 'failure', attempt, startedAt, { error, errorCode });
      this.executed.set(stepKey, record);
      await this.#persist(record);

      if (retries > 0) {
        return this.run(stepKey, fn, { timeoutMs, retries: retries - 1 });
      }
      throw error;
    }
  }

  #buildRecord(stepKey, status, attempt, startedAt, detail) {
    const endedAt = this.now();
    const base = {
      runId: this.runId,
      resourceId: this.resourceId,
      stepKey,
      status,
      attempt,
      durationMs: Math.max(0, endedAt - startedAt),
      startedAt: new Date(startedAt).toISOString(),
      endedAt: new Date(endedAt).toISOString(),
    };
    if (status === 'success') {
      return { ...base, output: detail.output };
    }
    return {
      ...base,
      errorCode: detail.errorCode,
      message: detail.error.message,
    };
  }

  async #persist(record) {
    this.history.push(record);
    if (!this.sink) return;
    try {
      const { output, ...wire } = record;
      await this.sink(wire);
    } catch (error) {
      // Local trace remains authoritative; surface sink failures on stderr.
      console.error('step sink failed:', error);
    }
  }

  #withTimeout(stepKey, fn, timeoutMs) {
    return new Promise((resolve, reject) => {
      let settled = false;
      const timer = setTimeout(() => {
        if (settled) return;
        settled = true;
        reject(new StepTimeoutError(stepKey, timeoutMs));
      }, timeoutMs);

      Promise.resolve()
        .then(fn)
        .then((value) => {
          if (settled) return;
          settled = true;
          clearTimeout(timer);
          resolve(value);
        })
        .catch((error) => {
          if (settled) return;
          settled = true;
          clearTimeout(timer);
          reject(error);
        });
    });
  }

  // trace returns the in-memory portion of the audit trail; the authoritative
  // copy lives server-side via the sink callback.
  trace() {
    return this.history.map(({ output, ...rest }) => rest);
  }
}
