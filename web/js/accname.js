// accname.js — simplified accessible-name computation for the inspected
// fragment. Resolves aria-labelledby against the element's own root node and
// reports cross-root references (e.g. an id that only exists outside the
// element's shadow root) instead of silently failing.
(function (global) {
  "use strict";

  // Resolve a single id against the element's root first, then every other
  // root we know about (document + open shadow roots). Returns
  // { id, status, element } where status is "ok" | "missing" | "cross-root".
  function resolveIdRef(el, id, doc) {
    const root = el.getRootNode();
    const local = root && typeof root.getElementById === "function"
      ? root.getElementById(id)
      : null;
    if (local) return { id, status: "ok", element: local };

    // Look outside the element's own root: document plus any shadow roots
    // reachable from the document.
    const foreign = findInOtherRoots(id, root, doc);
    if (foreign) return { id, status: "cross-root", element: foreign };
    return { id, status: "missing", element: null };
  }

  function findInOtherRoots(id, ownRoot, doc) {
    if (!doc) return null;
    if (ownRoot !== doc) {
      const inDoc = doc.getElementById(id);
      if (inDoc) return inDoc;
    }
    const walker = doc.createTreeWalker(doc.body || doc.documentElement,
      NodeFilter.SHOW_ELEMENT);
    let node = walker.currentNode;
    while (node) {
      if (node.shadowRoot && node.shadowRoot !== ownRoot) {
        const found = node.shadowRoot.getElementById(id);
        if (found) return found;
      }
      node = walker.nextNode();
    }
    return null;
  }

  function textOf(el) {
    return (el.textContent || "").replace(/\s+/g, " ").trim();
  }

  // Compute the accessible name of el. Returns:
  // { name, source, refs: [{id, status, element}] }
  function computeAccessibleName(el, doc) {
    const refs = [];
    const empty = { name: "", source: "none", refs };

    const labelledby = el.getAttribute("aria-labelledby");
    if (labelledby) {
      const parts = [];
      for (const id of labelledby.trim().split(/\s+/)) {
        const ref = resolveIdRef(el, id, doc);
        refs.push(ref);
        if (ref.status === "ok" && ref.element) parts.push(textOf(ref.element));
      }
      if (parts.length) {
        return { name: parts.join(" ").replace(/\s+/g, " ").trim(), source: "aria-labelledby", refs };
      }
      // Fall through: broken references fall back to other sources.
    }

    const label = el.getAttribute("aria-label");
    if (label && label.trim()) {
      return { name: label.trim(), source: "aria-label", refs };
    }

    const tag = el.tagName ? el.tagName.toLowerCase() : "";
    if (tag === "input" || tag === "textarea" || tag === "select") {
      const fromLabel = nameFromLabelElement(el, doc);
      if (fromLabel) return { name: fromLabel, source: "label", refs };
      const type = (el.getAttribute("type") || "").toLowerCase();
      if (tag === "input" && ["button", "submit", "reset"].includes(type)) {
        const v = el.getAttribute("value");
        if (v && v.trim()) return { name: v.trim(), source: "value", refs };
      }
      const ph = el.getAttribute("placeholder");
      if (ph && ph.trim()) return { name: ph.trim(), source: "placeholder", refs };
    }
    if (tag === "img") {
      const alt = el.getAttribute("alt");
      if (alt !== null) return { name: alt.trim(), source: "alt", refs };
    }
    if (tag === "fieldset") {
      const legend = el.querySelector("legend");
      if (legend && textOf(legend)) {
        return { name: textOf(legend), source: "legend", refs };
      }
    }
    if (tag === "a" || tag === "button" || el.getAttribute("role")) {
      const content = textOf(el);
      if (content) return { name: content, source: "content", refs };
    }
    const title = el.getAttribute("title");
    if (title && title.trim()) {
      return { name: title.trim(), source: "title", refs };
    }
    return empty;
  }

  function nameFromLabelElement(el, doc) {
    if (el.id) {
      const root = el.getRootNode();
      const scope = root && typeof root.querySelector === "function" ? root : doc;
      if (scope) {
        const lab = scope.querySelector(`label[for="${CSS.escape(el.id)}"]`);
        if (lab && textOf(lab)) return textOf(lab);
      }
    }
    const wrapping = el.closest && el.closest("label");
    if (wrapping && textOf(wrapping)) return textOf(wrapping);
    return "";
  }

  const AccName = { computeAccessibleName, resolveIdRef };
  if (typeof module !== "undefined" && module.exports) {
    module.exports = AccName;
  } else {
    global.AccName = AccName;
  }
})(typeof window !== "undefined" ? window : globalThis);
