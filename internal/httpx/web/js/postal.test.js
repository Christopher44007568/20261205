import test from "node:test";
import assert from "node:assert/strict";
import { checkPostal, validateRequired } from "./postal.js";

const us = {
  code: "US",
  postal: { key: "postal", pattern: "^\\d{5}(-\\d{4})?$", maxLength: 10, required: true },
  fields: [
    { key: "name", required: true },
    { key: "postal", required: true },
  ],
};

const sa = {
  code: "SA",
  postal: { key: "postal", pattern: "^\\d{5}$", maxLength: 5, required: false },
  fields: [{ key: "name", required: true }],
};

test("US ZIP accepts 5 and ZIP+4", () => {
  assert.equal(checkPostal(us, "94105").valid, true);
  assert.equal(checkPostal(us, "94105-1234").valid, true);
});

test("US ZIP rejects foreign formats", () => {
  assert.equal(checkPostal(us, "100020").valid, false);
  assert.equal(checkPostal(us, "abcde").valid, false);
});

test("required postal fails empty; optional passes empty", () => {
  assert.equal(checkPostal(us, "").valid, false);
  assert.equal(checkPostal(sa, "").valid, true);
  assert.equal(checkPostal(sa, "12643").valid, true);
});

test("validateRequired reports missing fields without defaulting", () => {
  const result = validateRequired(us, { postal: "94105" });
  assert.equal(result.valid, false);
  assert.ok(result.errors.some((e) => e.key === "name"));
});

test("complete draft validates", () => {
  const result = validateRequired(us, { name: "Jane", postal: "94105" });
  assert.equal(result.valid, true);
});
