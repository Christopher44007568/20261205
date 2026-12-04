// checker.js — incremental ARIA diagnostics engine.
//
// Incremental contract:
//  - Fixing one attribute recomputes only the affected subtree (plus the
//    elements that reference the changed node by id, and the duplicate-name
//    scope it belongs to).
//  - Removing a node invalidates every diagnostic attached to that node's
//    subtree.
//  - "hidden" nodes (hidden attribute / display:none) are excluded from the
//    scan entirely, while nodes with invisible computed styles
//    (visibility:hidden / opacity:0) are still scanned but reported through
//    a separate channel.
(function (global) {
  "use strict";

  const Model = global.AriaModel || require("./aria-model.js");
  const AccName = global.AccName || require("./accname.js");

  let nextUid = 1;

  class AriaChecker {
    constructor(rootEl, doc) {
      this.root = rootEl;
      this.doc = doc || (rootEl && rootEl.ownerDocument);
      this.uidOf = new WeakMap();
      this.nodeByUid = new Map();
      this.diagsByUid = new Map(); // uid -> diag[]
      this.referrers = new Map(); // id -> Set<uid> (elements referencing id)
      this.stats = { scanned: 0, skipped: 0, invisible: 0, errors: 0, warnings: 0 };
    }

    uid(el) {
      let id = this.uidOf.get(el);
      if (!id) {
        id = "n" + nextUid++;
        this.uidOf.set(el, id);
        this.nodeByUid.set(id, el);
      }
      return id;
    }

    allDiagnostics() {
      const out = [];
      for (const list of this.diagsByUid.values()) out.push(...list);
      return out;
    }

    // ---- visibility -----------------------------------------------------

    // "hidden"  -> excluded from the accessibility tree (hidden attr,
    //              display:none, aria-hidden="true")
    // "invisible" -> rendered but not visibly perceivable
    //              (visibility:hidden/collapse, opacity:0)
    // "visible" -> normal
    visibilityOf(el) {
      if (el.hasAttribute("hidden")) return "hidden";
      if (el.getAttribute("aria-hidden") === "true") return "hidden";
      const view = el.ownerDocument.defaultView;
      if (!view || typeof view.getComputedStyle !== "function") return "visible";
      const cs = view.getComputedStyle(el);
      if (cs.display === "none") return "hidden";
      if (cs.visibility === "hidden" || cs.visibility === "collapse") return "invisible";
      if (Number(cs.opacity) === 0) return "invisible";
      return "visible";
    }

    isFocusable(el) {
      const tag = el.tagName ? el.tagName.toLowerCase() : "";
      if (el.hasAttribute("tabindex")) return el.getAttribute("tabindex") !== "-1";
      if (["button", "select", "textarea"].includes(tag)) return !el.disabled;
      if (tag === "input") return el.type !== "hidden" && !el.disabled;
      if (tag === "a" || tag === "area") return el.hasAttribute("href");
      return false;
    }

    roleOf(el) {
      const explicit = (el.getAttribute("role") || "").trim().split(/\s+/)[0];
      if (explicit) return { role: explicit, explicit: true };
      const role = Model.implicitRole(
        el.tagName ? el.tagName.toLowerCase() : "",
        el.getAttribute("type"),
        el.hasAttribute("href"));
      return { role, explicit: false };
    }

    // ---- scanning -------------------------------------------------------

    scanAll() {
      this.diagsByUid.clear();
      this.referrers.clear();
      this.stats = { scanned: 0, skipped: 0, invisible: 0, errors: 0, warnings: 0 };
      this.scanSubtree(this.root);
      this.recomputeDuplicates(this.root);
      return { diagnostics: this.allDiagnostics(), stats: this.stats };
    }

    // Rescan one element and its descendants, replacing their diagnostics.
    scanSubtree(el) {
      this.clearSubtree(el);
      this.walkAndCheck(el, "visible");
    }

    clearSubtree(el) {
      const toClear = [];
      const walk = (node) => {
        toClear.push(node);
        for (const child of node.children || []) walk(child);
        if (node.shadowRoot) walk(node.shadowRoot);
      };
      walk(el);
      for (const node of toClear) {
        const id = this.uidOf.get(node);
        if (!id) continue;
        this.diagsByUid.delete(id);
        for (const [refId, set] of this.referrers) {
          set.delete(id);
          if (!set.size) this.referrers.delete(refId);
        }
      }
    }

    // Remove every diagnostic and registry entry for a detached subtree.
    invalidateSubtree(el) {
      const walk = (node) => {
        const id = this.uidOf.get(node);
        if (id) {
          this.diagsByUid.delete(id);
          this.nodeByUid.delete(id);
          for (const [refId, set] of this.referrers) {
            set.delete(id);
            if (!set.size) this.referrers.delete(refId);
          }
        }
        for (const child of node.children || []) walk(child);
        if (node.shadowRoot) walk(node.shadowRoot);
      };
      walk(el);
    }

    walkAndCheck(el, inheritedVis) {
      if (el.nodeType !== 1) return;
      let vis = inheritedVis;
      if (vis === "visible") vis = this.visibilityOf(el);
      if (vis === "hidden") {
        // Hidden nodes are excluded: no diagnostics, children skipped.
        this.stats.skipped++;
        return;
      }
      if (vis === "invisible") this.stats.invisible++;
      this.stats.scanned++;
      this.checkElement(el, vis);
      for (const child of el.children) this.walkAndCheck(child, vis);
      if (el.shadowRoot) {
        for (const child of el.shadowRoot.children) this.walkAndCheck(child, vis);
      }
    }

    report(el, severity, category, code, message, extra) {
      const id = this.uid(el);
      const diag = Object.assign({
        uid: id, severity, category, code, message,
        selector: describeSelector(el),
      }, extra || {});
      if (!this.diagsByUid.has(id)) this.diagsByUid.set(id, []);
      this.diagsByUid.get(id).push(diag);
      if (severity === "error") this.stats.errors++;
      else this.stats.warnings++;
      return diag;
    }

    checkElement(el, vis) {
      const { role, explicit } = this.roleOf(el);
      const invisible = vis === "invisible";
      const ctx = { invisible };

      if (explicit && !Model.knownRole(explicit)) {
        this.report(el, "error", "invalid-attr", "unknown-role",
          `unknown role "${explicit}"`, ctx);
      }

      this.checkAttributes(el, role, ctx);
      this.checkReferences(el, ctx);
      if (role) {
        this.checkName(el, role, ctx);
        this.checkStructure(el, role, ctx);
      }
      if (invisible && this.isFocusable(el)) {
        this.report(el, "warning", "visibility", "invisible-focusable",
          "focusable element is invisible via computed style " +
          "(visibility/opacity) but remains in the tab order", ctx);
      }
    }

    checkAttributes(el, role, ctx) {
      for (const attr of el.getAttributeNames()) {
        if (!attr.startsWith("aria-")) continue;
        const value = el.getAttribute(attr);
        if (role && !Model.isValidAttrForRole(role, attr)) {
          this.report(el, "error", "invalid-attr", "attr-not-allowed",
            `${attr} is not supported on role "${role}"`, ctx);
        }
        const valueError = Model.validateAttrValue(attr, value);
        if (valueError) {
          this.report(el, "error", "invalid-attr", "attr-value", valueError, ctx);
        }
        if (attr === "aria-hidden" && value === "true" && this.isFocusable(el)) {
          this.report(el, "error", "invalid-attr", "aria-hidden-focusable",
            "aria-hidden=\"true\" on a focusable element", ctx);
        }
        if ((attr === "aria-label" || attr === "aria-labelledby") &&
            role && Model.isNameProhibited(role)) {
          this.report(el, "warning", "invalid-attr", "name-prohibited",
            `${attr} is prohibited on role "${role}"`, ctx);
        }
      }
    }

    checkReferences(el, ctx) {
      const uid = this.uid(el);
      const checkId = (attr, id) => {
        let set = this.referrers.get(id);
        if (!set) this.referrers.set(id, (set = new Set()));
        set.add(uid);
        const ref = AccName.resolveIdRef(el, id, this.doc);
        if (ref.status === "missing") {
          this.report(el, "error", "reference", "missing-ref",
            `${attr} references missing id "${id}"`, ctx);
        } else if (ref.status === "cross-root") {
          this.report(el, "warning", "reference", "cross-root-ref",
            `${attr} references id "${id}" across a shadow/document root ` +
            "boundary; the reference does not resolve", ctx);
        }
      };
      for (const attr of el.getAttributeNames()) {
        const value = el.getAttribute(attr);
        if (Model.IDREF_ATTRS.has(attr)) {
          if (value.trim()) checkId(attr, value.trim());
        } else if (Model.IDREF_LIST_ATTRS.has(attr)) {
          for (const id of value.trim().split(/\s+/).filter(Boolean)) {
            checkId(attr, id);
          }
        }
      }
    }

    checkName(el, role, ctx) {
      const acc = AccName.computeAccessibleName(el, this.doc);
      if (Model.isNameRequired(role) && !acc.name) {
        this.report(el, "error", "missing-name", "name-required",
          `role "${role}" requires an accessible name`, ctx);
      }
      if (role === "region" && !acc.name) {
        this.report(el, "warning", "missing-name", "region-name",
          "role \"region\" should have an accessible name", ctx);
      }
    }

    checkStructure(el, role, ctx) {
      const required = Model.REQUIRED_CONTEXT[role];
      if (required) {
        const match = this.ancestorRoles(el).find((r) => required.includes(r));
        if (!match) {
          this.report(el, "error", "role-structure", "missing-context",
            `role "${role}" must be contained by ${required.join(" or ")}`, ctx);
        }
      }
      const owned = Model.REQUIRED_OWNED[role];
      if (owned) {
        const found = this.descendantRoles(el);
        if (!owned.some((r) => found.has(r))) {
          this.report(el, "warning", "role-structure", "missing-owned",
            `role "${role}" should own at least one of: ${owned.join(", ")}`, ctx);
        }
      }
    }

    ancestorRoles(el) {
      const roles = [];
      let node = el.parentElement ||
        (el.getRootNode && el.getRootNode().host) || null;
      while (node && node !== this.root.parentElement) {
        const { role } = this.roleOf(node);
        if (role && role !== "none" && role !== "presentation" &&
            role !== "generic") {
          roles.push(role);
        }
        const root = node.getRootNode && node.getRootNode();
        node = node.parentElement || (root && root.host) || null;
      }
      return roles;
    }

    descendantRoles(el) {
      const roles = new Set();
      const walk = (node) => {
        for (const child of node.children || []) {
          const { role } = this.roleOf(child);
          if (role) roles.add(role);
          walk(child);
        }
        if (node.shadowRoot) walk(node.shadowRoot);
      };
      walk(el);
      return roles;
    }

    // ---- duplicate accessible names -------------------------------------

    // The scope a duplicate-name group is computed in: the nearest landmark
    // or form ancestor, otherwise the fragment root.
    duplicateScopeOf(el) {
      // A landmark's own duplicate group lives in its parent scope, so start
      // the search above the element when it is itself a landmark.
      const own = this.roleOf(el).role;
      let node = own && Model.isLandmark(own) ? parentOf(el) : el;
      while (node && node !== this.root) {
        const { role } = this.roleOf(node);
        if (role && (Model.isLandmark(role) || role === "form")) return node;
        node = parentOf(node);
      }
      return this.root;
    }

    recomputeDuplicates(scope) {
      // Drop previous duplicate diagnostics, but only for nodes inside the
      // affected scope — duplicates elsewhere stay untouched.
      const inScope = new Set();
      const mark = (node) => {
        const id = this.uidOf.get(node);
        if (id) inScope.add(id);
        for (const child of node.children || []) mark(child);
        if (node.shadowRoot) {
          for (const child of node.shadowRoot.children) mark(child);
        }
      };
      mark(scope);
      for (const [uid, list] of this.diagsByUid) {
        if (!inScope.has(uid)) continue;
        const kept = list.filter((d) => d.category !== "duplicate-name");
        if (kept.length !== list.length) {
          const removed = list.length - kept.length;
          this.stats.warnings -= removed;
          if (kept.length) this.diagsByUid.set(uid, kept);
          else this.diagsByUid.delete(uid);
        }
      }

      const groups = new Map(); // key -> [{el, name}]
      const visit = (el, vis) => {
        if (el.nodeType !== 1) return;
        let v = vis;
        if (v === "visible") v = this.visibilityOf(el);
        if (v === "hidden") return;
        const { role } = this.roleOf(el);
        if (role && (Model.isLandmark(role) || Model.isNameRequired(role))) {
          const acc = AccName.computeAccessibleName(el, this.doc);
          if (acc.name) {
            const key = role + "|" + acc.name.toLowerCase();
            if (!groups.has(key)) groups.set(key, []);
            groups.get(key).push({ el, name: acc.name });
          }
        }
        for (const child of el.children || []) visit(child, v);
        if (el.shadowRoot) {
          for (const child of el.shadowRoot.children) visit(child, v);
        }
      };
      visit(scope, "visible");

      for (const [key, members] of groups) {
        if (members.length < 2) continue;
        const role = key.split("|")[0];
        for (const { el, name } of members) {
          this.report(el, "warning", "duplicate-name", "duplicate-name",
            `${members.length} elements with role "${role}" share the ` +
            `accessible name "${name}" in this scope`,
            { groupSize: members.length });
        }
      }
    }

    // ---- incremental updates --------------------------------------------

    applyMutations(mutations) {
      const dirty = new Set();
      const scopes = new Set();
      let removedAny = false;

      for (const m of mutations) {
        if (m.type === "attributes") {
          const target = m.target;
          if (!target.isConnected) continue;
          dirty.add(target);
          scopes.add(this.duplicateScopeOf(target));
          this.markReferrers(dirty, target.id);
          if (m.attributeName === "id" && m.oldValue) {
            this.markReferrers(dirty, m.oldValue);
          }
        } else if (m.type === "characterData") {
          const parent = m.target.parentElement;
          if (parent && parent.isConnected) {
            dirty.add(parent);
            scopes.add(this.duplicateScopeOf(parent));
            this.markReferrers(dirty, parent.id);
          }
        } else if (m.type === "childList") {
          for (const node of m.removedNodes) {
            if (node.nodeType === 1) {
              this.invalidateSubtree(node);
              removedAny = true;
            }
          }
          for (const node of m.addedNodes) {
            if (node.nodeType === 1) dirty.add(node);
          }
          if ((m.addedNodes.length || m.removedNodes.length) &&
              m.target && m.target.isConnected) {
            const el = m.target.nodeType === 1
              ? m.target : m.target.parentElement;
            if (el) {
              dirty.add(el);
              scopes.add(this.duplicateScopeOf(el));
            }
          }
        }
      }

      const minimal = [...dirty].filter((el) => {
        let p = el.parentElement;
        while (p) {
          if (dirty.has(p)) return false;
          p = p.parentElement;
        }
        return true;
      });
      for (const el of minimal) this.scanSubtree(el);
      for (const scope of scopes) {
        if (scope.isConnected) this.recomputeDuplicates(scope);
      }
      return {
        diagnostics: this.allDiagnostics(),
        stats: this.stats,
        changed: minimal.length > 0 || removedAny,
      };
    }

    markReferrers(dirty, id) {
      if (!id) return;
      const set = this.referrers.get(id);
      if (!set) return;
      for (const uid of set) {
        const el = this.nodeByUid.get(uid);
        if (el && el.isConnected) dirty.add(el);
      }
    }

    // ---- computed relations for the details panel ------------------------

    relationsFor(el) {
      const { role, explicit } = this.roleOf(el);
      const acc = AccName.computeAccessibleName(el, this.doc);
      const vis = this.visibilityOf(el);
      const describedby = (el.getAttribute("aria-describedby") || "")
        .trim().split(/\s+/).filter(Boolean)
        .map((id) => AccName.resolveIdRef(el, id, this.doc));
      const ownedExpected = Model.REQUIRED_OWNED[role] || [];
      const ownedActual = ownedExpected.length
        ? [...this.descendantRoles(el)].filter((r) => ownedExpected.includes(r))
        : [];
      const contextExpected = Model.REQUIRED_CONTEXT[role] || [];
      const ancestors = this.ancestorRoles(el);
      return {
        uid: this.uid(el),
        role, explicit,
        name: acc.name, nameSource: acc.source, nameRefs: acc.refs,
        describedby,
        visibility: vis,
        focusable: this.isFocusable(el),
        ownedExpected, ownedActual,
        contextExpected,
        contextMatched: ancestors.find((r) => contextExpected.includes(r)) || null,
        ancestorRoles: ancestors,
        diagnostics: this.diagsByUid.get(this.uid(el)) || [],
      };
    }
  }

  function describeSelector(el) {
    const parts = [];
    let node = el;
    while (node && node.nodeType === 1 && parts.length < 5) {
      let part = node.tagName.toLowerCase();
      if (node.id) part += "#" + node.id;
      else if (node.classList && node.classList.length) {
        part += "." + [...node.classList].slice(0, 2).join(".");
      }
      parts.unshift(part);
      node = node.parentElement;
    }
    return parts.join(" > ");
  }

  function parentOf(el) {
    if (el.parentElement) return el.parentElement;
    const root = el.getRootNode && el.getRootNode();
    return (root && root.host) || null;
  }

  const api = { AriaChecker };
  if (typeof module !== "undefined" && module.exports) {
    module.exports = api;
  } else {
    global.AriaChecker = AriaChecker;
  }
})(typeof window !== "undefined" ? window : globalThis);
