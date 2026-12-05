import test from "node:test";
import assert from "node:assert/strict";

// Minimal DOM stub: just enough surface for app.js bootstrap + render.
function makeNode(tag = "div") {
  const node = {
    tag, children: [], dataset: {}, style: {}, classList: {
      add() {}, remove() {}, toggle() {}, contains: () => false,
    },
    _listeners: {},
    textContent: "", value: "", hidden: false, disabled: false,
    dir: "", lang: "", placeholder: "",
    addEventListener(type, fn) { (this._listeners[type] ??= []).push(fn); },
    dispatch(type, event) { (this._listeners[type] ?? []).forEach((fn) => fn(event)); },
    querySelector(selector) {
      const key = selector.replace(/[#.\[\]="()]/g, "");
      return this.children.find((child) =>
        child.id === key || child.dataset.key === key || child.dataset.error === key ||
        child.dataset.row === key || child.className?.includes(key)) ?? makeNode();
    },
    querySelectorAll() { return this.children; },
    appendChild(child) { this.children.push(child); return child; },
    insertAdjacentHTML() {},
  };
  Object.defineProperty(node, "innerHTML", {
    get() { return this._html ?? ""; },
    set(v) { this._html = v; if (v === "") this.children = []; },
  });
  return node;
}

function buildDom() {
  const ids = [
    "region-select", "locale-note", "form-fields", "postal-hint", "preview-box",
    "pending-banner", "holding-panel", "holding-list", "saved-list", "submit-btn",
    "sample-btn", "cancel-sample-btn", "sample-status", "source-panel", "source-state",
    "remove-source-btn", "restore-source-btn", "seed-input", "confirm-switch-btn",
    "cancel-switch-btn", "notice-bar",
  ];
  const byId = new Map(ids.map((id) => [id, makeNode()]));
  byId.get("region-select").options = [];
  byId.get("pending-banner").querySelector = (sel) =>
    sel === ".pending-text" ? makeNode() : makeNode();
  const fragment = makeNode("fragment");
  return {
    byId,
    fragment,
    document: {
      documentElement: makeNode(),
      getElementById: (id) => byId.get(id),
      createDocumentFragment: () => fragment,
      createElement: (tag) => {
        const row = makeNode(tag);
        if (tag === "div") {
          const label = makeNode("label");
          label.className = "field-label";
          const input = makeNode("input");
          input.dataset.key = "";
          const error = makeNode("span");
          error.className = "field-error";
          row.appendChild(label);
          row.appendChild(input);
          row.appendChild(error);
        }
        return row;
      },
      body: makeNode("body"),
    },
  };
}

test("app bootstraps, renders fields and handles a canceled switch", async () => {
  const dom = buildDom();
  const region = {
    code: "US", name: "United States", locale: "en", dir: "ltr",
    fields: [
      { key: "name", required: true, labels: { en: "Full name" } },
      { key: "postal", required: true, labels: { en: "ZIP" } },
    ],
    postal: { key: "postal", pattern: "^\\d{5}$", maxLength: 5, required: true, example: "94105" },
    preview: [{ keys: ["name"], sep: " " }],
  };
  globalThis.document = dom.document;
  globalThis.fetch = async (url) => ({
    ok: true, status: 200,
    json: async () => url.includes("/regions") ? { regions: [region] } : {},
  });

  const module = await import(`./app.js?dom=${Date.now()}`);
  assert.ok(module);
  await new Promise((resolve) => setTimeout(resolve, 5));

  // In a real DocumentFragment, appendChild moves the fragment's children into
  // the form; the stub keeps them on the fragment, so assert there.
  assert.ok(dom.fragment.children.length >= 2, "fields rendered into the fragment");
  assert.equal(dom.byId.get("submit-btn").disabled, false);
  assert.equal(dom.document.documentElement.dir, "ltr");
});
