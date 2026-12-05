// Region switch transactions.
//
// A switch is *pending* until the user confirms. Pending switches never touch
// the committed layout or data, and the address cannot be submitted while one
// is open. Confirming moves fields unsupported by the target region into the
// recoverable holding area without deleting their values. Canceling restores
// the original layout and all data.

export function fieldKeys(format) {
  return new Set(format.fields.map((field) => field.key));
}

export function incompatibleKeys(sourceFormat, targetFormat) {
  const target = fieldKeys(targetFormat);
  return [...fieldKeys(sourceFormat)].filter((key) => !target.has(key));
}

// Begin a pending switch. Current state is snapshotted so cancel is exact.
export function beginSwitch(state, targetFormat) {
  return {
    target: targetFormat,
    snapshot: structuredClone({
      regionCode: state.regionCode,
      values: state.values,
      holding: state.holding,
    }),
    // Values the target layout cannot show; kept aside, never erased.
    incomingHolding: extractHolding(state.values, state.regionFormat, targetFormat),
  };
}

function extractHolding(values, sourceFormat, targetFormat) {
  const target = fieldKeys(targetFormat);
  const holding = {};
  for (const key of fieldKeys(sourceFormat)) {
    if (!target.has(key) && (values[key] ?? "") !== "") {
      holding[key] = { value: values[key], originRegion: sourceFormat.code };
    }
  }
  return holding;
}

// Confirm: rebuild values for the target layout. Compatible values survive;
// incompatible ones live in the holding area and remain recoverable.
export function confirmSwitch(state, pending, targetFormat) {
  const nextValues = {};
  for (const field of targetFormat.fields) {
    if (state.values[field.key] !== undefined) {
      nextValues[field.key] = state.values[field.key];
    }
  }
  const nextHolding = { ...state.holding, ...pending.incomingHolding };
  return {
    regionCode: targetFormat.code,
    regionFormat: targetFormat,
    values: nextValues,
    holding: nextHolding,
    pending: null,
  };
}

// Cancel: return the exact pre-switch snapshot.
export function cancelSwitch(state, pending) {
  return {
    regionCode: pending.snapshot.regionCode,
    values: pending.snapshot.values,
    holding: pending.snapshot.holding,
    pending: null,
  };
}

// Restore a held field into the current draft when the active layout supports
// it again. Returns null when the field is still incompatible.
export function restoreHeldField(state, key) {
  const held = state.holding[key];
  if (!held) return null;
  if (!fieldKeys(state.regionFormat).has(key)) return null;
  const holding = { ...state.holding };
  delete holding[key];
  return {
    values: { ...state.values, [key]: held.value },
    holding,
  };
}

export function discardHeldField(state, key) {
  const holding = { ...state.holding };
  delete holding[key];
  return { holding };
}
