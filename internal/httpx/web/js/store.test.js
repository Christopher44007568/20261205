import test from "node:test";
import assert from "node:assert/strict";
import { createStore } from "./store.js";

const format = { code: "US", locale: "en", fields: [] };

test("confirmed addresses are appended and never overwritten", () => {
  const store = createStore(format);
  store.saveAddress({ region: "US", values: { name: "First" } });
  store.saveAddress({ region: "CN", values: { name: "Second" } });
  assert.equal(store.state.saved.length, 2);
  assert.equal(store.state.saved[0].values.name, "First");
  assert.ok(Object.isFrozen(store.state.saved[0]), "saved entry is frozen");

  // Later draft edits never touch history.
  store.setField("name", "Draft edit");
  assert.equal(store.state.saved[0].values.name, "First");
});

test("setField tracks changed keys for incremental recomputation", () => {
  const store = createStore(format);
  store.setField("city", "SF");
  assert.deepEqual(store.state.lastChangedKeys, ["city"]);
  store.setNotice("hello");
  assert.equal(store.state.lastChangedKeys, null);
});

test("subscribers receive state updates", () => {
  const store = createStore(format);
  let seen = 0;
  const unsubscribe = store.subscribe(() => seen++);
  store.setField("name", "Jane");
  unsubscribe();
  store.setField("name", "John");
  assert.equal(seen, 1);
});
