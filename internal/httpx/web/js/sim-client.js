// Client for the Go data simulator plus the data-source dependency ledger.
//
// Every sample request gets its own AbortController, so requests are
// independently cancelable. Removing the simulator source marks pending
// requests as missing-dependency instead of fabricating local defaults.

export const SOURCE_SIMULATOR = "go-simulator";

export function createSourceLedger() {
  return {
    sources: new Map([[SOURCE_SIMULATOR, { present: true, note: "Go sample simulator" }]]),
    missing: new Map(),
  };
}

export function removeSource(ledger, sourceId) {
  const source = ledger.sources.get(sourceId);
  if (!source) return;
  source.present = false;
  ledger.missing.set(sourceId, {
    since: new Date().toISOString(),
    reason: "source object removed; dependent records wait for restoration",
  });
}

export function restoreSource(ledger, sourceId) {
  const source = ledger.sources.get(sourceId);
  if (!source) return;
  source.present = true;
  ledger.missing.delete(sourceId);
}

export function sourcePresent(ledger, sourceId) {
  return ledger.sources.get(sourceId)?.present === true;
}

export class SimulatorClient {
  constructor(base = "") {
    this.base = base;
    this.active = null;
  }

  get inFlight() {
    return this.active !== null;
  }

  // Returns { status, result? } where status is ok|canceled|missing|error.
  async fetchSample(ledger, regionCode, seed) {
    if (!sourcePresent(ledger, SOURCE_SIMULATOR)) {
      return { status: "missing" };
    }
    const controller = new AbortController();
    this.active = { controller, regionCode, seed };
    try {
      const params = new URLSearchParams({ region: regionCode });
      if (seed) params.set("seed", seed);
      const response = await fetch(`${this.base}/api/sample?${params}`, {
        signal: controller.signal,
      });
      if (response.status === 499) {
        return { status: "canceled", result: await response.json() };
      }
      if (!response.ok) {
        return { status: "error", message: `HTTP ${response.status}` };
      }
      const result = await response.json();
      if (result.cancelled) return { status: "canceled", result };
      return { status: "ok", result };
    } catch (error) {
      if (error.name === "AbortError") return { status: "canceled" };
      return { status: "error", message: error.message };
    } finally {
      this.active = null;
    }
  }

  cancel() {
    if (this.active) {
      this.active.controller.abort();
      this.active = null;
      return true;
    }
    return false;
  }
}

// Merge a sample into the draft without overwriting user input. Fields with
// existing non-empty values are skipped and reported as skipped.
export function mergeSample(values, sampleValues) {
  const next = { ...values };
  const skipped = [];
  const applied = [];
  for (const [key, value] of Object.entries(sampleValues)) {
    const current = (next[key] ?? "").trim();
    if (current !== "") {
      skipped.push(key);
      continue;
    }
    if (value !== "") {
      next[key] = value;
      applied.push(key);
    }
  }
  return { values: next, applied, skipped };
}
