import assert from 'node:assert/strict';
import { state, subscribe, keyOf, setPlan, setStep } from '../web/js/store.js';
import { renderInterface } from '../web/js/render-shell.js';
import { renderWizard } from '../web/js/render-wizard.js';
import {
  cancelMigration, confirmMigration, ensurePlan, executeMigration, fetchSample,
  openLegacyEntry, refreshState, resetDemo, runEchoDrill, setInjectFailure,
  writeLegacyEntry,
} from '../web/js/actions.js';

class ClassList {
  constructor(owner) { this.owner = owner; }
  add(...names) { for (const n of names) this.owner._classes.add(n); }
  remove(...names) { for (const n of names) this.owner._classes.delete(n); }
  toggle(name, force) {
    const next = force === undefined ? !this.owner._classes.has(name) : Boolean(force);
    if (next) this.owner._classes.add(name);
    else this.owner._classes.delete(name);
    return next;
  }
  contains(name) { return this.owner._classes.has(name); }
}

class FakeElement {
  constructor(id = '', tag = 'div') {
    this.id = id;
    this.tagName = tag;
    this._innerHTML = '';
    this._classes = new Set();
    this.classList = new ClassList(this);
    this.dataset = {};
    this.style = {};
    this.hidden = false;
    this.textContent = '';
    this.value = '';
    this._listeners = new Map();
  }
  set innerHTML(value) { this._innerHTML = String(value ?? ''); }
  get innerHTML() { return this._innerHTML; }
  addEventListener(type, fn) { this._listeners.set(type, fn); }
  querySelector() { return getElement('__fake_query__'); }
  querySelectorAll() { return []; }
  closest() { return null; }
  focus() {}
}

const elements = new Map();
const steps = [1, 2, 3, 4].map((n) => {
  const el = new FakeElement(`step-${n}`, 'button');
  el.dataset.step = String(n);
  return el;
});
const manualInputs = new Map();
const manualResults = new Map();

function getElement(id) {
  if (!elements.has(id)) elements.set(id, new FakeElement(id));
  return elements.get(id);
}

globalThis.window = {
  CSS: { escape: (value) => String(value).replace(/["\\]/g, '\\$&') },
};
globalThis.document = {
  body: { style: {} },
  getElementById: getElement,
  querySelectorAll(selector) { return selector === '.step' ? steps : []; },
  querySelector(selector) {
    const action = selector.match(/\[data-action="([^"]+)"\]/);
    if (action) return getElement(`__action_${action[1]}`);
    const input = selector.match(/\[data-manual-id="([^"]+)"\]/);
    if (input) {
      if (!manualInputs.has(input[1])) manualInputs.set(input[1], new FakeElement(`input-${input[1]}`, 'input'));
      return manualInputs.get(input[1]);
    }
    const result = selector.match(/\[data-manual-result="([^"]+)"\]/);
    if (result) {
      if (!manualResults.has(result[1])) manualResults.set(result[1], new FakeElement(`result-${result[1]}`));
      return manualResults.get(result[1]);
    }
    return getElement(`__query_${selector}`);
  },
};

function renderAll(reason = 'state') {
  renderInterface(state);
  if (!['toast', 'history', 'sample', 'validation', 'legacy', 'service'].includes(reason)) {
    renderWizard(state);
  }
}

subscribe(renderAll);

const base = process.env.MIGRATION_URL || 'http://127.0.0.1:18023';
await fetch(`${base}/api/v1/migration/reset`, { method: 'POST' });
await refreshState({ silent: true });
renderAll('state');

assert.equal(state.snapshot.phase, 'legacy');
assert.equal(state.snapshot.revision, 0);
assert.equal(state.counts.total, 24);
assert.match(getElement('wizard-body').innerHTML, /旧 locale 标识/);

setStep(2);
await ensurePlan();
assert.equal(state.plan.ready, false);
assert.equal(state.plan.unresolved.length, 6);
assert.match(getElement('wizard-body').innerHTML, /无法自动迁移 · 执行前清单/);

for (const item of state.plan.unresolved) {
  state.overrides[keyOf(item.kind, item.id)] = item.suggestion;
}
await ensurePlan();
assert.equal(state.plan.ready, true);
assert.match(getElement('wizard-body').innerHTML, /演练失败回滚/);

setInjectFailure(false);
await executeMigration({ forceFailure: true });
assert.equal(state.execution.status, 'rolled_back');
assert.equal(state.snapshot.phase, 'legacy');
assert.equal(state.snapshot.revision, 0);
assert.equal(state.execution.failed.length, 2);
assert.match(getElement('wizard-body').innerHTML, /整批已回滚/);
assert.match(getElement('wizard-body').innerHTML, /失败项清单 · 单独留档/);
assert.match(getElement('wizard-body').innerHTML, /取消迁移/);

await executeMigration({ retry: true });
assert.equal(state.execution.status, 'committed');
assert.equal(state.snapshot.phase, 'migrated');
assert.equal(state.snapshot.revision, 1);
assert.match(getElement('wizard-body').innerHTML, /全部映射已原子提交/);

await confirmMigration();
assert.equal(state.confirmation.confirmed, true);
assert.equal(state.confirmation.confirmed_run_id, state.lastCommitted.runId);
assert.equal(state.step, 4);
assert.match(getElement('wizard-body').innerHTML, /迁移已完成并确认/);

await openLegacyEntry();
assert.equal(state.legacy.blocked, true);
assert.match(getElement('modal-body').innerHTML, /旧入口不再读写旧资源/);
await writeLegacyEntry();
assert.equal(state.legacy.blocked, true);

const confirmedRun = state.confirmation.confirmed_run_id;
await runEchoDrill();
assert.equal(state.history[0].stale, true);
assert.equal(state.snapshot.confirmed_run_id, confirmedRun);
assert.equal(state.confirmation.confirmed_run_id, confirmedRun);

await resetDemo();
assert.equal(state.snapshot.phase, 'legacy');
assert.equal(state.snapshot.revision, 0);
assert.equal(state.step, 1);
assert.equal(state.history.length, 0);

setStep(2);
await ensurePlan();
await cancelMigration();
assert.equal(state.snapshot.phase, 'legacy');
assert.equal(state.snapshot.revision, 0);
assert.equal(state.step, 1);
assert.match(getElement('wizard-body').innerHTML, /旧 locale 标识/);

await fetchSample(false);
const firstSignature = state.sample.signature;
await fetchSample(false);
assert.equal(state.sample.signature, firstSignature);
assert.equal(state.sampleMeta.matchesPrevious, true);

console.log('UI_SMOKE_OK', {
  phase: state.snapshot.phase,
  revision: state.snapshot.revision,
  sample: firstSignature,
});
