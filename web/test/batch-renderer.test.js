import test from 'node:test';
import assert from 'node:assert/strict';

import { renderBatchList, BatchRenderError } from '../js/batch-renderer.js';

class FakeNode {
  constructor(tag = 'li') {
    this.tag = tag;
    this.children = [];
    this.text = '';
    this.replaced = false;
  }
  cloneNode() {
    return new FakeNode(this.tag);
  }
  appendChild(child) {
    this.children.push(child);
    return child;
  }
  replaceChildren() {
    this.replaced = true;
    this.children = [];
  }
  get firstElementChild() {
    return this.children[0] ?? null;
  }
}

// Minimal document shim; the renderer only needs fragment + element creation.
globalThis.document = {
  createDocumentFragment() {
    return new FakeNode('#fragment');
  },
  createElement(tag) {
    return new FakeNode(tag);
  },
};

test('successful batch swaps the whole list in one replacement', () => {
  const list = new FakeNode('ul');
  list.appendChild(new FakeNode('li'));
  renderBatchList(list, ['a', 'b', 'c'], (node, record) => {
    node.text = record;
  });
  assert.equal(list.replaced, true);
  assert.equal(list.children.length, 0, 'replaceChildren consumed the fragment nodes');
});

test('a mid-batch failure aborts before touching the live list', () => {
  const list = new FakeNode('ul');
  const originalChild = new FakeNode('li');
  originalChild.text = 'keep-me';
  list.appendChild(originalChild);

  assert.throws(
    () =>
      renderBatchList(list, ['ok-1', 'ok-2', 'boom', 'ok-4'], (node, record) => {
        if (record === 'boom') throw new Error('transform rejected this record');
        node.text = record;
      }),
    (error) => error instanceof BatchRenderError && error.failures.length === 1,
  );
  assert.equal(list.replaced, false, 'live list must never be replaced on failure');
  assert.equal(list.children.length, 1);
  assert.equal(list.children[0].text, 'keep-me', 'original layout stays intact');
});
