function escapeHtml(value) {
  return String(value)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function renderBaseSelect() {
  const select = document.getElementById("baseSelect");
  const current = state.response.baseLocale;
  select.innerHTML = state.response.locales
    .map((locale) => {
      const meta = localeMeta(locale);
      return `<option value="${locale}" ${locale === current ? "selected" : ""}>${escapeHtml(
        meta.name || locale
      )} (${locale})</option>`;
    })
    .join("");
}

function localeMeta(locale) {
  for (const row of state.response.rows) {
    for (const entry of row.entries) {
      if (entry.locale === locale) {
        return { name: entry.locale, rtl: entry.rtl };
      }
    }
  }
  return { name: locale, rtl: false };
}

function renderStats() {
  const data = state.response;
  const statsHtml = data.stats
    .map((stat) => {
      const status = stat.complete
        ? `<span class="good">完整</span>`
        : `<span class="bad">不完整</span>`;
      return `
        <div class="stat-card ${stat.hidden ? "hidden" : ""}">
          <h3>${escapeHtml(stat.name || stat.locale)}
            <span class="rtl-tag">${stat.rtl ? "RTL" : "LTR"}</span>
            ${stat.hidden ? '<span class="rtl-tag">已隐藏</span>' : ""}
          </h3>
          <div class="count ${stat.diffCount ? "bad" : "good"}">${stat.diffCount} 个差异</div>
          <div>${status} · 缺键 ${stat.missingKeys} · 变量 ${stat.variableDiffs} · 术语 ${stat.termDiffs} · 长度 ${stat.lengthDiffs}</div>
          ${
            stat.locale === data.baseLocale
              ? ""
              : `<button class="hide-toggle" data-locale="${stat.locale}" data-hidden="${stat.hidden}">${
                  stat.hidden ? "恢复显示" : "隐藏（不删除数据）"
                }</button>`
          }
        </div>`;
    })
    .join("");
  document.getElementById("stats").innerHTML =
    statsHtml +
    `<div class="stat-card"><h3>总计</h3><div class="count ${data.totalDiffs ? "warn" : "good"}">${data.totalDiffs}</div><div>基准：${data.baseLocale}</div></div>`;
}

function renderTable() {
  const data = state.response;
  const head = document.getElementById("tableHead");
  head.innerHTML =
    '<th>资源键（语义对齐）</th>' +
    data.locales
      .map((locale) => {
        const hidden = data.hiddenLocales.includes(locale);
        const base = locale === data.baseLocale;
        return `<th class="${base ? "base" : ""} ${hidden ? "hidden-col" : ""}">${escapeHtml(
          locale
        )}${base ? "（基准）" : ""}</th>`;
      })
      .join("");

  const body = document.getElementById("tableBody");
  body.innerHTML = data.rows
    .map((row) => {
      const cells = row.entries
        .map((entry) => {
          const hidden = data.hiddenLocales.includes(entry.locale);
          const dir = entryDirection(entry);
          return `<td class="${entry.isBase ? "base" : ""} ${hidden ? "hidden-col" : ""}">
            ${renderEntry(entry, dir)}
          </td>`;
        })
        .join("");
      return `<tr><td class="key-cell">${escapeHtml(row.key)}</td>${cells}</tr>`;
    })
    .join("");

  document.querySelectorAll(".hide-toggle").forEach((button) => {
    button.addEventListener("click", onHideToggle);
  });
  body.querySelectorAll(".patch-form").forEach((form) => {
    form.addEventListener("submit", onPatchSubmit);
  });
}

function entryDirection(entry) {
  const saved = state.directions[entry.locale];
  if (saved) return saved.dir;
  return entry.rtl ? "rtl" : "ltr";
}

function renderEntry(entry, dir) {
  if (!entry.present) {
    return `<div class="cell-content" dir="${dir}"><span class="missing">缺失该资源键</span></div>
      ${renderDiffs(entry)}`;
  }
  if (entry.value === "") {
    return `<div class="cell-content" dir="${dir}"><span class="missing">未翻译（空值）</span></div>
      ${renderDiffs(entry)}`;
  }
  const lengthBadge = entry.isBase
    ? ""
    : `<span class="length-badge ${Math.abs(entry.deltaPct) > 30 ? "over" : ""}">${entry.length} 字符 (${
        entry.deltaPct >= 0 ? "+" : ""
      }${entry.deltaPct}%)</span>`;
  return `
    <div class="cell-content" dir="${dir}">
      <div class="value-text">${highlightValue(entry)}</div>
      ${lengthBadge}
    </div>
    ${renderDiffs(entry)}
    ${entry.isBase ? "" : renderPatchForm(entry)}`;
}

function highlightValue(entry) {
  if (!entry.spans || entry.spans.length === 0) {
    return escapeHtml(entry.value);
  }
  const positioned = entry.spans
    .filter((span) => span.end > span.start)
    .sort((a, b) => a.start - b.start);
  let html = "";
  let cursor = 0;
  for (const span of positioned) {
    html += escapeHtml(entry.value.slice(cursor, span.start));
    html += `<span class="${span.kind}" title="${escapeHtml(span.kind + ": " + span.token)}">`;
    html += escapeHtml(entry.value.slice(span.start, span.end)) + "</span>";
    cursor = span.end;
  }
  html += escapeHtml(entry.value.slice(cursor));
  return html;
}

function renderDiffs(entry) {
  if (!entry.diffs || entry.diffs.length === 0) return "";
  const items = entry.diffs
    .map((diff, index) => {
      const source = entry.diffSources[index] || {};
      const originLabel = {
        compare: "对照",
        patch: "定点修复",
        restore: "检查点恢复",
      }[source.origin] || source.origin;
      return `<li class="${diff.type}">
        ${escapeHtml(diff.message)}
        <span class="src">来源：${escapeHtml(originLabel)} · 条目 ${escapeHtml(
        source.entry || "-"
      )} · 键 ${escapeHtml(source.resourceKey || entry.key)}</span>
      </li>`;
    })
    .join("");
  return `<ul class="diff-list">${items}</ul>`;
}

function renderPatchForm(entry) {
  return `
    <form class="patch-form" data-locale="${escapeHtml(entry.locale)}" data-key="${escapeHtml(entry.key)}">
      <input value="${escapeHtml(entry.value)}" aria-label="修复 ${entry.key}" />
      <button type="submit">仅修复此键</button>
    </form>`;
}

function renderRtlControls() {
  const box = document.getElementById("rtlControls");
  const rtlLocales = state.response.locales.filter((locale) => localeMeta(locale).rtl);
  if (rtlLocales.length === 0) {
    box.innerHTML = '<span class="rtl-tag">当前没有 RTL 语言</span>';
    return;
  }
  box.innerHTML = rtlLocales
    .map((locale) => {
      const saved = state.directions[locale];
      const isRtl = saved ? saved.rtl : true;
      const sample = firstValueFor(locale);
      return `
        <div class="rtl-control">
          <b>${escapeHtml(locale)}</b>
          <label><input type="radio" name="dir-${locale}" data-locale="${locale}"
            data-rtl="true" ${isRtl ? "checked" : ""}> RTL</label>
          <label><input type="radio" name="dir-${locale}" data-locale="${locale}"
            data-rtl="false" ${!isRtl ? "checked" : ""}> 强制 LTR</label>
          <span class="preview" dir="${isRtl ? "rtl" : "ltr"}">${escapeHtml(sample)}</span>
        </div>`;
    })
    .join("");
  box.querySelectorAll("input[type=radio]").forEach((radio) => {
    radio.addEventListener("change", onDirectionChange);
  });
}

function firstValueFor(locale) {
  for (const row of state.response.rows) {
    for (const entry of row.entries) {
      if (entry.locale === locale && entry.present && entry.value) {
        return entry.value;
      }
    }
  }
  return "";
}
