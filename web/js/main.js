// main.js — wires the checker, DOM tree, diagnostics list, details panel and
// the Go mock API together.
(function () {
  "use strict";

  const frame = document.getElementById("fragment-frame");
  const treeEl = document.getElementById("dom-tree");
  const diagEl = document.getElementById("diagnostics");
  const detailEl = document.getElementById("details");
  const statsEl = document.getElementById("stats");
  const apiLogEl = document.getElementById("api-log");

  let checker = null;
  let tree = null;
  let observer = null;
  let session = null;

  frame.addEventListener("load", initInspection);

  function initInspection() {
    const doc = frame.contentDocument;
    const root = doc.getElementById("fragment-root") || doc.body;
    if (observer) observer.disconnect();
    checker = new AriaChecker(root, doc);
    checker.scanAll();
    tree = new DomTreeView(treeEl, checker, onTreeSelect);
    tree.render();
    renderDiagnostics();
    renderStats();

    observer = new MutationObserver((mutations) => {
      checker.applyMutations(mutations);
      tree.render();
      renderDiagnostics();
      renderStats();
    });
    observer.observe(root, {
      subtree: true, childList: true, attributes: true,
      attributeOldValue: true, characterData: true,
    });
    log("fragment loaded; initial scan complete");
  }

  // ---- rendering ---------------------------------------------------------

  function renderStats() {
    const s = checker.stats;
    statsEl.textContent =
      `scanned ${s.scanned} · hidden/skipped ${s.skipped} · ` +
      `invisible-style ${s.invisible} · errors ${s.errors} · warnings ${s.warnings}`;
  }

  function renderDiagnostics() {
    diagEl.textContent = "";
    const diags = checker.allDiagnostics().sort((a, b) =>
      a.severity === b.severity ? 0 : a.severity === "error" ? -1 : 1);
    if (!diags.length) {
      const p = document.createElement("p");
      p.className = "empty";
      p.textContent = "没有诊断（与空结果样例一致）。";
      diagEl.appendChild(p);
      return;
    }
    for (const d of diags) {
      const item = document.createElement("div");
      item.className = "diag " + d.severity + (d.invisible ? " invisible" : "");
      const head = document.createElement("div");
      head.className = "diag-head";
      head.textContent = `[${d.category}/${d.code}] ${d.message}`;
      const sub = document.createElement("div");
      sub.className = "diag-sub";
      sub.textContent = d.selector + (d.invisible ? " · 不可见样式" : "");
      const btn = document.createElement("button");
      btn.textContent = "定位";
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        locate(d.uid);
      });
      item.append(head, sub, btn);
      diagEl.appendChild(item);
    }
  }

  // Locate an issue: reveal in the tree and outline in the fragment WITHOUT
  // changing the current tree selection or the fragment's DOM selection.
  function locate(uid) {
    const el = checker.nodeByUid.get(uid);
    if (!el) return;
    tree.locateUid(uid);
    outlineInFragment(el);
  }

  function outlineInFragment(el) {
    const doc = frame.contentDocument;
    doc.querySelectorAll(".aria-insp-overlay").forEach((n) => n.remove());
    const rect = el.getBoundingClientRect();
    const overlay = doc.createElement("div");
    overlay.className = "aria-insp-overlay";
    overlay.style.cssText =
      "position:absolute;pointer-events:none;z-index:99999;" +
      "outline:2px solid #e11d48;outline-offset:1px;" +
      "background:rgba(225,29,72,.08);" +
      `left:${rect.left + doc.defaultView.scrollX}px;` +
      `top:${rect.top + doc.defaultView.scrollY}px;` +
      `width:${rect.width}px;height:${rect.height}px;`;
    doc.body.appendChild(overlay);
    overlay.scrollIntoView({ block: "center" });
    setTimeout(() => overlay.remove(), 1600);
  }

  function onTreeSelect(el) {
    const rel = checker.relationsFor(el);
    renderDetails(rel);
  }

  function renderDetails(rel) {
    const rows = [
      ["角色", `${rel.role || "(none)"}${rel.explicit ? "（显式）" : "（隐式）"}`],
      ["可访问名称", rel.name ? `"${rel.name}"（来源 ${rel.nameSource}）` : "(无)"],
      ["可见性", rel.visibility === "hidden" ? "隐藏（不参与检查）"
        : rel.visibility === "invisible" ? "不可见计算样式（单独统计）" : "可见"],
      ["可聚焦", rel.focusable ? "是" : "否"],
      ["祖先角色链", rel.ancestorRoles.join(" > ") || "(无)"],
    ];
    if (rel.contextExpected.length) {
      rows.push(["所需父角色", rel.contextExpected.join(" | ") +
        " → " + (rel.contextMatched ? "匹配 " + rel.contextMatched : "未匹配")]);
    }
    if (rel.ownedExpected.length) {
      rows.push(["所需子角色", rel.ownedExpected.join(", ") +
        " → 实际 " + (rel.ownedActual.join(", ") || "(无)")]);
    }
    for (const ref of rel.nameRefs) {
      rows.push([`labelledby #${ref.id}`, ref.status]);
    }
    for (const ref of rel.describedby) {
      rows.push([`describedby #${ref.id}`, ref.status]);
    }
    detailEl.textContent = "";
    const table = document.createElement("table");
    for (const [k, v] of rows) {
      const tr = document.createElement("tr");
      const th = document.createElement("th");
      th.textContent = k;
      const td = document.createElement("td");
      td.textContent = v;
      tr.append(th, td);
      table.appendChild(tr);
    }
    detailEl.appendChild(table);
  }

  function log(msg) {
    const line = document.createElement("div");
    line.textContent = new Date().toLocaleTimeString() + " " + msg;
    apiLogEl.prepend(line);
  }

  // ---- toolbar actions ---------------------------------------------------

  document.getElementById("btn-rescan").addEventListener("click", () => {
    checker.scanAll();
    tree.render();
    renderDiagnostics();
    renderStats();
    log("full rescan done");
  });

  function collectRoleItems() {
    const items = [];
    for (const [uid, el] of checker.nodeByUid) {
      if (!el.isConnected) continue;
      const { role, explicit } = checker.roleOf(el);
      if (!explicit || !role) continue;
      const attributes = {};
      for (const name of el.getAttributeNames()) {
        if (name.startsWith("aria-")) attributes[name] = el.getAttribute(name);
      }
      items.push({ id: uid, role, attributes });
    }
    return items;
  }

  document.getElementById("btn-role-check").addEventListener("click", async () => {
    session = new InspectorAPI.RoleCheckSession(collectRoleItems());
    const sum = await session.run();
    log(`角色检查 attempt=${sum.attempt}: ok=${sum.ok} failed=${sum.failed}`);
  });

  document.getElementById("btn-retry").addEventListener("click", async () => {
    if (!session) return log("尚未运行角色检查");
    const n = session.failedItems.length;
    const sum = await session.run();
    log(`重试（仅 ${n} 个失败项）attempt=${sum.attempt}: ok=${sum.ok} failed=${sum.failed}`);
  });

  document.getElementById("btn-idempotent").addEventListener("click", async () => {
    if (!session) return log("尚未运行角色检查");
    const resp = await session.resendLastOperation();
    log(`重发相同操作 ${resp.operationId}: duplicate=${resp.duplicate}（服务端只生效一次）`);
  });

  document.getElementById("btn-compare").addEventListener("click", async () => {
    const sample = await InspectorAPI.fetchEmptySample();
    const scanJson = {
      version: 1,
      diagnostics: checker.allDiagnostics(),
      stats: checker.stats,
    };
    const cmp = InspectorAPI.compareWithEmptySample(scanJson, sample);
    log(cmp.matches
      ? "扫描结果结构与空结果样例一致"
      : "与空样例存在差异: " + cmp.diffs.join("; "));
  });
})();
