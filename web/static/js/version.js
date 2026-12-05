// Version guard. Whenever the observed target or conditions change, the next
// observation run must confirm that the page/sample contract has not drifted
// before it starts. A mismatch blocks the run until the user acknowledges it.

// fingerprint hashes the observable conditions that define a run.
export function fingerprint(conditions) {
  const normalized = {
    selector: conditions.selector || '',
    containerId: conditions.containerId || '',
    causes: [...(conditions.causes || [])].sort(),
    url: conditions.url || '',
    seed: conditions.seed ?? null,
  };
  let hash = 5381;
  const text = JSON.stringify(normalized);
  for (let i = 0; i < text.length; i += 1) {
    hash = ((hash << 5) + hash + text.charCodeAt(i)) | 0;
  }
  return `fp-${(hash >>> 0).toString(36)}`;
}

// checkVersion compares the previously observed contract with the current one.
// It returns a structured decision instead of throwing so the UI can prompt.
export function checkVersion(saved, current) {
  const previous = saved || { schemaVersion: '', fingerprint: '', observedAt: 0 };
  const currentFingerprint = fingerprint(current.conditions || {});
  const schemaChanged =
    previous.schemaVersion !== '' && previous.schemaVersion !== current.schemaVersion;
  const conditionsChanged =
    previous.fingerprint !== '' && previous.fingerprint !== currentFingerprint;

  return {
    schemaVersion: current.schemaVersion,
    fingerprint: currentFingerprint,
    schemaChanged,
    conditionsChanged,
    unchanged: !schemaChanged && !conditionsChanged,
    // A run may start only when nothing changed, or after an explicit
    // acknowledgement of the drift (caller passes acknowledged=true again).
    canRun: !schemaChanged && !conditionsChanged,
    checkedAt: current.checkedAt || Date.now(),
  };
}

// acknowledge produces the new baseline state after the user accepts drift.
export function acknowledge(decision) {
  return {
    schemaVersion: decision.schemaVersion,
    fingerprint: decision.fingerprint,
    observedAt: decision.checkedAt,
  };
}

// verifyBeforeRun is the guard entry point used by the dashboard. If the
// decision blocks the run it is returned; callers must prompt the user and
// call acknowledge before invoking run().
export function verifyBeforeRun(savedState, current) {
  return checkVersion(savedState, current);
}
