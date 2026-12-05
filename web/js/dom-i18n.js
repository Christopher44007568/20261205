// Tiny, dependency-free i18n DOM renderer. It only touches elements explicitly
// bound with data-i18n* attributes; form values (including the page draft
// textarea) are never read or overwritten.

export function interpolate(template, params) {
  return String(template ?? "").replace(/\{(\w+)\}/g, (match, name) =>
    params && Object.prototype.hasOwnProperty.call(params, name) ? String(params[name]) : match,
  );
}

// renderTranslations applies dict to root and returns update stats. Missing
// keys leave the element's existing content untouched (no blanking, no key
// leakage into the visible UI).
export function renderTranslations(root, dict) {
  const stats = { updated: 0, missing: [], placeholders: 0, titles: 0, aria: 0 };
  if (!root || typeof root.querySelectorAll !== "function") return stats;

  root.querySelectorAll("[data-i18n]").forEach((el) => {
    const key = el.getAttribute("data-i18n");
    if (key && Object.prototype.hasOwnProperty.call(dict || {}, key) && dict[key] != null) {
      el.textContent = String(dict[key]);
      stats.updated++;
    } else if (key) {
      stats.missing.push(key);
    }
  });

  root.querySelectorAll("[data-i18n-ph]").forEach((el) => {
    const key = el.getAttribute("data-i18n-ph");
    if (key && dict && dict[key] != null) {
      el.setAttribute("placeholder", String(dict[key]));
      stats.placeholders++;
    }
  });

  root.querySelectorAll("[data-i18n-title]").forEach((el) => {
    const key = el.getAttribute("data-i18n-title");
    if (key && dict && dict[key] != null) {
      el.setAttribute("title", String(dict[key]));
      stats.titles++;
    }
  });

  root.querySelectorAll("[data-i18n-aria]").forEach((el) => {
    const key = el.getAttribute("data-i18n-aria");
    if (key && dict && dict[key] != null) {
      el.setAttribute("aria-label", String(dict[key]));
      stats.aria++;
    }
  });

  return stats;
}

// draftStore is the page draft: independent of locale snapshots. Language /
// version switches and retries never call clear().
export function createDraftStore(textarea, storageKey = "langpack:draft") {
  let persisted = "";
  try {
    persisted = globalThis.localStorage?.getItem(storageKey) ?? "";
  } catch {
    persisted = "";
  }
  if (textarea && persisted) textarea.value = persisted;

  return {
    get value() {
      return textarea ? textarea.value : persisted;
    },
    set(value) {
      persisted = value;
      if (textarea) textarea.value = value;
      try {
        globalThis.localStorage?.setItem(storageKey, value);
      } catch {
        // storage unavailable (private mode / node): in-memory only
      }
    },
    clear() {
      this.set("");
    },
    bind(onChange) {
      if (!textarea) return () => {};
      const handler = () => {
        this.set(textarea.value);
        onChange?.(textarea.value);
      };
      textarea.addEventListener("input", handler);
      return () => textarea.removeEventListener("input", handler);
    },
  };
}
