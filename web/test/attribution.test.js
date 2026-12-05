import test from 'node:test';
import assert from 'node:assert/strict';
import { stableSelector, describeContainer, buildRecord } from '../static/js/attribution.js';
import { CAUSES } from '../static/js/causes.js';

class Node {
  constructor(tag, { id = '', classes = [] } = {}) {
    this.nodeType = 1;
    this.tagName = tag.toUpperCase();
    this.id = id;
    this.classList = classes;
    this.children = [];
    this.parentElement = null;
  }
}

test('stableSelector prefers id then builds a structural path', () => {
  const withId = new Node('section', { id: 'feed' });
  assert.equal(stableSelector(withId), '#feed');

  const parent = new Node('main');
  const child = new Node('div', { classes: ['card'] });
  child.parentElement = parent;
  parent.children = [child];
  assert.equal(stableSelector(child), 'main > div.card');
});

test('buildRecord carries target and container attribution', () => {
  const element = new Node('article', { id: 'post' });
  element.closest = () => element;
  const record = buildRecord({
    element,
    cause: CAUSES.INSERTION,
    prevRect: { left: 1, top: 2, width: 3, height: 4 },
    nextRect: { left: 1, top: 30, width: 3, height: 4 },
    score: 0.07,
    sessionId: 'sess-1',
    version: '1.0.0',
  });
  assert.equal(record.targetId, '#post');
  assert.equal(record.containerId, '#post');
  assert.equal(record.deltaY, 28);
  assert.equal(record.cause, CAUSES.INSERTION);
});

test('describeContainer falls back to document when no container exists', () => {
  const orphan = new Node('span');
  orphan.closest = () => null;
  orphan.parentElement = null;
  const info = describeContainer(orphan);
  assert.equal(info.containerId, 'document');
});
