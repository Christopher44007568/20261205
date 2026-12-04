// Verifies the state-machine invariants without a browser/DOM.
import test from 'node:test';
import assert from 'node:assert/strict';

import { createState } from '../cmd/server/assets/js/state.js';

function boot() {
  return createState({
    document: {
      version: 1,
      defaultLocale: 'en',
      locales: ['en', 'zh'],
      messages: [
        { key: 'a', messages: { en: 'Hello {name}', zh: '你好 {name}' } },
        { key: 'b', messages: { en: '{n, plural, other {#}}' } },
      ],
    },
    sampleParamSets: [
      { name: 'one', params: { name: 'Ada', n: 1 } },
      { name: 'many', params: { name: 'Sam', n: 5 } },
    ],
  });
}

test('default language change keeps other-language drafts', () => {
  const store = boot();
  store.selectKey('a');
  store.editDraft('a', 'en', 'Hi {name}');
  store.setDefaultLocale('zh');
  assert.equal(store.state.defaultLocale, 'zh');
  assert.equal(store.state.messages.get('a').drafts.en, 'Hi {name}');
  assert.equal(store.state.messages.get('a').drafts.zh, '你好 {name}');
});

test('background remote result does not overwrite uncommitted draft', () => {
  const store = boot();
  store.editDraft('a', 'en', 'LOCAL EDIT {name}');
  store.applyRemote({
    version: 2,
    defaultLocale: 'en',
    locales: ['en', 'zh'],
    messages: [{ key: 'a', messages: { en: 'REMOTE', zh: '远程' } }],
  });
  const msg = store.state.messages.get('a');
  assert.equal(msg.drafts.en, 'LOCAL EDIT {name}');
  assert.equal(msg.dirty.en, true);
  assert.equal(msg.saved.en, 'REMOTE');
  // Non-dirty locale follows the remote update.
  assert.equal(msg.drafts.zh, '远程');
});

test('older remote versions are ignored', () => {
  const store = boot();
  store.applyRemote({ version: 0, defaultLocale: 'en', locales: [], messages: [] });
  assert.equal(store.state.version, 1);
});

test('importing params only recomputes affected previews', () => {
  const store = boot();
  const first = store.previewFor('a', 'en', 0);
  assert.equal(first.text, 'Hello Ada');
  // Same values: cache must return the identical object reference.
  assert.equal(store.previewFor('a', 'en', 0), first);
  store.importParamSets([
    { name: 'one', params: { name: 'Zoe', n: 1 } },
    { name: 'many', params: { name: 'Sam', n: 5 } },
  ]);
  assert.equal(store.previewFor('a', 'en', 0).text, 'Hello Zoe');
  // Unaffected second set still renders from the new cache entry.
  assert.equal(store.previewFor('a', 'en', 1).text, 'Hello Sam');
});

test('duplicating a message copies text but never runtime values', () => {
  const store = boot();
  assert.equal(store.duplicateMessage('a', 'a.copy'), true);
  const copy = store.state.messages.get('a.copy');
  assert.equal(copy.drafts.en, 'Hello {name}');
  assert.deepEqual(copy.saved, {});
  // Parameter sets are shared module data, not embedded in the duplicated key.
  assert.equal(Object.prototype.hasOwnProperty.call(copy, 'params'), false);
});

test('errors on one key do not block previews of another key', () => {
  const store = boot();
  store.editDraft('b', 'en', '{n, plural, other {# items}'); // missing one
  const bad = store.validationFor('b', 'en');
  assert.equal(bad.valid, false);
  const good = store.previewFor('a', 'en', 0);
  assert.equal(good.text, 'Hello Ada');
});
