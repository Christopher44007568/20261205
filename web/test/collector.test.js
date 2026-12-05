import test from 'node:test';
import assert from 'node:assert/strict';
import { memoryStorage } from './helpers.js';
import { Collector } from '../static/js/collector.js';
import { CAUSES } from '../static/js/causes.js';

class FakeElement {
  constructor(tag, { id = '', className = '', rect = { left: 0, top: 0, width: 10, height: 10 } } = {}) {
    this.nodeType = 1;
    this.tagName = tag.toUpperCase();
    this.id = id;
    this.className = className;
    this.classList = className ? className.split('.') : [];
    this.children = [];
    this.parentElement = null;
    this._rect = rect;
  }

  getBoundingClientRect() {
    return { ...this._rect };
  }

  closest() {
    return this;
  }

  querySelectorAll() {
    return [this];
  }
}

function fakeRoot(element) {
  return {
    querySelectorAll: () => [element],
    fonts: undefined,
  };
}

test('collector attributes a shift following an insertion signal', () => {
  const storage = memoryStorage();
  const element = new FakeElement('div', { id: 'banner', rect: { left: 0, top: 0, width: 10, height: 10 } });
  const collector = new Collector({
    storage,
    sessionId: 'sess-test',
    version: '1.0.0',
    root: fakeRoot(element),
  });
  collector.start();
  collector.injectSignal(CAUSES.INSERTION, 10);

  const record = collector.captureShift(
    element,
    0.12,
    20,
    {
      prevRect: { left: 0, top: 0, width: 10, height: 10 },
      nextRect: { left: 0, top: 40, width: 10, height: 10 },
    },
  );

  assert.equal(record.cause, CAUSES.INSERTION);
  assert.equal(record.containerId, '#banner');
  assert.equal(record.deltaY, 40);
  assert.equal(record.sessionId, 'sess-test');
  assert.equal(storage.getRecords().length, 1);
  collector.stop();
});

test('collector marks unclassified shifts as unknown and keeps collecting', () => {
  const storage = memoryStorage();
  const element = new FakeElement('img', { id: 'cover' });
  const collector = new Collector({
    storage,
    sessionId: 'sess-test',
    version: '1.0.0',
    root: fakeRoot(element),
  });
  collector.start();

  const record = collector.captureShift(element, 0.01, 9999, {
    prevRect: { left: 0, top: 0, width: 5, height: 5 },
    nextRect: { left: 8, top: 0, width: 5, height: 5 },
  });
  assert.equal(record.cause, CAUSES.UNKNOWN);
  assert.equal(record.deltaX, 8);
  assert.equal(storage.getRecords().length, 1);
  collector.stop();
});

test('image and font signals classify their own shifts', () => {
  const storage = memoryStorage();
  const element = new FakeElement('h1', { id: 'title' });
  const collector = new Collector({
    storage,
    sessionId: 'sess-test',
    version: '1.0.0',
    root: fakeRoot(element),
  });
  collector.start();
  collector.injectSignal(CAUSES.FONT, 50);
  const fontRecord = collector.captureShift(element, 0.02, 80, {
    prevRect: { left: 0, top: 0, width: 5, height: 5 },
    nextRect: { left: 0, top: 6, width: 5, height: 5 },
  });
  assert.equal(fontRecord.cause, CAUSES.FONT);

  collector.injectSignal(CAUSES.IMAGE, 100);
  const imageRecord = collector.captureShift(element, 0.02, 120, {
    prevRect: { left: 0, top: 0, width: 5, height: 5 },
    nextRect: { left: 0, top: 12, width: 5, height: 5 },
  });
  assert.equal(imageRecord.cause, CAUSES.IMAGE);
  collector.stop();
});
