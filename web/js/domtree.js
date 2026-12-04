// domtree.js — DOM tree view of the inspected fragment.
//
// Selection contract:
//  - Tree rows are keyed by the checker's stable node uid, so re-renders
//    after mutations keep the user's selection and expansion state.
//  - locateUid() scrolls to and flashes a node WITHOUT changing the current
//    tree selection and without touching window.getSelection() — locating an
//    issue never disturbs the user's existing DOM/text selection.
(function (global) {
  "use strict";

  class DomTreeView {
    constructor(container, checker, onSelect) {
      this.container = container;
      this.checker = checker;
      this.onSelect = onSelect || (() => {});
      this.selectedUid = null;
      this.expanded = new Set();
      this.autoExpandDepth = 3;
    }

    select(uid, notify) {
      this.selectedUid = uid;
      this.render();
      if (notify !== false && uid) {
        const el = this.checker.nodeByUid.get(uid);
        if (el) this.onSelect(el, uid);
      }
    }

    // Locate a node (from a diagnostic) while preserving the current
    // selection: the row is revealed and flashed, but selectedUid and the
    // document selection stay untouched.
    locateUid(uid) {
      const el = this.checker.nodeByUid.get(uid);
      if (!el) return;
      // Expand ancestors so the row exists.
      let node = el.parentElement;
      while (node) {
        const id = this.checker.uidOf.get(node);
        if (id) this.expanded.add(id);
        node = node.parentElement;
      }
      this.render();
      const row = this.container.querySelector(`[data-uid="${uid}"]`);
      if (row) {
        row.scrollIntoView({ block: "center" });
        row.classList.add("flash");
        setTimeout(() => row.classList.remove("flash"), 1200);
      }
    }

    render() {
      const scrollTop = this.container.scrollTop;
      this.container.textContent = "";
      const frag = document.createDocumentFragment();
      this.buildRow(this.checker.root, frag, 0);
      this.container.appendChild(frag);
      this.container.scrollTop = scrollTop;
    }

    buildRow(el, parent, depth) {
      if (el.nodeType !== 1) return;
      const uid = this.checker.uid(el);
      const diags = this.checker.diagsByUid.get(uid) || [];
      const row = document.createElement("div");
      row.className = "tree-row";
      row.dataset.uid = uid;
      row.style.paddingLeft = depth * 14 + 4 + "px";
      if (uid === this.selectedUid) row.classList.add("selected");

      const kids = elementChildren(el);
      const toggle = document.createElement("span");
      toggle.className = "toggle";
      if (kids.length) {
        const open = this.expanded.has(uid) || depth < this.autoExpandDepth;
        toggle.textContent = open ? "▾" : "▸";
        toggle.addEventListener("click", (e) => {
          e.stopPropagation();
          if (this.expanded.has(uid)) this.expanded.delete(uid);
          else this.expanded.add(uid);
          this.render();
        });
      } else {
        toggle.textContent = " ";
      }
      row.appendChild(toggle);

      const label = document.createElement("span");
      label.className = "node-label";
      label.textContent = nodeLabel(el, this.checker);
      row.appendChild(label);

      if (diags.length) {
        const badge = document.createElement("span");
        const hasError = diags.some((d) => d.severity === "error");
        badge.className = "badge " + (hasError ? "badge-error" : "badge-warn");
        badge.textContent = String(diags.length);
        badge.title = diags.map((d) => d.message).join("\n");
        row.appendChild(badge);
      }

      row.addEventListener("click", () => this.select(uid));
      parent.appendChild(row);

      const open = this.expanded.has(uid) || depth < this.autoExpandDepth;
      if (open) for (const kid of kids) this.buildRow(kid, parent, depth + 1);
    }
  }

  function elementChildren(el) {
    const out = [...(el.children || [])];
    if (el.shadowRoot) out.push(...el.shadowRoot.children);
    return out;
  }

  function nodeLabel(el, checker) {
    let s = el.tagName.toLowerCase();
    if (el.id) s += "#" + el.id;
    const { role, explicit } = checker.roleOf(el);
    if (role) s += ` [${explicit ? "role=" + role : "implicit " + role}]`;
    return s;
  }

  global.DomTreeView = DomTreeView;
})(typeof window !== "undefined" ? window : globalThis);
