// Minimal EventTarget + element stub, just enough to exercise dom/controls.js
// without pulling in a browser or third-party DOM dependency.

export class FakeElement {
  constructor(tag = 'div', id = '') {
    this.tagName = tag.toUpperCase();
    this.id = id;
    this.dataset = {};
    this.children = [];
    this.parentElement = null;
    this.value = '';
    this.textContent = '';
    this.checked = false;
    this.className = '';
    this.attributes = new Map();
    this.listeners = new Map();
    this._classList = new Set();
  }

  addEventListener(name, handler) {
    if (!this.listeners.has(name)) this.listeners.set(name, new Set());
    this.listeners.get(name).add(handler);
  }

  removeEventListener(name, handler) {
    this.listeners.get(name)?.delete(handler);
  }

  dispatch(name, event = {}) {
    for (const handler of this.listeners.get(name) ?? []) {
      handler({ type: name, target: this, preventDefault() {}, ...event });
    }
  }

  setAttribute(name, value) {
    this.attributes.set(name, String(value));
  }

  getAttribute(name) {
    return this.attributes.has(name) ? this.attributes.get(name) : null;
  }

  appendChild(child) {
    this.children.push(child);
    child.parentElement = this;
    return child;
  }

  contains() {
    return false;
  }

  focus() {
    this.dispatch('focus');
  }

  get classList() {
    const add = (name) => this._classList.add(name);
    const contains = (name) => this._classList.has(name);
    const toggle = (name) => (this._classList.has(name) ? this._classList.delete(name) : this._classList.add(name));
    return { add, contains, toggle, _set: this._classList };
  }
}

export class FakeMatchMedia {
  constructor(matches = false) {
    this.matches = matches;
    this.listeners = new Set();
  }

  addEventListener(_name, handler) {
    this.listeners.add(handler);
  }

  removeEventListener(_name, handler) {
    this.listeners.delete(handler);
  }

  trigger(matches) {
    this.matches = matches;
    for (const handler of this.listeners) handler({ matches });
  }
}

export function installDom({ ringFields, scenarioButtons, forcedMatches } = {}) {
  const registry = new Map();
  const bySelector = new Map();

  function el(id) {
    if (!registry.has(id)) registry.set(id, new FakeElement('div', id));
    return registry.get(id);
  }

  const fields = (ringFields || ['color', 'width', 'offset', 'opacity', 'style', 'contrastMin']).map((key) => {
    const field = new FakeElement('input', `ring-${key}`);
    field.dataset.ringField = key;
    return field;
  });
  const outputs = ['width', 'offset', 'opacity'].map((key) => {
    const output = new FakeElement('output', `out-${key}`);
    output.dataset.ringOutput = key;
    return output;
  });
  const buttons = (scenarioButtons || ['keyboard', 'mouse', 'touch', 'highContrast']).map((scenario) => {
    const button = new FakeElement('button', `scenario-${scenario}`);
    button.dataset.scenario = scenario;
    return button;
  });

  bySelector.set('[data-ring-field]', fields);
  bySelector.set('[data-ring-output]', outputs);
  bySelector.set('.scenario-btn', buttons);

  const matchMedia = new FakeMatchMedia(Boolean(forcedMatches));
  globalThis.document = {
    getElementById: (id) => el(id),
    querySelectorAll: (selector) => bySelector.get(selector) ?? [],
  };
  globalThis.window = { matchMedia: () => matchMedia };
  return { registry, matchMedia, fields, buttons, el };
}
