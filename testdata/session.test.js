import test from "node:test";
import assert from "node:assert/strict";
import { WorkbenchSession } from "../web/js/session.js";

function sample(revision = 1, hash = "hash-a") {
  return { id: "account-card", revision, content_hash: hash };
}

function result(locale, overrides = {}) {
  return {
    locale,
    sampleId: "account-card",
    sampleRevision: 1,
    sampleHash: "hash-a",
    viewport: { width: 320, height: 640, fontScale: 2 },
    summary: { warnings: 0 },
    ...overrides,
  };
}

test("close then reopen creates an independent run identity", () => {
  let sequence = 0;
  const session = new WorkbenchSession({
    idFactory: (prefix) => `${prefix}-${++sequence}`,
  });
  const first = session.open();
  session.selectSample(sample());
  session.putResult("de", result("de"));
  assert.equal(session.results.size, 1);
  session.close();
  assert.equal(session.results.size, 0);
  const second = session.open();
  assert.notEqual(first, second);
  assert.notEqual(session.runId, first);
});

test("switching a sample clears every prior measurement", () => {
  const session = new WorkbenchSession({ idFactory: () => "run-test" });
  session.open();
  session.selectSample(sample());
  session.putResults([
    ["en", result("en")],
    ["de", result("de")],
  ]);
  session.selectSample(sample(2, "hash-b"));
  assert.equal(session.results.size, 0);
  assert.equal(session.lastInvalidation.reason, "sample-switched");
  assert.equal(session.lastInvalidation.cleared, 2);
});

test("retesting one locale preserves all other locale results", () => {
  const session = new WorkbenchSession({ idFactory: () => "run-test" });
  session.open();
  session.selectSample(sample());
  const en = session.putResult("en", result("en", { marker: "old-en" }));
  const de = session.putResult("de", result("de", { marker: "old-de" }));
  const nextDE = session.putResult("de", result("de", { marker: "new-de" }));
  assert.equal(session.results.get("en"), en);
  assert.equal(session.results.get("de"), nextDE);
  assert.notEqual(nextDE, de);
  assert.equal(session.results.size, 2);
});

test("editing sample content and changing viewport invalidate evidence", () => {
  const session = new WorkbenchSession({ idFactory: () => "run-test" });
  session.open();
  session.selectSample(sample());
  session.putResult("ja", result("ja"));
  assert.equal(session.isEvidenceCurrent(session.results.get("ja")), true);

  session.markSampleEdited(sample(2, "hash-b"));
  assert.equal(session.results.size, 0);
  assert.equal(session.lastInvalidation.reason, "sample-edited");

  session.selectSample(sample(2, "hash-b"));
  session.putResult("ja", result("ja", {
    sampleRevision: 2,
    sampleHash: "hash-b",
  }));
  session.configureViewport({ fontScale: 1.5 });
  assert.equal(session.results.size, 0);
  assert.equal(session.lastInvalidation.reason, "viewport-changed");
});

test("evidence is current only when sample, revision, hash and viewport match", () => {
  const session = new WorkbenchSession({ idFactory: () => "run-test" });
  session.open();
  session.selectSample(sample());
  const current = session.putResult("ru", result("ru"));
  assert.equal(session.isEvidenceCurrent(current), true);
  current.sampleHash = "hash-b";
  assert.equal(session.isEvidenceCurrent(current), false);
});

test("closed session rejects measurement writes", () => {
  const session = new WorkbenchSession({ idFactory: () => "run-test" });
  assert.throws(
    () => session.putResult("en", result("en")),
    /尚未打开/,
  );
});
