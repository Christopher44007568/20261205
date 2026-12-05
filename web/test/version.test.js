import test from 'node:test';
import assert from 'node:assert/strict';
import { verifyBeforeRun, acknowledge, fingerprint } from '../static/js/version.js';

const conditions = {
  selector: '#banner',
  containerId: 'feed',
  causes: ['discrete-insertion'],
  url: 'http://local/page',
  seed: 42,
};

test('unchanged target and conditions allow the run', () => {
  const saved = {
    schemaVersion: '1.0.0',
    fingerprint: fingerprint(conditions),
    observedAt: 1,
  };
  const decision = verifyBeforeRun(saved, { schemaVersion: '1.0.0', conditions });
  assert.equal(decision.canRun, true);
  assert.equal(decision.unchanged, true);
});

test('changed conditions block the run until acknowledged', () => {
  const saved = {
    schemaVersion: '1.0.0',
    fingerprint: fingerprint(conditions),
    observedAt: 1,
  };
  const changed = { ...conditions, selector: '#hero' };
  const decision = verifyBeforeRun(saved, { schemaVersion: '1.0.0', conditions: changed });
  assert.equal(decision.conditionsChanged, true);
  assert.equal(decision.canRun, false);

  const baseline = acknowledge(decision);
  const retry = verifyBeforeRun(baseline, { schemaVersion: '1.0.0', conditions: changed });
  assert.equal(retry.canRun, true);
});

test('schema version drift is detected separately', () => {
  const saved = {
    schemaVersion: '1.0.0',
    fingerprint: fingerprint(conditions),
    observedAt: 1,
  };
  const decision = verifyBeforeRun(saved, { schemaVersion: '2.0.0', conditions });
  assert.equal(decision.schemaChanged, true);
  assert.equal(decision.canRun, false);
});

test('first run with no saved state is allowed', () => {
  const decision = verifyBeforeRun(null, { schemaVersion: '1.0.0', conditions });
  assert.equal(decision.canRun, true);
  assert.equal(decision.conditionsChanged, false);
});
