// Behavior tests for the incremental ARIA checker, run under jsdom.
const { test } = require("node:test");
const assert = require("node:assert/strict");
const { JSDOM } = require("jsdom");

const Model = require("../web/js/aria-model.js");

const HTML = `<!DOCTYPE html><html><head><style>
  .ghost { visibility: hidden; }
  .zero { opacity: 0; }
  </style></head><body>
  <div id="fragment-root">
    <nav aria-label="主导航"><a href="#a">首页</a></nav>
    <nav aria-label="主导航"><a href="#b">归档</a></nav>
    <div role="listitem" id="orphan">游离列表项</div>
    <ul id="empty-list"></ul>
    <button id="no-name"></button>
    <div role="checkbox" aria-checked="yes" id="fixme">修我</div>
    <span role="generic" aria-label="不允许" id="generic-named">x</span>
    <div role="button" aria-checked="true" id="bad-attr">y</div>
    <span id="ext-label">外部标签</span>
    <div role="textbox" aria-labelledby="no-such-id" id="missing-ref">z</div>
    <x-widget id="widget"></x-widget>
    <section hidden>
      <div role="checkbox" aria-checked="maybe" id="hidden-bad">隐藏</div>
    </section>
    <button class="ghost" id="ghost-btn">幽灵</button>
    <div id="dyn-list" role="list">
      <div role="listitem" id="dyn-1">动态 1</div>
    </div>
  </div>
  </body></html>`;

function setup() {
  const dom = new JSDOM(HTML, { url: "http://localhost/" });
  const { window } = dom;
  globalThis.NodeFilter = window.NodeFilter;
  globalThis.CSS = window.CSS;
  const doc = window.document;
  const host = doc.getElementById("widget");
  const shadow = host.attachShadow({ mode: "open" });
  shadow.innerHTML =
    '<div role="textbox" id="shadow-box" aria-labelledby="ext-label">s</div>';
  const { AriaChecker } = require("../web/js/checker.js");
  const root = doc.getElementById("fragment-root");
  const checker = new AriaChecker(root, doc);
  return { window, doc, checker, root };
}

function codes(checker) {
  return checker.allDiagnostics().map((d) => d.code);
}

test("model: attribute/role validity and value checks", () => {
  assert.equal(Model.isValidAttrForRole("button", "aria-checked"), false);
  assert.equal(Model.isValidAttrForRole("checkbox", "aria-checked"), true);
  assert.equal(Model.isValidAttrForRole("button", "aria-label"), true);
  assert.ok(Model.validateAttrValue("aria-checked", "yes"));
  assert.equal(Model.validateAttrValue("aria-checked", "mixed"), null);
  assert.ok(Model.validateAttrValue("aria-valuenow", "abc"));
  assert.equal(Model.validateAttrValue("aria-valuenow", "3"), null);
  assert.equal(Model.implicitRole("input", "checkbox"), "checkbox");
  assert.equal(Model.implicitRole("a", null, true), "link");
});

test("scan finds all diagnostic categories", () => {
  const { checker } = setup();
  checker.scanAll();
  const found = new Set(codes(checker));
  for (const code of [
    "duplicate-name", "missing-context", "missing-owned", "name-required",
    "attr-value", "attr-not-allowed", "name-prohibited", "missing-ref",
    "cross-root-ref", "invisible-focusable",
  ]) {
    assert.ok(found.has(code), `expected diagnostic code ${code}`);
  }
});

test("hidden subtree is excluded, invisible style tracked separately", () => {
  const { checker, doc } = setup();
  checker.scanAll();
  const hiddenBad = checker.uidOf.get(doc.getElementById("hidden-bad"));
  assert.equal(hiddenBad && checker.diagsByUid.get(hiddenBad), undefined,
    "hidden node must not carry diagnostics");
  const ghost = checker.uidOf.get(doc.getElementById("ghost-btn"));
  const ghostDiags = checker.diagsByUid.get(ghost) || [];
  assert.ok(ghostDiags.some((d) => d.code === "invisible-focusable"));
  assert.ok(ghostDiags.every((d) => d.invisible));
  assert.ok(checker.stats.skipped >= 1);
  assert.ok(checker.stats.invisible >= 1);
});

test("fixing one attribute recomputes only the related subtree", () => {
  const { checker, doc } = setup();
  checker.scanAll();
  const before = checker.allDiagnostics().length;
  const orphanUid = checker.uidOf.get(doc.getElementById("orphan"));
  const orphanDiagsBefore = checker.diagsByUid.get(orphanUid);

  const fixme = doc.getElementById("fixme");
  fixme.setAttribute("aria-checked", "mixed");
  checker.applyMutations([{
    type: "attributes", target: fixme,
    attributeName: "aria-checked", oldValue: "yes",
  }]);

  const fixmeUid = checker.uidOf.get(fixme);
  const fixmeCodes = (checker.diagsByUid.get(fixmeUid) || []).map((d) => d.code);
  assert.ok(!fixmeCodes.includes("attr-value"), "fixed attribute must clear");
  // Unrelated node diagnostics were not recomputed (same array identity).
  assert.equal(checker.diagsByUid.get(orphanUid), orphanDiagsBefore);
  assert.ok(checker.allDiagnostics().length < before);
});

test("removing a node invalidates its diagnostics", () => {
  const { checker, doc } = setup();
  checker.scanAll();
  const orphan = doc.getElementById("orphan");
  const orphanUid = checker.uidOf.get(orphan);
  assert.ok(checker.diagsByUid.get(orphanUid).length > 0);

  orphan.remove();
  checker.applyMutations([{
    type: "childList", target: doc.getElementById("fragment-root"),
    addedNodes: [], removedNodes: [orphan],
  }]);
  assert.equal(checker.diagsByUid.get(orphanUid), undefined);
  assert.equal(checker.nodeByUid.get(orphanUid), undefined);
  assert.ok(checker.allDiagnostics().every((d) => d.uid !== orphanUid));
});

test("adding a node scans only the new subtree", () => {
  const { checker, doc } = setup();
  checker.scanAll();
  const list = doc.getElementById("dyn-list");
  const item = doc.createElement("div");
  item.setAttribute("role", "option"); // wrong child of list
  list.appendChild(item);
  const result = checker.applyMutations([{
    type: "childList", target: list,
    addedNodes: [item], removedNodes: [],
  }]);
  assert.ok(result.changed);
  const uid = checker.uidOf.get(item);
  const itemCodes = (checker.diagsByUid.get(uid) || []).map((d) => d.code);
  assert.ok(itemCodes.includes("missing-context"));
});

test("id change re-resolves referrers across roots", () => {
  const { checker, doc } = setup();
  checker.scanAll();
  const label = doc.getElementById("ext-label");
  label.id = "renamed-label";
  checker.applyMutations([{
    type: "attributes", target: label,
    attributeName: "id", oldValue: "ext-label",
  }]);
  const shadowBox = doc.getElementById("widget").shadowRoot
    .getElementById("shadow-box");
  const uid = checker.uidOf.get(shadowBox);
  const refDiags = (checker.diagsByUid.get(uid) || [])
    .filter((d) => d.category === "reference");
  assert.ok(refDiags.some((d) => d.code === "missing-ref"),
    "renaming the target id must surface a missing reference on the referrer");
});

test("relationsFor reports computed accessible relations", () => {
  const { checker, doc } = setup();
  checker.scanAll();
  const rel = checker.relationsFor(doc.getElementById("orphan"));
  assert.equal(rel.role, "listitem");
  assert.deepEqual(rel.contextExpected, ["list", "group"]);
  assert.equal(rel.contextMatched, null);
  const nav = checker.relationsFor(doc.querySelector("nav"));
  assert.equal(nav.name, "主导航");
  assert.equal(nav.nameSource, "aria-label");
});

test("duplicate landmark names clear after renaming one", () => {
  const { checker, doc } = setup();
  checker.scanAll();
  const navs = doc.querySelectorAll("nav");
  const dupBefore = checker.allDiagnostics()
    .filter((d) => d.code === "duplicate-name");
  assert.equal(dupBefore.length, 2);

  navs[1].setAttribute("aria-label", "页脚导航");
  checker.applyMutations([{
    type: "attributes", target: navs[1],
    attributeName: "aria-label", oldValue: "主导航",
  }]);
  const dupAfter = checker.allDiagnostics()
    .filter((d) => d.code === "duplicate-name");
  assert.equal(dupAfter.length, 0, "renaming one landmark must clear the group");
});
