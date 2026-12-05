import test from 'node:test';
import assert from 'node:assert/strict';

import { parseImport, validatePolicy, resolveRing, effectiveRing, clonePolicy, SCENARIOS } from '../js/core/policy.js';
import { DefaultPolicyFactory } from './fixtures.js';

test('default fixture validates', () => {
  assert.deepEqual(validatePolicy(DefaultPolicyFactory()), []);
  assert.deepEqual([...SCENARIOS], ['keyboard', 'mouse', 'touch', 'highContrast']);
});

test('parseImport rejects malformed JSON without returning a candidate', () => {
  const result = parseImport('{not json');
  assert.equal(result.ok, false);
  assert.equal(result.candidate, undefined);
  assert.equal(result.issues[0].code, 'parse');
});

test('parseImport rejects semantic errors and keeps old policy untouched', () => {
  const policy = DefaultPolicyFactory();
  const snapshot = JSON.stringify(policy);
  const bad = DefaultPolicyFactory();
  bad.mouse.width = 99;
  const result = parseImport(JSON.stringify(bad));
  assert.equal(result.ok, false);
  assert.ok(result.issues.some((i) => i.path === 'mouse.width'));
  // Caller-side applied state is unchanged.
  assert.equal(JSON.stringify(policy), snapshot);
});

test('parseImport accepts a complete valid document', () => {
  const result = parseImport(JSON.stringify(DefaultPolicyFactory()));
  assert.equal(result.ok, true);
  assert.equal(result.candidate.name, 'baseline');
});

test('resolveRing merges default with scenario specific values', () => {
  const policy = DefaultPolicyFactory();
  const mouse = resolveRing(policy, 'mouse');
  assert.equal(mouse.width, 2);
  assert.equal(mouse.color, '#1d4ed8');
});

test('effectiveRing forces white and 7:1 under forced colors', () => {
  const ring = effectiveRing(DefaultPolicyFactory(), 'keyboard', true);
  assert.equal(ring.color, '#ffffff');
  assert.equal(ring.forcedColor, true);
  assert.equal(ring.contrastMin, 7);
});

test('clonePolicy is a deep copy', () => {
  const policy = DefaultPolicyFactory();
  const copy = clonePolicy(policy);
  copy.keyboard.color = '#000000';
  assert.notEqual(copy.keyboard.color, policy.keyboard.color);
});
