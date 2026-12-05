import test from "node:test";
import assert from "node:assert/strict";
import { renderPreviewText, renderPreviewLines, affectedLineIndices, labelFor } from "./preview.js";

const format = {
  locale: "en",
  preview: [
    { keys: ["name"], sep: " " },
    { keys: ["city", "state", "postal"], sep: " " },
    { keys: ["country"], sep: " " },
  ],
};

test("renderPreviewLines joins values per regional line", () => {
  const lines = renderPreviewLines(format, {
    name: "Jane", city: "SF", state: "CA", postal: "94105", country: "US",
  });
  assert.deepEqual(lines, ["Jane", "SF CA 94105", "US"]);
});

test("empty values drop lines instead of leaving separators", () => {
  const text = renderPreviewText(format, { name: "Jane" });
  assert.equal(text, "Jane");
});

test("affectedLineIndices only flags lines containing changed keys", () => {
  assert.deepEqual(affectedLineIndices(format, ["postal"]), [1]);
  assert.deepEqual(affectedLineIndices(format, ["name", "country"]), [0, 2]);
});

test("labelFor falls back to English then key", () => {
  const field = { key: "x", labels: { en: "English", ar: "عربي" } };
  assert.equal(labelFor(field, "ar"), "عربي");
  assert.equal(labelFor(field, "zh"), "English");
});
