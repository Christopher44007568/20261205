"use strict";

// All data comes from the local Go simulator. No external service is called.
const state = {
  locale: "en",
  query: "",
  simulate: "",
  // Selection survives filtering, locale switches and failed/cancelled
  // requests: it is only changed by an explicit user click.
  selectedId: null,
  lastResponse: null,
  // In-flight request handle so stale responses can be discarded.
  controller: null,
  debounceTimer: null,
};

const els = {
  localeSelect: document.getElementById("locale-select"),
  searchInput: document.getElementById("search-input"),
  cancelSearch: document.getElementById("cancel-search"),
  banner: document.getElementById("status-banner"),
  directory: document.getElementById("directory"),
  reqLocale: document.getElementById("req-locale"),
  effLocale: document.getElementById("eff-locale"),
  fallbackRule: document.getElementById("fallback-rule"),
  boundaryRule: document.getElementById("boundary-rule"),
  matchCount: document.getElementById("match-count"),
  selectedInfo: document.getElementById("selected-info"),
};

function showBanner(kind, html) {
  els.banner.className = "banner " + kind;
  els.banner.innerHTML = html;
}

function hideBanner() {
  els.banner.className = "banner hidden";
  els.banner.innerHTML = "";
}

// Cancels the in-flight request. Cancellation keeps every piece of local
// state (locale, query, selection); only the network attempt is aborted.
function cancelInFlight() {
  if (state.controller) {
    state.controller.abort();
    state.controller = null;
  }
}

async function fetchResults() {
  cancelInFlight();
  const controller = new AbortController();
  state.controller = controller;

  const params = new URLSearchParams({
    locale: state.locale,
    q: state.query,
  });
  if (state.simulate) params.set("simulate", state.simulate);

  try {
    const resp = await fetch("/api/directory/search?" + params.toString(), {
      signal: controller.signal,
    });
    if (controller.signal.aborted) return;
    const body = await resp.json();
    if (!resp.ok) {
      renderFailure(body);
      return;
    }
    state.lastResponse = body;
    hideBanner();
    if (body.resolvedLocale !== body.requestedLocale) {
      showBanner("warn", "Locale 回退：" + body.fallbackRule);
    }
    renderResponse(body);
  } catch (err) {
    if (err.name === "AbortError") {
      // Expected on cancel / newer request: preserve all local state.
      return;
    }
    showBanner("error", "本地请求异常：" + escapeHtml(err.message) +
      "。列表与已选对象保持不变。");
  } finally {
    if (state.controller === controller) state.controller = null;
  }
}

function renderFailure(body) {
  // On failure we keep the previous successful list and the current selection.
  showBanner("error",
    "<strong>[" + escapeHtml(body.code) + "]</strong> " + escapeHtml(body.error) +
    "<br>建议：" + escapeHtml(body.advice) +
    "<br>已保留 locale=" + escapeHtml(state.locale) +
    "、查询条件与已选对象，未访问任何外部服务。");
}

function escapeHtml(s) {
  return String(s).replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

// Highlights are computed by Go on the NORMALIZED string and mapped back to
// original rune offsets; here we slice the original string by rune index.
function renderHighlighted(name, highlights) {
  if (!highlights || highlights.length === 0) return escapeHtml(name);
  const runes = Array.from(name);
  const marks = new Set();
  for (const h of highlights) {
    for (let i = h.startRune; i < h.endRune; i++) marks.add(i);
  }
  let html = "";
  let open = false;
  runes.forEach((r, i) => {
    const hit = marks.has(i);
    if (hit && !open) { html += "<mark>"; open = true; }
    if (!hit && open) { html += "</mark>"; open = false; }
    html += escapeHtml(r);
  });
  if (open) html += "</mark>";
  return html;
}

function renderResponse(body) {
  els.reqLocale.textContent = body.requestedLocale;
  els.effLocale.textContent = body.resolvedLocale;
  els.fallbackRule.textContent = body.fallbackRule;
  els.boundaryRule.textContent = body.boundaryRule;
  els.matchCount.textContent = body.matchedEntries + " / " + body.totalEntries +
    (body.query ? "（查询：" + body.query + "）" : "（全部名录）");
  renderSelectedInfo();

  if (body.matchedEntries === 0) {
    els.directory.innerHTML = '<div class="empty">没有匹配 “' +
      escapeHtml(body.query) + '” 的条目；取消搜索可恢复完整列表与当前选择。</div>';
    return;
  }

  els.directory.innerHTML = body.groups.map((group) => {
    const items = group.items.map((item) => {
      const selected = item.id === state.selectedId ? " selected" : "";
      return '<div class="entry' + selected + '" data-id="' + item.id + '">' +
        '<div>' +
        '<div class="entry-name">' + renderHighlighted(item.name, item.highlights) + "</div>" +
        '<div class="entry-city">' + escapeHtml(item.city) + "</div>" +
        '<div class="entry-folded">规范化：' + escapeHtml(item.foldedName) + "</div>" +
        "</div>" +
        '<div class="entry-note">' + escapeHtml(item.note) + "</div>" +
        "</div>";
    }).join("");
    return '<div class="group"><div class="group-header">' +
      '<span class="group-key">' + escapeHtml(group.label) + "</span>" +
      '<span class="group-reason">' + escapeHtml(group.boundaryReason) + "</span>" +
      "</div>" + items + "</div>";
  }).join("");
}

function renderSelectedInfo() {
  if (state.selectedId == null) {
    els.selectedInfo.textContent = "（未选择）";
    return;
  }
  const found = findEntry(state.selectedId);
  els.selectedInfo.textContent = found
    ? "#" + found.id + " " + found.name
    : "#" + state.selectedId + "（当前过滤结果外，选择仍保留）";
}

function findEntry(id) {
  if (!state.lastResponse) return null;
  for (const group of state.lastResponse.groups) {
    for (const item of group.items) {
      if (item.id === id) return item;
    }
  }
  return null;
}

function scheduleFetch() {
  clearTimeout(state.debounceTimer);
  state.debounceTimer = setTimeout(fetchResults, 200);
}

async function initLocales() {
  const resp = await fetch("/api/locales");
  const body = await resp.json();
  els.localeSelect.innerHTML = body.locales.map((l) =>
    '<option value="' + l.code + '">' + l.label + " — " +
    escapeHtml(l.description) + "</option>").join("");
  els.localeSelect.value = state.locale;
}

els.localeSelect.addEventListener("change", () => {
  // Switching locale re-runs search AND grouping synchronously in one request.
  state.locale = els.localeSelect.value;
  fetchResults();
});

els.searchInput.addEventListener("input", () => {
  state.query = els.searchInput.value;
  scheduleFetch();
});

els.cancelSearch.addEventListener("click", () => {
  // Cancel: abort any in-flight request, clear the filter, restore the full
  // list while keeping locale and the selected object.
  cancelInFlight();
  clearTimeout(state.debounceTimer);
  state.query = "";
  els.searchInput.value = "";
  fetchResults();
});

els.directory.addEventListener("click", (event) => {
  const row = event.target.closest(".entry");
  if (!row) return;
  state.selectedId = Number(row.dataset.id);
  document.querySelectorAll(".entry").forEach((el) =>
    el.classList.toggle("selected", Number(el.dataset.id) === state.selectedId));
  renderSelectedInfo();
});

document.querySelectorAll('input[name="sim"]').forEach((radio) => {
  radio.addEventListener("change", () => {
    state.simulate = document.querySelector('input[name="sim"]:checked').value;
    fetchResults();
  });
});

initLocales().then(fetchResults);
