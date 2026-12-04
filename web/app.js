/* 设置页接线：本地搜索（不改动设置项）、命中版本重验、触发器。 */
(function () {
  "use strict";

  const panel = new window.HelpPanel();
  const form = document.getElementById("settings-form");
  form.addEventListener("submit", (e) => e.preventDefault());

  document.querySelectorAll(".help-trigger").forEach((btn) => {
    btn.addEventListener("click", () => {
      const field = btn.dataset.field;
      if (panel.currentField === field && !panel.panel.hidden) {
        panel.close();
      } else {
        panel.open(field, btn);
      }
    });
  });

  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && !panel.panel.hidden) panel.close();
  });
  document.querySelector("[data-close-help]").addEventListener("click", () => panel.close());

  /* ---------- 本地搜索：只读帮助索引，绝不写入设置表单 ---------- */

  const search = {
    index: [],          // 最新本地索引
    lastQuery: "",
    lastHits: [],       // 上次命中（含命中时版本）
    stale: false,       // 内容版本变化后置真，提示已重验
  };

  const searchInput = document.createElement("input");
  searchInput.type = "search";
  searchInput.placeholder = "本地搜索帮助内容…";
  searchInput.setAttribute("aria-label", "本地搜索帮助内容");
  const resultsList = document.createElement("ul");
  resultsList.className = "search-results";
  panel.searchHost.append(searchInput, resultsList);

  async function loadIndex() {
    const res = await fetch("/api/help/index");
    return res.json();
  }

  function runQuery(query, index) {
    const q = query.trim().toLowerCase();
    if (!q) return [];
    return index.filter((item) =>
      item.label.toLowerCase().includes(q) ||
      item.title.toLowerCase().includes(q) ||
      item.body.toLowerCase().includes(q)
    );
  }

  function renderHits(hits, { reverified }) {
    resultsList.textContent = "";
    if (search.lastQuery && hits.length === 0) {
      const li = document.createElement("li");
      li.textContent = reverified ? "旧命中已失效：内容版本更新后不再匹配。" : "无本地命中。";
      resultsList.append(li);
      return;
    }
    hits.forEach((hit) => {
      const li = document.createElement("li");
      const btn = document.createElement("button");
      btn.type = "button";
      btn.textContent = `${hit.label} · ${hit.title}（v${hit.version}）`;
      btn.addEventListener("click", () => {
        const trigger = document.querySelector(`.help-trigger[data-field="${hit.fieldId}"]`);
        panel.open(hit.fieldId, trigger);
      });
      li.append(btn);
      if (reverified) {
        const tag = document.createElement("span");
        tag.className = "search-hit-stale";
        tag.textContent = "已按新版本重新验证";
        li.append(tag);
      }
      resultsList.append(li);
    });
  }

  function doSearch() {
    search.lastQuery = searchInput.value;
    search.lastHits = runQuery(search.lastQuery, search.index);
    renderHits(search.lastHits, { reverified: false });
  }

  /* 内容版本变化后，旧搜索命中重新验证：用新索引重跑同一查询。 */
  async function revalidateHits() {
    if (!search.lastQuery) return;
    const next = await loadIndex();
    const changed = search.lastHits.some((hit) => {
      const fresh = next.find((n) =>
        n.fieldId === hit.fieldId && n.kind === hit.kind && n.title === hit.title);
      return !fresh || fresh.version !== hit.version || fresh.body !== hit.body;
    });
    search.index = next;
    if (changed) {
      search.lastHits = runQuery(search.lastQuery, search.index);
      renderHits(search.lastHits, { reverified: true });
    }
  }

  searchInput.addEventListener("input", doSearch);

  loadIndex().then((idx) => { search.index = idx; });
  // 定期核对内容版本；窗口重新聚焦时也重验旧命中。
  setInterval(revalidateHits, 15000);
  window.addEventListener("focus", revalidateHits);
})();
