import assert from "node:assert/strict";
import test from "node:test";

import {
  STORAGE_KEY,
  createStore,
  draftKey,
} from "../js/state.js";

class MemoryStorage {
  constructor(initial = {}) {
    this.data = { ...initial };
  }

  getItem(key) {
    return this.data[key] ?? null;
  }

  setItem(key, value) {
    this.data[key] = value;
  }
}

test("defaults and factor toggles survive a refresh", () => {
  const storage = new MemoryStorage();
  const first = createStore(storage);
  first.setQuery("York New");
  first.setLocale("en-US");
  first.setFilter("accent", false);
  first.setFilter("case", false);
  first.setFilter("alias", false);

  const restored = createStore(storage).snapshot();
  assert.equal(restored.query, "York New");
  assert.equal(restored.locale, "en-US");
  assert.equal(restored.filters.accent, false);
  assert.equal(restored.filters.case, false);
  assert.equal(restored.filters.wordOrder, true);
  assert.equal(restored.filters.prefix, true);
  assert.equal(restored.filters.alias, false);
});

test("current explanation and focus are restored", () => {
  const storage = new MemoryStorage();
  const first = createStore(storage);
  first.select("city-new-york");
  first.focusFactor("wordOrder");
  const second = createStore(storage);
  const state = second.snapshot();
  assert.equal(state.selectedId, "city-new-york");
  assert.equal(state.focusFactor, "wordOrder");
});

test("drafts stay keyed to stable object and locale", () => {
  const storage = new MemoryStorage();
  const store = createStore(storage);
  store.setDraft("cafe-mont-royal", "fr-FR", "强调：Cafe 靠重音折叠命中");
  store.select("city-zurich");
  store.setQuery("Zur");
  store.setLocale("de-DE");
  assert.equal(
    createStore(storage).getDraft("cafe-mont-royal", "fr-FR"),
    "强调：Cafe 靠重音折叠命中",
  );
  assert.equal(store.getDraft("cafe-mont-royal", "fr-FR"), "强调：Cafe 靠重音折叠命中");
  assert.equal(store.getDraft("city-zurich", "de-DE"), "");
});

test("background merges never overwrite an active draft", () => {
  const storage = new MemoryStorage();
  const store = createStore(storage);
  const recordId = "cafe-mont-royal";
  const locale = "fr-FR";
  store.select(recordId);
  store.setDraft(recordId, locale, "正在编辑的匹配解释");

  const objectMerge = store.applyMerge({
    mergeId: "merge-1",
    kind: "object",
    recordId,
    locale,
    previousRevision: 1,
    newRevision: 2,
  });
  assert.equal(objectMerge.preservedDraft, true);
  assert.equal(objectMerge.draft, "正在编辑的匹配解释");
  assert.equal(store.getDraft(recordId, locale), "正在编辑的匹配解释");

  store.applyMerge({
    mergeId: "merge-2",
    kind: "condition",
    recordId,
    locale,
    previousRevision: 2,
    newRevision: 3,
  });
  store.setQuery("CAFE");
  assert.equal(store.getDraft(recordId, locale), "正在编辑的匹配解释");
  assert.equal(store.snapshot().selectedId, recordId);
});

test("merge log is bounded and compacted", () => {
  const storage = new MemoryStorage();
  const store = createStore(storage);
  for (let index = 0; index < 12; index += 1) {
    store.applyMerge({
      mergeId: `merge-${index}`,
      kind: "object",
      recordId: "cafe-mont-royal",
      locale: "fr-FR",
      previousRevision: index,
      newRevision: index + 1,
    });
  }
  assert.equal(store.snapshot().mergeLog.length, 8);
  assert.equal(store.snapshot().lastMerge.mergeId, "merge-11");
});

test("corrupt or hostile storage falls back safely", () => {
  const storage = new MemoryStorage({
    [STORAGE_KEY]: JSON.stringify({
      query: 12,
      locale: { script: "bad" },
      filters: { accent: "false", case: null },
      selectedId: 42,
      drafts: { [draftKey("x", "fr-FR")]: 7 },
    }),
  });
  const state = createStore(storage).snapshot();
  assert.equal(state.query, "Cafe");
  assert.equal(state.locale, "fr-FR");
  assert.equal(state.filters.accent, true);
  assert.equal(state.filters.case, true);
  assert.equal(state.selectedId, null);
  assert.deepEqual(state.drafts, {});
});
