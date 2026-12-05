import test from 'node:test';
import assert from 'node:assert/strict';

import { analyzeScene, isVisible } from '../js/core/analysis.js';
import { DefaultPolicyFactory } from './fixtures.js';

const visibleRect = { x: 10, y: 10, width: 100, height: 40 };

function element(overrides = {}) {
  return {
    id: 'ctl',
    label: 'Control',
    visible: true,
    rect: visibleRect,
    background: '#ffffff',
    interactive: true,
    clips: [],
    occluders: [],
    ...overrides,
  };
}

test('hidden elements produce no findings and no false contrast failures', () => {
  const elements = [
    element({ id: 'hidden-display', visible: false, display: 'none' }),
    element({ id: 'hidden-opacity', opacity: 0 }),
    element({ id: 'zero-size', rect: { x: 0, y: 0, width: 0, height: 0 } }),
    element({ id: 'visible-one', background: '#ffffff' }),
  ];
  const report = analyzeScene({
    elements,
    policy: DefaultPolicyFactory(),
    scenario: 'keyboard',
    forcedColorsActive: false,
  });
  assert.equal(report.evaluated, 1);
  assert.equal(report.hiddenSkipped, 3);
  assert.deepEqual(report.findings.map((f) => f.id), ['visible-one']);
});

test('isVisible covers display, visibility, opacity and size', () => {
  assert.equal(isVisible(element()), true);
  assert.equal(isVisible(element({ visibility: 'hidden' })), false);
  assert.equal(isVisible(element({ display: 'none' })), false);
});

test('low contrast ring fails against its real background', () => {
  const policy = DefaultPolicyFactory();
  policy.keyboard.color = '#f5f5f5';
  const report = analyzeScene({
    elements: [element({ id: 'pale', background: '#ffffff' })],
    policy,
    scenario: 'keyboard',
    forcedColorsActive: false,
  });
  assert.equal(report.failed, 1);
  assert.equal(report.findings[0].problems[0].code, 'low-contrast');
});

test('occluded nested control fails while clear control passes', () => {
  const report = analyzeScene({
    elements: [
      element({ id: 'covered', occluders: [{ id: 'sticky', rect: { x: 0, y: 0, width: 400, height: 60 }, zIndex: 20 }] }),
      element({ id: 'clear', rect: { x: 10, y: 200, width: 80, height: 30 } }),
    ],
    policy: DefaultPolicyFactory(),
    scenario: 'keyboard',
    forcedColorsActive: false,
  });
  const byId = Object.fromEntries(report.findings.map((f) => [f.id, f]));
  assert.equal(byId.covered.status, 'fail');
  assert.ok(byId.covered.problems.some((p) => p.code === 'occluded'));
  assert.equal(byId.clear.status, 'pass');
});

test('forced colors swaps ring color and raises the contrast bar', () => {
  const report = analyzeScene({
    elements: [element({ id: 'hc', background: '#000000' })],
    policy: DefaultPolicyFactory(),
    scenario: 'highContrast',
    forcedColorsActive: true,
  });
  const finding = report.findings[0];
  assert.equal(finding.forcedColor, true);
  assert.equal(finding.ringColor, '#ffffff');
  assert.equal(finding.contrastRequired, 7);
});
