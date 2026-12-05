export const STORAGE_KEY = "locale-match-explainer:v1";

export const FACTOR_KEYS = ["accent", "case", "wordOrder", "prefix", "alias"];
export const LOCALE_CODES = ["en-US", "fr-FR", "de-DE", "pt-BR", "es-ES"];

export const DEFAULT_FILTERS = Object.freeze({
  accent: true,
  case: true,
  wordOrder: true,
  prefix: true,
  alias: true,
});

export const DEFAULT_STATE = Object.freeze({
  query: "Cafe",
  locale: "fr-FR",
  filters: DEFAULT_FILTERS,
  selectedId: null,
  focusFactor: "accent",
  drafts: {},
  mergeLog: [],
  lastMerge: null,
});

function clone(value) {
  return JSON.parse(JSON.stringify(value));
}

function normalizeFilters(raw) {
  const filters = { ...DEFAULT_FILTERS };
  if (!raw || typeof raw !== "object") {
    return filters;
  }
  for (const key of FACTOR_KEYS) {
    if (typeof raw[key] === "boolean") {
      filters[key] = raw[key];
    }
  }
  return filters;
}

function normalizeDrafts(raw) {
  const drafts = {};
  if (!raw || typeof raw !== "object") {
    return drafts;
  }
  for (const [key, value] of Object.entries(raw)) {
    if (typeof key !== "string" || typeof value !== "string") {
      continue;
    }
    drafts[key.slice(0, 160)] = value.slice(0, 5000);
  }
  return drafts;
}

function normalizeMergeLog(raw) {
  if (!Array.isArray(raw)) {
    return [];
  }
  return raw
    .filter((item) => item && typeof item === "object")
    .slice(0, 8)
    .map((item) => ({
      mergeId: String(item.mergeId || ""),
      kind: item.kind === "condition" ? "condition" : "object",
      recordId: String(item.recordId || ""),
      locale: String(item.locale || ""),
      previousRevision: Number(item.previousRevision) || 0,
      newRevision: Number(item.newRevision) || 0,
      preservedDraft: Boolean(item.preservedDraft),
      at: Number(item.at) || 0,
    }));
}

function sanitize(raw) {
  if (!raw || typeof raw !== "object") {
    return clone(DEFAULT_STATE);
  }
  const state = clone(DEFAULT_STATE);
  if (typeof raw.query === "string") {
    state.query = raw.query.slice(0, 80);
  }
  if (typeof raw.locale === "string" && LOCALE_CODES.includes(raw.locale)) {
    state.locale = raw.locale;
  }
  state.filters = normalizeFilters(raw.filters);
  state.selectedId = typeof raw.selectedId === "string" ? raw.selectedId : null;
  state.focusFactor = FACTOR_KEYS.includes(raw.focusFactor) ? raw.focusFactor : "accent";
  state.drafts = normalizeDrafts(raw.drafts);
  state.mergeLog = normalizeMergeLog(raw.mergeLog);
  state.lastMerge = raw.lastMerge && typeof raw.lastMerge === "object"
    ? normalizeMergeLog([raw.lastMerge])[0] || null
    : null;
  return state;
}

export function draftKey(recordId, locale) {
  return `${locale || "fr-FR"}:${recordId || ""}`;
}

export function createStore(storage, options = {}) {
  const listeners = new Set();
  let state = clone(DEFAULT_STATE);

  if (storage && typeof storage.getItem === "function") {
    try {
      const saved = storage.getItem(STORAGE_KEY);
      if (saved) {
        state = sanitize(JSON.parse(saved));
      }
    } catch {
      state = clone(DEFAULT_STATE);
    }
  }

  function persist() {
    if (!storage || typeof storage.setItem !== "function") {
      return;
    }
    try {
      storage.setItem(STORAGE_KEY, JSON.stringify(state));
    } catch {
      // A full or disabled storage must not break the interactive session.
    }
  }

  function emit(reason) {
    persist();
    for (const listener of listeners) {
      listener(state, reason);
    }
  }

  function update(reason, mutator) {
    const result = mutator(state);
    emit(reason);
    return result;
  }

  return {
    snapshot() {
      return clone(state);
    },
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    setQuery(query) {
      update("query", (next) => {
        next.query = String(query || "").slice(0, 80);
      });
    },
    setLocale(locale) {
      update("locale", (next) => {
        next.locale = String(locale || "fr-FR");
      });
    },
    setFilter(key, enabled) {
      if (!FACTOR_KEYS.includes(key)) {
        return;
      }
      update("filter", (next) => {
        next.filters[key] = Boolean(enabled);
      });
    },
    toggleFilter(key) {
      if (!FACTOR_KEYS.includes(key)) {
        return false;
      }
      return update("filter", (next) => {
        next.filters[key] = !next.filters[key];
        return next.filters[key];
      });
    },
    resetFilters() {
      update("filters-reset", (next) => {
        next.filters = { ...DEFAULT_FILTERS };
      });
    },
    select(recordId) {
      update("select", (next) => {
        next.selectedId = recordId || null;
      });
    },
    focusFactor(key) {
      if (!FACTOR_KEYS.includes(key)) {
        return;
      }
      update("explanation-focus", (next) => {
        next.focusFactor = key;
      });
    },
    getDraft(recordId, locale = state.locale) {
      return state.drafts[draftKey(recordId, locale)] || "";
    },
    setDraft(recordId, locale, value) {
      update("draft", (next) => {
        next.drafts[draftKey(recordId, locale)] = String(value || "").slice(0, 5000);
      });
    },
    clearDraft(recordId, locale = state.locale) {
      update("draft-clear", (next) => {
        delete next.drafts[draftKey(recordId, locale)];
      });
    },
    applyMerge(merge) {
      return update("merge", (next) => {
        const key = draftKey(merge.recordId, merge.locale);
        const draft = next.drafts[key] || "";
        const entry = {
          mergeId: String(merge.mergeId || ""),
          kind: merge.kind === "condition" ? "condition" : "object",
          recordId: String(merge.recordId || ""),
          locale: String(merge.locale || ""),
          previousRevision: Number(merge.previousRevision) || 0,
          newRevision: Number(merge.newRevision) || 0,
          preservedDraft: Boolean(draft.trim()),
          at: Date.now(),
        };
        next.lastMerge = entry;
        next.mergeLog = [entry, ...next.mergeLog].slice(0, 8);
        return {
          preservedDraft: entry.preservedDraft,
          draft: next.drafts[key] || "",
          key,
        };
      });
    },
    clearMergeLog() {
      update("merge-log-clear", (next) => {
        next.mergeLog = [];
        next.lastMerge = null;
      });
    },
  };
}
