import test from "node:test";
import assert from "node:assert/strict";
import { beginSwitch, confirmSwitch, cancelSwitch, restoreHeldField, discardHeldField, incompatibleKeys } from "./switch.js";

const us = {
  code: "US",
  fields: [{ key: "name" }, { key: "street1" }, { key: "city" }, { key: "state" }, { key: "postal" }],
};
const cn = {
  code: "CN",
  fields: [{ key: "postal" }, { key: "province" }, { key: "city" }, { key: "district" }, { key: "street1" }, { key: "name" }, { key: "mobile" }],
};

function initialState() {
  return {
    regionCode: "US",
    regionFormat: us,
    values: {
      name: "Jane", street1: "1 Market St", city: "SF",
      state: "CA", postal: "94105",
    },
    holding: {},
    pending: null,
  };
}

test("incompatible keys are detected without mutating input", () => {
  assert.deepEqual(incompatibleKeys(us, cn).sort(), ["state"]);
});

test("beginSwitch snapshots original data for exact cancel", () => {
  const state = initialState();
  const pending = beginSwitch(state, cn);
  assert.equal(pending.target.code, "CN");
  assert.deepEqual(pending.snapshot.values, state.values);
  assert.deepEqual(pending.incomingHolding, { state: { value: "CA", originRegion: "US" } });
  // Begin must not mutate the live draft.
  assert.equal(state.regionCode, "US");
  assert.equal(state.values.state, "CA");
});

test("confirm keeps compatible values and holds incompatible ones", () => {
  const state = initialState();
  const pending = beginSwitch(state, cn);
  const next = confirmSwitch(state, pending, cn);
  assert.equal(next.regionCode, "CN");
  assert.equal(next.values.name, "Jane");
  assert.equal(next.values.postal, "94105");
  assert.equal(next.values.state, undefined);
  assert.equal(next.holding.state.value, "CA");
  assert.equal(next.pending, null);
});

test("cancel restores original layout and every value", () => {
  const state = initialState();
  const pending = beginSwitch(state, cn);
  const restored = cancelSwitch(state, pending);
  assert.equal(restored.regionCode, "US");
  assert.deepEqual(restored.values, state.values);
  assert.deepEqual(restored.holding, {});
  assert.equal(restored.pending, null);
});

test("held field is recoverable when the layout supports it again", () => {
  const state = initialState();
  const pending = beginSwitch(state, cn);
  const switched = confirmSwitch(state, pending, cn);
  switched.regionFormat = cn;
  // CN has no state field, restore must be refused.
  assert.equal(restoreHeldField(switched, "state"), null);

  const backPending = beginSwitch(switched, us);
  const back = confirmSwitch(switched, backPending, us);
  back.regionFormat = us;
  const recovered = restoreHeldField(back, "state");
  assert.ok(recovered);
  assert.equal(recovered.values.state, "CA");
  assert.equal(recovered.holding.state, undefined);
});

test("discard removes only the selected held field", () => {
  const state = { ...initialState(), holding: { state: { value: "CA", originRegion: "US" } } };
  const result = discardHeldField(state, "state");
  assert.deepEqual(result.holding, {});
  // Live draft stays untouched by discard.
  assert.equal(state.values.city, "SF");
});
