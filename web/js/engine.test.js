const test = require('node:test');
const assert = require('node:assert/strict');
const engine = require('./engine.js');

function fakeWindow(extra = {}) {
  const elements = [];
  const doc = {
    nodeType: 9,
    documentElement: {
      tagName: 'HTML',
      scrollWidth: extra.docScrollWidth ?? 375,
      scrollHeight: extra.docScrollHeight ?? 800,
      children: [],
    },
    body: { scrollWidth: extra.docScrollWidth ?? 375, scrollHeight: extra.docScrollHeight ?? 800 },
    activeElement: null,
    createRange() {
      return {
        selectNodeContents() {},
        getBoundingClientRect: () => ({
          bottom: extra.rangeBottom ?? 0,
          width: 10,
          left: 0,
          top: 0,
          right: 10,
        }),
      };
    },
    querySelectorAll() {
      return elements;
    },
  };
  const win = {
    innerWidth: 375,
    innerHeight: 800,
    document: doc,
    getComputedStyle(el) {
      return el._style;
    },
    requestAnimationFrame(cb) {
      return 1;
    },
  };
  doc.defaultView = win;
  return { win, doc, elements };
}

function makeEl(overrides = {}) {
  const classes = (overrides.className || '').split(' ').filter(Boolean);
  const el = {
    nodeType: 1,
    tagName: (overrides.tagName || 'DIV').toUpperCase(),
    id: overrides.id || '',
    className: overrides.className || '',
    classList: {
      length: classes.length,
      [Symbol.iterator]() {
        return classes[Symbol.iterator]();
      },
    },
    parentElement: overrides.parentElement || null,
    children: [],
    disabled: false,
    hidden: false,
    tabIndex: overrides.tabIndex ?? -1,
    _style: Object.assign(
      {
        whiteSpace: 'normal',
        textOverflow: 'clip',
        overflowX: 'visible',
        overflowY: 'visible',
        height: 'auto',
        width: 'auto',
        display: 'block',
        visibility: 'visible',
        position: 'static',
      },
      overrides.style || {}
    ),
    scrollWidth: overrides.scrollWidth ?? 100,
    clientWidth: overrides.clientWidth ?? 100,
    scrollHeight: overrides.scrollHeight ?? 100,
    clientHeight: overrides.clientHeight ?? 100,
    innerText: overrides.text || '',
    textContent: overrides.text || '',
    firstChild: { nodeType: 3 },
    getBoundingClientRect: () =>
      overrides.rect || { left: 0, top: 0, right: 100, bottom: 100, width: 100, height: 100 },
    focus() {
      el.ownerDocument.activeElement = el;
    },
    blur() {},
    hasAttribute: (name) => Boolean(overrides.attrs && overrides.attrs[name]),
    getAttribute: (name) => (overrides.attrs ? overrides.attrs[name] : null),
  };
  el.ownerDocument = null;
  return el;
}

function attach(win, doc, elements) {
  elements.forEach((el) => {
    el.ownerDocument = doc;
  });
}

test('detectTextClipped flags nowrap ellipsis clipping', () => {
  const { win, doc } = fakeWindow();
  const el = makeEl({
    tagName: 'h2',
    scrollWidth: 260,
    clientWidth: 120,
    style: { whiteSpace: 'nowrap', textOverflow: 'ellipsis', overflowX: 'hidden' },
  });
  el.ownerDocument = doc;
  const issue = engine.detectTextClipped(el);
  assert.ok(issue, 'clipped nowrap text must be reported');
  assert.equal(issue.kind, engine.KIND.TEXT_CLIPPED);
  assert.equal(issue.evidence.values.scrollWidth, 260);
});

test('detectTextClipped stays silent for wrapping text', () => {
  const { doc } = fakeWindow();
  const el = makeEl({
    scrollWidth: 100,
    clientWidth: 100,
    style: { whiteSpace: 'normal' },
  });
  el.ownerDocument = doc;
  assert.equal(engine.detectTextClipped(el), null);
});

test('fixed overflow is a defect when no scroll ancestor exists', () => {
  const { doc } = fakeWindow();
  const el = makeEl({
    scrollHeight: 220,
    clientHeight: 120,
    style: { height: '120px', overflowY: 'hidden' },
  });
  el.ownerDocument = doc;
  const issue = engine.detectFixedOverflow(el);
  assert.ok(issue);
  assert.equal(issue.kind, engine.KIND.FIXED_OVERFLOW);
});

test('scrollable ancestor turns the same overflow into normal scrolling', () => {
  const { doc } = fakeWindow();
  const parent = makeEl({
    tagName: 'section',
    scrollHeight: 300,
    clientHeight: 160,
    style: { height: '160px', overflowY: 'auto' },
  });
  parent.ownerDocument = doc;
  const child = makeEl({
    parentElement: parent,
    scrollHeight: 220,
    clientHeight: 120,
    style: { height: '120px', overflowY: 'hidden' },
  });
  child.ownerDocument = doc;
  parent.children = [child];
  assert.equal(engine.detectFixedOverflow(child), null);
  assert.ok(engine.isScrollable(parent, 'y'));
});

test('tiny target uses 44 CSS px threshold', () => {
  const { doc } = fakeWindow();
  const el = makeEl({
    tagName: 'button',
    rect: { left: 0, top: 0, right: 24, bottom: 24, width: 24, height: 24 },
  });
  el.ownerDocument = doc;
  const issue = engine.detectTinyTarget(el);
  assert.ok(issue);
  assert.equal(issue.kind, engine.KIND.TINY_TARGET);
  assert.equal(issue.evidence.values.widthCss, 24);

  const big = makeEl({
    tagName: 'button',
    rect: { left: 0, top: 0, right: 48, bottom: 48, width: 48, height: 48 },
  });
  big.ownerDocument = doc;
  assert.equal(engine.detectTinyTarget(big), null);
});

test('focus escape reports only elements outside the viewport', () => {
  const { win, doc, elements } = fakeWindow();
  const inside = makeEl({
    tagName: 'a',
    attrs: { href: '#in' },
    rect: { left: 10, top: 10, right: 60, bottom: 30, width: 50, height: 20 },
  });
  const outside = makeEl({
    tagName: 'a',
    id: 'offscreen-link',
    attrs: { href: '#out' },
    rect: { left: 400, top: 10, right: 600, bottom: 30, width: 200, height: 20 },
  });
  elements.push(inside, outside);
  attach(win, doc, elements);
  const issues = engine.evaluateFocusOrder(doc, { width: 375, height: 800 });
  assert.equal(issues.length, 1);
  assert.equal(issues[0].kind, engine.KIND.FOCUS_ESCAPE);
  assert.equal(issues[0].element.id, 'offscreen-link');
  assert.equal(issues[0].evidence.values.viewportWidth, 375);
});

test('document scroll profile treats vertical scrolling as normal', () => {
  const { doc } = fakeWindow({ docScrollHeight: 1200 });
  const profile = engine.documentScrollProfile(doc);
  assert.equal(profile.scrollOk, true);
  assert.match(profile.scrollNote, /y=可滚动\(正常\)/);
  assert.equal(profile.metrics.scrollHeight, 1200);
});

test('css path prefers id and falls back to structural path', () => {
  const { doc } = fakeWindow();
  const withId = makeEl({ id: 'main-card', tagName: 'article' });
  withId.ownerDocument = doc;
  assert.equal(engine.buildCssPath(withId), '#main-card');

  const child = makeEl({ tagName: 'p', className: 'lead' });
  const parent = makeEl({ tagName: 'div' });
  child.parentElement = parent;
  parent.children = [child];
  child.ownerDocument = doc;
  assert.match(engine.buildCssPath(child), /div > p\.lead/);
});
