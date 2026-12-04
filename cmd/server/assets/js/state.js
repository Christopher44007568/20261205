// Central application state.
//
// Invariants implemented here:
//  - edited language drafts survive a default-locale change;
//  - a remote document arriving in the background never overwrites a dirty,
//    uncommitted editor (merge keeps local edits);
//  - preview results are cached per (key, locale, param-set, source) so
//    importing new parameters only recomputes affected previews;
//  - duplicating a message copies ICU text, never runtime parameter values.

import { validate } from './validator.js';
import { format } from './formatter.js';

export function createState(initial) {
  const state = {
    version: initial.document.version,
    defaultLocale: initial.document.defaultLocale,
    locales: [...initial.document.locales],
    messages: new Map(),
    activeKey: null,
    activeLocale: initial.document.defaultLocale,
    paramSets: initial.sampleParamSets.map((set) => ({
      name: set.name,
      params: structuredClone(set.params),
    })),
    paramSignature: '',
    previewCache: new Map(),
    validationCache: new Map(),
    listeners: new Set(),
  };

  for (const msg of initial.document.messages) {
    state.messages.set(msg.key, {
      key: msg.key,
      drafts: { ...msg.messages },
      saved: { ...msg.messages },
      dirty: {},
    });
  }
  state.activeKey = initial.document.messages[0]?.key ?? null;

  const notify = () => state.listeners.forEach((fn) => fn(state));
  const subscribe = (fn) => {
    state.listeners.add(fn);
    return () => state.listeners.delete(fn);
  };

  function editDraft(key, locale, source) {
    const msg = state.messages.get(key);
    if (!msg) return;
    msg.drafts[locale] = source;
    msg.dirty[locale] = source !== msg.saved[locale];
    notify();
  }

  function setDefaultLocale(locale) {
    // Only the viewing default changes; every language draft stays untouched.
    state.defaultLocale = locale;
    state.activeLocale = locale;
    notify();
  }

  function selectLocale(locale) {
    state.activeLocale = locale;
    notify();
  }

  function selectKey(key) {
    state.activeKey = key;
    notify();
  }

  // Merge a background document without clobbering uncommitted local drafts.
  function applyRemote(document) {
    if (document.version <= state.version) return;
    state.version = document.version;
    state.locales = [...document.locales];
    for (const remote of document.messages) {
      const local = state.messages.get(remote.key);
      if (!local) {
        state.messages.set(remote.key, {
          key: remote.key,
          drafts: { ...remote.messages },
          saved: { ...remote.messages },
          dirty: {},
        });
        continue;
      }
      local.saved = { ...remote.messages };
      for (const [locale, text] of Object.entries(remote.messages)) {
        if (!local.dirty[locale]) local.drafts[locale] = text;
      }
    }
    notify();
  }

  function markCommitted(document) {
    state.version = document.version;
    for (const remote of document.messages) {
      const local = state.messages.get(remote.key);
      if (!local) continue;
      local.saved = { ...remote.messages };
      local.dirty = {};
      local.drafts = { ...remote.messages };
    }
    notify();
  }

  function duplicateMessage(sourceKey, newKey) {
    const src = state.messages.get(sourceKey);
    if (!src || state.messages.has(newKey)) return false;
    // ICU text is copied; paramSets/runtime values are not part of a message.
    state.messages.set(newKey, {
      key: newKey,
      drafts: { ...src.drafts },
      saved: {},
      dirty: Object.fromEntries(Object.keys(src.drafts).map((l) => [l, true])),
    });
    state.activeKey = newKey;
    notify();
    return true;
  }

  function importParamSets(sets) {
    const signature = JSON.stringify(sets);
    if (signature === state.paramSignature) return;
    state.paramSignature = signature;
    state.paramSets = sets.map((set) => ({ name: set.name, params: structuredClone(set.params) }));
    // Cache key includes the serialized params, so unchanged previews stay
    // cached and only affected entries miss and recompute.
    notify();
  }

  function validationFor(key, locale) {
    const msg = state.messages.get(key);
    if (!msg) return { valid: true, diagnostics: [], variables: [] };
    const source = msg.drafts[locale] ?? '';
    const paramNames = Object.keys(state.paramSets[0]?.params ?? {});
    const cacheKey = `${locale}|${JSON.stringify(paramNames)}|${source}`;
    if (state.validationCache.has(cacheKey)) return state.validationCache.get(cacheKey);
    if (state.validationCache.size > 500) state.validationCache.clear();
    const result = validate(source, locale, paramNames);
    state.validationCache.set(cacheKey, result);
    return result;
  }

  function previewFor(key, locale, setIndex) {
    const msg = state.messages.get(key);
    const set = state.paramSets[setIndex];
    if (!msg || !set) return null;
    const source = msg.drafts[locale] ?? '';
    const cacheKey = [
      key, locale, set.name, JSON.stringify(set.params), source,
    ].join('|');
    if (state.previewCache.has(cacheKey)) return state.previewCache.get(cacheKey);
    if (state.previewCache.size > 1000) state.previewCache.clear();
    const result = {
      setName: set.name,
      ...format(source, locale, structuredClone(set.params)),
    };
    state.previewCache.set(cacheKey, result);
    return result;
  }

  function collectChanges() {
    const changes = [];
    for (const msg of state.messages.values()) {
      const messages = {};
      for (const [locale, isDirty] of Object.entries(msg.dirty)) {
        if (isDirty) messages[locale] = msg.drafts[locale];
      }
      if (Object.keys(messages).length) changes.push({ key: msg.key, messages });
    }
    return changes;
  }

  return {
    state,
    subscribe,
    editDraft,
    setDefaultLocale,
    selectLocale,
    selectKey,
    applyRemote,
    markCommitted,
    duplicateMessage,
    importParamSets,
    validationFor,
    previewFor,
    collectChanges,
  };
}
