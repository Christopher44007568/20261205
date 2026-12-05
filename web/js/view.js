export const FACTOR_META = Object.freeze({
  accent: { label: "重音折叠", short: "重音", glyph: "é", priority: 1 },
  case: { label: "大小写", short: "大小写", glyph: "Aa", priority: 2 },
  wordOrder: { label: "词序", short: "词序", glyph: "↔", priority: 3 },
  prefix: { label: "前缀", short: "前缀", glyph: "→", priority: 4 },
  alias: { label: "别名", short: "别名", glyph: "@", priority: 5 },
});

const FIELD_LABELS = {
  title: "标题",
  subtitle: "副标题",
  category: "分类",
  tag: "标签",
  alias: "别名",
};

const MODE_LABELS = {
  contiguous: "连续词项",
  wordOrder: "词序重排",
  prefix: "前缀",
};

const KIND_LABELS = {
  place: "地点",
  city: "城市",
  region: "地区",
  maker: "人物",
};

const KIND_ICON_PATHS = {
  place: '<path d="M12 21s7-5.6 7-11a7 7 0 1 0-14 0c0 5.4 7 11 7 11Z"/><circle cx="12" cy="10" r="2.3"/>',
  city: '<path d="M4 20V9h4v11M10 20V4h5v16M17 20v-6h3v6M2 20h20"/><path d="M12 8h1M12 11h1M12 14h1"/>',
  region: '<path d="m2.8 19 6.2-10 4 6 3-4 5.2 8H2.8Z"/><path d="m7 15 2-3 2.2 3"/>',
  maker: '<circle cx="12" cy="7.5" r="3"/><path d="M5.4 20c.7-4 3.3-6 6.6-6s5.9 2 6.6 6"/>',
};

function node(tag, className, text) {
  const element = document.createElement(tag);
  if (className) {
    element.className = className;
  }
  if (text !== undefined) {
    element.textContent = text;
  }
  return element;
}

function paragraph(value, className) {
  return node("p", className, value || "");
}

function kindIcon(kind) {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("aria-hidden", "true");
  svg.setAttribute("focusable", "false");
  svg.innerHTML = KIND_ICON_PATHS[kind] || KIND_ICON_PATHS.place;
  return svg;
}

export function factorSpecs(factors) {
  const specs = [];
  for (const key of Object.keys(FACTOR_META)) {
    const fromServer = Array.isArray(factors) ? factors.find((item) => item.key === key) : null;
    specs.push({
      ...FACTOR_META[key],
      ...(fromServer || {}),
      key,
    });
  }
  return specs.sort((left, right) => left.priority - right.priority);
}

export function fieldLabel(field) {
  return FIELD_LABELS[field] || field || "字段";
}

export function setApiStatus(element, dot, revisionBadge, status, revision) {
  element.textContent = status;
  dot.classList.remove("online", "offline");
  if (status === "在线") {
    dot.classList.add("online");
  } else if (status === "离线") {
    dot.classList.add("offline");
  }
  if (revisionBadge && revision !== undefined) {
    revisionBadge.textContent = `R${revision}`;
  }
}

export function renderLocaleSelect(select, locales, current) {
  select.replaceChildren();
  const list = Array.isArray(locales) && locales.length
    ? locales
    : [
        { code: "fr-FR", label: "Français", region: "法国" },
        { code: "en-US", label: "English", region: "美国" },
      ];
  for (const locale of list) {
    const option = document.createElement("option");
    option.value = locale.code;
    option.textContent = `${locale.label} · ${locale.region}`;
    select.append(option);
  }
  select.value = current;
  if (!select.value && list[0]) {
    select.value = list[0].code;
  }
}

export function renderExamples(container, examples, onChoose) {
  container.replaceChildren();
  const list = Array.isArray(examples) ? examples : [];
  for (const example of list) {
    const button = node("button", "example-chip");
    button.type = "button";
    button.title = example.note || "";
    const strong = node("strong", "", example.label || "示例");
    button.append(strong, node("span", "", example.query || ""));
    button.addEventListener("click", () => onChoose(example));
    container.append(button);
  }
}

function impactSummary(impact, enabled) {
  if (!impact) {
    return enabled ? "正在比较" : "已关闭";
  }
  if (enabled) {
    const lost = Math.max(0, impact.current - impact.without);
    return lost > 0 ? `关闭 −${lost}` : "关闭 ±0";
  }
  const gained = Math.max(0, impact.with - impact.current);
  return gained > 0 ? `开启 +${gained}` : "开启 ±0";
}

export function renderFactorToggles(container, specs, filters, impacts, onToggle) {
  container.replaceChildren();
  for (const spec of specs) {
    const enabled = Boolean(filters[spec.key]);
    const button = node("button", "factor-toggle");
    button.type = "button";
    button.dataset.factor = spec.key;
    button.setAttribute("role", "switch");
    button.setAttribute("aria-checked", String(enabled));
    button.setAttribute("aria-label", `${spec.label}：${enabled ? "开启" : "关闭"}`);
    button.title = spec.hint || "";
    const glyph = node("span", "factor-glyph", spec.glyph || "");
    glyph.setAttribute("aria-hidden", "true");
    const copy = node("span", "factor-copy");
    copy.append(
      node("strong", "", spec.label),
      node("small", "", `P${spec.priority} · ${impactSummary(impacts?.[spec.key], enabled)}`),
    );
    const toggle = node("span", "switch");
    toggle.setAttribute("aria-hidden", "true");
    button.append(glyph, copy, toggle);
    button.addEventListener("click", () => onToggle(spec.key, !enabled));
    container.append(button);
  }
}

export function renderSearchMeta(container, response, state) {
  container.replaceChildren();
  if (!response) {
    return;
  }
  const items = [
    ["locale", response.locale || state.locale],
    ["normalized", response.normalizedQuery || ""],
    ["hits", String(response.total ?? 0)],
  ];
  const enabled = Object.entries(state.filters).filter(([, value]) => value).length;
  items.push(["filters", `${enabled}/5 因素开启`]);
  for (const [kind, value] of items) {
    const span = node("span");
    span.append(node("span", "", metaLabel(kind)));
    const code = node("code", "", value);
    span.append(code);
    container.append(span);
  }
  if (response.recordsRevision) {
    const span = node("span");
    span.append(node("span", "", "记录版本"), node("code", "", `R${response.recordsRevision}`));
    container.append(span);
  }
}

function metaLabel(kind) {
  return {
    locale: "语言",
    normalized: "归一化",
    hits: "命中",
    filters: "过滤",
  }[kind] || kind;
}

export function setCompareBadge(element, text) {
  if (!text) {
    element.hidden = true;
    element.textContent = "";
    return;
  }
  element.hidden = false;
  element.textContent = text;
}

export function renderResults(list, results, selectedId, specs, onSelect) {
  list.replaceChildren();
  for (const result of results) {
    const item = node("li");
    const card = node("div", "result-card");
    card.setAttribute("role", "button");
    card.tabIndex = 0;
    card.dataset.id = result.id;
    card.setAttribute("aria-pressed", String(result.id === selectedId));
    card.setAttribute("aria-label", `解释 ${result.title} 的匹配原因`);
    if (result.id === selectedId) {
      card.classList.add("selected");
    }

    const rank = node("span", "result-rank", String(result.rank).padStart(2, "0"));
    rank.setAttribute("aria-label", `第 ${result.rank} 名`);
    const emoji = node("span", "result-emoji");
    emoji.dataset.kind = result.kind || "place";
    emoji.append(kindIcon(result.kind));
    const main = node("div", "result-main");
    const nameRow = node("div", "result-name-row");
    nameRow.append(
      node("h3", "result-name", result.title),
      node("span", "result-kind", KIND_LABELS[result.kind] || result.kind),
    );
    main.append(nameRow, paragraph(result.subtitle, "result-subtitle"));

    const explanation = node("div", "result-explanation");
    if (result.primaryFactor) {
      explanation.append(node("strong", "", `主因 ${result.primaryFactor.label} P${result.primaryFactor.priority}`));
      if (result.secondaryFactors?.length) {
        explanation.append(node("span", "", ` · 同时 ${result.secondaryFactors.map((f) => f.label).join("、")}`));
      }
    } else {
      explanation.append(node("span", "", "字面直接命中"));
    }
    main.append(explanation);

    const contributions = node("div", "contributions");
    for (const spec of specs) {
      const contribution = result.factors?.find((factor) => factor.key === spec.key);
      const active = Boolean(contribution?.active);
      const chip = node("span", `contribution-chip ${active ? "active" : "inactive"}`);
      chip.dataset.factor = spec.key;
      chip.textContent = active
        ? `${spec.short} +${contribution?.points || 0}`
        : `${spec.short} 0`;
      chip.title = contribution?.detail || (active ? "该因素有贡献" : "该因素未贡献");
      contributions.append(chip);
    }
    main.append(contributions);

    const side = node("div", "result-side");
    side.append(
      node("span", "match-badge", `${fieldLabel(result.matchedField)} · ${MODE_LABELS[result.matchMode] || result.matchMode}`),
      node("span", "stable-id", result.stableKey || result.id),
    );
    card.append(rank, emoji, main, side);
    card.addEventListener("click", () => onSelect(result.id));
    card.addEventListener("keydown", (event) => {
      if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        onSelect(result.id);
      }
    });
    item.append(card);
    list.append(item);
  }
}

export function renderEmptyState(element, title, copy) {
  element.hidden = false;
  element.querySelector("#empty-title").textContent = title || "没有找到命中";
  element.querySelector("#empty-copy").textContent = copy || "换一个词，或重新开启被关闭的匹配因素。";
}

export function hideEmptyState(element) {
  element.hidden = true;
}

export function setLoading(element, loading) {
  element.hidden = !loading;
}

export function renderPriorityRail(container, specs, selected, focusFactor, onFocus) {
  container.replaceChildren();
  const activeKeys = new Set(
    (selected?.factors || []).filter((factor) => factor.active).map((factor) => factor.key),
  );
  for (const spec of specs) {
    const button = node("button", "rail-step");
    button.type = "button";
    button.dataset.factor = spec.key;
    button.dataset.priority = `P${spec.priority}`;
    button.title = spec.hint || spec.label;
    button.setAttribute("aria-pressed", String(focusFactor === spec.key));
    if (activeKeys.has(spec.key)) {
      button.classList.add("active");
    }
    if (focusFactor === spec.key) {
      button.classList.add("focus");
    }
    button.append(node("strong", "", spec.short || spec.label));
    button.addEventListener("click", () => onFocus(spec.key));
    container.append(button);
  }
}

export function showInspectorEmpty(empty, content) {
  empty.hidden = false;
  content.hidden = true;
}

export function renderInspector({
  title,
  badgeRow,
  matchedValue,
  factorSummary,
  trace,
  detailList,
  selected,
  state,
  specs,
  focusFactor,
  onFocusFactor,
}) {
  title.textContent = selected.title;
  badgeRow.replaceChildren();
  const badges = [
    KIND_LABELS[selected.kind] || selected.kind,
    `${state.locale}`,
    `R${selected.revision}`,
    selected.stableKey || selected.id,
  ];
  for (const label of badges) {
    badgeRow.append(node("span", "inspector-badge", label));
  }

  matchedValue.replaceChildren();
  matchedValue.append(
    node("code", "", selected.matchedValue),
    node("span", "", `${fieldLabel(selected.matchedField)} · ${MODE_LABELS[selected.matchMode] || selected.matchMode}`),
  );
  factorSummary.textContent = selected.summary || "字面直接命中";

  trace.replaceChildren();
  trace.append(
    tracePair("查询", selected.trace?.queryOriginal, selected.trace?.queryFolded),
    node("span", "trace-arrow", "≈"),
    tracePair("目标", selected.trace?.targetOriginal, selected.trace?.targetFolded),
  );

  detailList.replaceChildren();
  for (const spec of specs) {
    const contribution = selected.factors?.find((factor) => factor.key === spec.key);
    const active = Boolean(contribution?.active);
    const enabled = Boolean(state.filters[spec.key]);
    const button = node("div", "factor-detail");
    button.setAttribute("role", "button");
    button.tabIndex = 0;
    button.dataset.factor = spec.key;
    button.setAttribute("aria-pressed", String(focusFactor === spec.key));
    if (focusFactor === spec.key) {
      button.classList.add("focused");
    }
    if (!enabled) {
      button.setAttribute("aria-disabled", "true");
    }
    const points = node("span", `detail-points ${active ? "" : "zero"}`, active ? `+${contribution.points}` : "0");
    const main = node("div", "detail-main");
    const detailTitle = node("div", "detail-title");
    detailTitle.append(node("strong", "", spec.label));
    if (!enabled) {
      detailTitle.append(node("span", "", "已关闭"));
    } else if (!active) {
      detailTitle.append(node("span", "", "无贡献"));
    }
    const detailText = !enabled
      ? "该因素已关闭，未参与本次匹配。"
      : contribution?.detail || "本次匹配无该因素贡献。";
    main.append(detailTitle, node("div", "detail-copy", detailText));
    button.append(node("span", "detail-priority", `P${spec.priority}`), main, points);
    button.addEventListener("click", () => onFocusFactor(spec.key));
    button.addEventListener("keydown", (event) => {
      if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        onFocusFactor(spec.key);
      }
    });
    detailList.append(button);
  }
}

function tracePair(label, original, folded) {
  const column = node("div", "trace-column");
  column.append(node("span", "", label));
  const values = node("code", "", `${original || "∅"} → ${folded || "∅"}`);
  column.append(values);
  return column;
}

export function updateEditor(editor, draftStatus, clearButton, draft, recordKey) {
  const isEditing = document.activeElement === editor && editor.dataset.recordKey === recordKey;
  if (!isEditing && editor.value !== draft) {
    editor.value = draft;
  }
  editor.dataset.recordKey = recordKey;
  const hasDraft = Boolean(draft.trim());
  draftStatus.textContent = hasDraft ? "本地草稿" : "空草稿";
  draftStatus.classList.toggle("dirty", hasDraft);
  clearButton.disabled = !hasDraft;
}

export function renderMergeLog(container, log) {
  container.replaceChildren();
  for (const entry of log || []) {
    const row = node("div", "merge-entry");
    const kind = entry.kind === "condition" ? "条件" : "对象";
    row.append(node("span", "", `${kind} ${entry.mergeId} · R${entry.previousRevision}→R${entry.newRevision}`));
    if (entry.preservedDraft) {
      row.append(node("span", "preserved-tag", "编辑保留"));
    }
    container.append(row);
  }
}

export function setMergeState(element, text, preserved) {
  element.textContent = text;
  element.classList.toggle("preserved", Boolean(preserved));
}

export function updateError(container, error) {
  container.hidden = false;
  container.querySelector("#error-code").textContent = error?.code || "REQUEST_FAILED";
  container.querySelector("#error-title").textContent = error?.candidate
    ? "接口桩生成了一个可重试错误"
    : "本地请求失败，可在本地重试";
  container.querySelector("#error-message").textContent = error?.message || "请求失败";
  const candidate = error?.candidate;
  const candidateLine = container.querySelector("#error-candidate");
  if (candidate) {
    candidateLine.hidden = false;
    candidateLine.textContent = `${candidate.name} · ${candidate.scenario} · ${candidate.hint}`;
  } else {
    candidateLine.hidden = true;
    candidateLine.textContent = "";
  }
}

export function hideError(container) {
  container.hidden = true;
}

let toastTimer = 0;

export function showToast(toast, message, tone = "info", duration = 2600) {
  if (!toast) {
    return;
  }
  window.clearTimeout(toastTimer);
  toast.hidden = false;
  toast.classList.remove("warn", "error");
  if (tone === "warn" || tone === "error") {
    toast.classList.add(tone);
  }
  toast.querySelector("#toast-message").textContent = message;
  toastTimer = window.setTimeout(() => {
    toast.hidden = true;
  }, duration);
}

export function updateSaveStatus(element, text, busy = false) {
  element.textContent = text;
  element.classList.toggle("busy", busy);
}
