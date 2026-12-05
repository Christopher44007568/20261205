import test from "node:test";
import assert from "node:assert/strict";
import {
  SimulatorClient, createSourceLedger, removeSource, restoreSource,
  sourcePresent, SOURCE_SIMULATOR, mergeSample,
} from "./sim-client.js";

test("ledger blocks samples after source removal and recovers on restore", () => {
  const ledger = createSourceLedger();
  assert.equal(sourcePresent(ledger, SOURCE_SIMULATOR), true);
  removeSource(ledger, SOURCE_SIMULATOR);
  assert.equal(sourcePresent(ledger, SOURCE_SIMULATOR), false);
  assert.equal(ledger.missing.has(SOURCE_SIMULATOR), true);
  restoreSource(ledger, SOURCE_SIMULATOR);
  assert.equal(sourcePresent(ledger, SOURCE_SIMULATOR), true);
  assert.equal(ledger.missing.has(SOURCE_SIMULATOR), false);
});

test("missing source returns missing status without fabricating data", async () => {
  const ledger = createSourceLedger();
  removeSource(ledger, SOURCE_SIMULATOR);
  const client = new SimulatorClient();
  const outcome = await client.fetchSample(ledger, "US", "s");
  assert.equal(outcome.status, "missing");
  assert.equal(client.inFlight, false);
});

test("independently canceled request reports canceled", async () => {
  const ledger = createSourceLedger();
  const client = new SimulatorClient();
  globalThis.fetch = (url, init) => new Promise((_resolve, reject) => {
    init.signal.addEventListener("abort", () => {
      const error = new Error("aborted");
      error.name = "AbortError";
      reject(error);
    });
  });
  const promise = client.fetchSample(ledger, "US", "s");
  assert.equal(client.cancel(), true);
  const outcome = await promise;
  assert.equal(outcome.status, "canceled");
  assert.equal(client.cancel(), false);
});

test("mergeSample never overwrites non-empty user input", () => {
  const merged = mergeSample(
    { name: "User Name", city: "" },
    { name: "Sample Name", city: "Sample City", postal: "94105" },
  );
  assert.equal(merged.values.name, "User Name");
  assert.equal(merged.values.city, "Sample City");
  assert.equal(merged.values.postal, "94105");
  assert.deepEqual(merged.skipped, ["name"]);
  assert.deepEqual(merged.applied.sort(), ["city", "postal"]);
});

test("empty sample fields are not fabricated", () => {
  const merged = mergeSample({}, { street2: "" });
  assert.equal(merged.values.street2, undefined);
});
