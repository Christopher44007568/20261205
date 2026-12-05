import test from 'node:test';
import assert from 'node:assert/strict';

import { bindControls } from '../js/dom/controls.js';
import { EditorSession } from '../js/core/session.js';
import { DefaultPolicyFactory } from './fixtures.js';
import { installDom } from './dom-stub.js';

function harness() {
  const dom = installDom();
  const state = { draft: DefaultPolicyFactory(), scenario: 'keyboard', forced: false };
  const events = { drafts: [], scenarios: [], forced: [], system: [], applies: 0, imports: [], exports: 0, resets: 0 };
  const session = new EditorSession();
  bindControls({
    session,
    state,
    onDraftChange: (draft) => {
      state.draft = draft;
      events.drafts.push(draft);
    },
    onScenarioChange: (scenario) => events.scenarios.push(scenario),
    onForcedToggle: (forced) => events.forced.push(forced),
    onSystemForcedChange: (event) => events.system.push(event.matches),
    onApply: () => (events.applies += 1),
    onReset: () => (events.resets += 1),
    onImport: (text) => events.imports.push(text),
    onExport: () => (events.exports += 1),
  });
  return { dom, state, events, session };
}

test('ring field edits emit an updated draft without touching applied state', () => {
  const { dom, events, state } = harness();
  const appliedSnapshot = JSON.stringify(DefaultPolicyFactory());
  const widthField = dom.fields.find((f) => f.dataset.ringField === 'width');
  widthField.value = '8';
  widthField.dispatch('input');
  assert.equal(events.drafts.length, 1);
  assert.equal(events.drafts[0].keyboard.width, 8);
  // The original fixture (standing in for applied state) is untouched.
  assert.equal(JSON.stringify(DefaultPolicyFactory()), appliedSnapshot);
  assert.equal(state.draft.keyboard.width, 8);
});

test('scenario switch updates aria-pressed and notifies controller once', () => {
  const { dom, events } = harness();
  const mouse = dom.buttons.find((b) => b.dataset.scenario === 'mouse');
  mouse.dispatch('click');
  assert.deepEqual(events.scenarios, ['mouse']);
  assert.equal(mouse.getAttribute('aria-pressed'), 'true');
});

test('forced-colors media change is delivered through the session', () => {
  const { dom, events } = harness();
  dom.matchMedia.trigger(true);
  dom.matchMedia.trigger(false);
  assert.deepEqual(events.system, [true, false]);
});

test('import button forwards textarea content', () => {
  const { dom, events } = harness();
  dom.el('import-text').value = '{"hello":"world"}';
  dom.el('import-btn').dispatch('click');
  assert.deepEqual(events.imports, ['{"hello":"world"}']);
});

test('destroying the transaction silences every bound control', () => {
  const { dom, events, session } = harness();
  const before = session.listenerCount;
  assert.ok(before > 0);
  session.destroy();
  dom.el('apply-btn').dispatch('click');
  dom.el('import-btn').dispatch('click');
  dom.matchMedia.trigger(true);
  assert.equal(events.applies, 0);
  assert.equal(events.imports.length, 0);
  assert.equal(events.system.length, 0);
  assert.equal(session.listenerCount, 0);
});

test('custom chip keyboard activation remains operable while session is live', () => {
  const { dom, session } = harness();
  const chip = dom.el('custom-chip');
  let prevented = false;
  chip.dispatch('keydown', { key: 'Enter', preventDefault: () => (prevented = true) });
  assert.equal(prevented, true);
  session.destroy();
});
