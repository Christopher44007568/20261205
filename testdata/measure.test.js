import test from "node:test";
import assert from "node:assert/strict";
import {
  classifyOverflow,
  elementIntersection,
  measureActionOverlaps,
  validateEvidence,
} from "../web/js/measure.js";

test("clipped horizontal text is classified as a truncation warning", () => {
  const classified = classifyOverflow({
    scrollWidth: 240,
    clientWidth: 180,
    scrollHeight: 30,
    clientHeight: 30,
    overflowX: "hidden",
    overflowY: "visible",
  });
  assert.equal(classified.status, "warning");
  assert.equal(classified.warningAxis, "horizontal");
  assert.match(classified.reason, /clipped-horizontal/);
});

test("a genuinely scrollable region is explained instead of warned", () => {
  const classified = classifyOverflow({
    scrollWidth: 220,
    clientWidth: 220,
    scrollHeight: 680,
    clientHeight: 280,
    overflowX: "visible",
    overflowY: "auto",
  });
  assert.equal(classified.status, "explained");
  assert.equal(classified.noteAxis, "vertical");
  assert.equal(classified.warningAxis, null);
});

test("visible overflow is observed without being called truncation", () => {
  const classified = classifyOverflow({
    scrollWidth: 240,
    clientWidth: 180,
    scrollHeight: 30,
    clientHeight: 30,
    overflowX: "visible",
    overflowY: "visible",
  });
  assert.equal(classified.status, "observed");
  assert.equal(classified.warningAxis, null);
});

test("no overflow produces a clean result", () => {
  const classified = classifyOverflow({
    scrollWidth: 180,
    clientWidth: 180,
    scrollHeight: 30,
    clientHeight: 30,
    overflowX: "hidden",
    overflowY: "auto",
  });
  assert.equal(classified.status, "ok");
});

test("action overlap reports the measured intersection as evidence", () => {
  const actions = [
    {
      element: { contains: () => false },
      label: "A",
      rect: { left: 20, top: 40, right: 180, bottom: 100, width: 160, height: 60 },
    },
    {
      element: { contains: () => false },
      label: "B",
      rect: { left: 140, top: 40, right: 280, bottom: 100, width: 140, height: 60 },
    },
  ];
  assert.deepEqual(elementIntersection(actions[0].rect, actions[1].rect), {
    left: 140, top: 40, right: 180, bottom: 100, width: 40, height: 60, area: 2400,
  });
  const findings = measureActionOverlaps(actions, 2);
  assert.equal(findings.length, 1);
  assert.equal(findings[0].type, "action-overlap");
  assert.equal(findings[0].evidence.overlapArea, 2400);
  assert.ok(findings[0].evidence.measurements.length >= 2);
});

test("every warning without evidence fails the evidence guard", () => {
  assert.deepEqual(validateEvidence({
    findings: [
      { type: "truncation", severity: "warning", evidence: { measurements: ["x"] } },
      { type: "action-overlap", severity: "warning" },
    ],
  }), { valid: false, missing: ["action-overlap"] });
  assert.deepEqual(validateEvidence({
    findings: [
      { type: "truncation", severity: "warning", evidence: { measurements: ["x"] } },
    ],
  }), { valid: true, missing: [] });
});
