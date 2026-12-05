// Central application state. Confirmed addresses are appended to an immutable
// history and are never overwritten by later edits, switches, or samples.

export function createStore(initialFormat) {
  const state = {
    regions: [],
    regionCode: initialFormat.code,
    regionFormat: initialFormat,
    locale: initialFormat.locale,
    values: {},
    holding: {},
    pending: null,
    saved: [],
    sampleMeta: null,
    notice: null,
    lastChangedKeys: null,
  };
  const listeners = new Set();

  function emit(patch) {
    if (patch) Object.assign(state, patch);
    for (const listener of listeners) listener(state);
  }

  return {
    state,
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    setRegions(regions) {
      state.regions = regions;
      emit();
    },
    setField(key, value) {
      state.values = { ...state.values, [key]: value };
      emit({ lastChangedKeys: [key] });
    },
    setNotice(notice) {
      emit({ notice, lastChangedKeys: null });
    },
    setSampleMeta(sampleMeta) {
      emit({ sampleMeta, lastChangedKeys: null });
    },
    patch(partial) {
      emit({ lastChangedKeys: null, ...partial });
    },
    saveAddress(entry) {
      state.saved = [...state.saved, Object.freeze({ ...entry, at: new Date().toISOString() })];
      emit({ lastChangedKeys: null });
    },
  };
}
