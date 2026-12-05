const OVERFLOW_EPSILON = 1;
const ACTION_SELECTOR =
  "button, [role='button'], a[href], input[type='button'], input[type='submit'], select, [data-action]";

const CLIPPING_OVERFLOW = new Set(["hidden", "clip"]);
const SCROLLING_OVERFLOW = new Set(["auto", "scroll", "overlay"]);

export function classifyOverflow(metrics) {
  const horizontal = {
    overflow: metrics.scrollWidth - metrics.clientWidth,
    scrollable: SCROLLING_OVERFLOW.has(metrics.overflowX),
    clipped: CLIPPING_OVERFLOW.has(metrics.overflowX),
  };
  const vertical = {
    overflow: metrics.scrollHeight - metrics.clientHeight,
    scrollable: SCROLLING_OVERFLOW.has(metrics.overflowY),
    clipped: CLIPPING_OVERFLOW.has(metrics.overflowY),
  };

  const result = { status: "ok", reason: "no-overflow", warningAxis: null, noteAxis: null };
  const hasHorizontal = horizontal.overflow > OVERFLOW_EPSILON;
  const hasVertical = vertical.overflow > OVERFLOW_EPSILON;
  if (!hasHorizontal && !hasVertical) {
    return result;
  }

  const scrollAxis =
    (hasVertical && vertical.scrollable && !vertical.clipped && "vertical") ||
    (hasHorizontal && horizontal.scrollable && !horizontal.clipped && "horizontal") ||
    null;
  const clipAxis =
    (hasHorizontal && horizontal.clipped && "horizontal") ||
    (hasVertical && vertical.clipped && "vertical") ||
    null;

  if (clipAxis) {
    return {
      status: "warning",
      reason: `clipped-${clipAxis}-overflow`,
      warningAxis: clipAxis,
      noteAxis: scrollAxis,
    };
  }
  if (scrollAxis) {
    return {
      status: "explained",
      reason: `scrollable-${scrollAxis}-overflow`,
      warningAxis: null,
      noteAxis: scrollAxis,
    };
  }
  return {
    status: "observed",
    reason: "visible-overflow",
    warningAxis: null,
    noteAxis: null,
  };
}

export function measureOverflow(element, win, fontScale) {
  const style = win.getComputedStyle(element);
  const rect = element.getBoundingClientRect();
  return {
    element: describeElement(element),
    text: directText(element).slice(0, 240),
    rect: normalizeRect(rect),
    client: {
      width: element.clientWidth,
      height: element.clientHeight,
    },
    scroll: {
      width: element.scrollWidth,
      height: element.scrollHeight,
    },
    delta: {
      width: round(element.scrollWidth - element.clientWidth),
      height: round(element.scrollHeight - element.clientHeight),
    },
    computed: {
      fontSize: style.fontSize,
      lineHeight: style.lineHeight,
      overflowX: style.overflowX,
      overflowY: style.overflowY,
      whiteSpace: style.whiteSpace,
      textOverflow: style.textOverflow,
    },
    fontScale,
  };
}

export function elementIntersection(a, b) {
  const left = Math.max(a.left, b.left);
  const top = Math.max(a.top, b.top);
  const right = Math.min(a.right, b.right);
  const bottom = Math.min(a.bottom, b.bottom);
  const width = Math.max(0, right - left);
  const height = Math.max(0, bottom - top);
  return {
    left: round(left),
    top: round(top),
    right: round(right),
    bottom: round(bottom),
    width: round(width),
    height: round(height),
    area: round(width * height),
  };
}

export function measureActionOverlaps(actions, fontScale) {
  const findings = [];
  for (let first = 0; first < actions.length; first += 1) {
    for (let second = first + 1; second < actions.length; second += 1) {
      const a = actions[first];
      const b = actions[second];
      if (a.element.contains(b.element) || b.element.contains(a.element)) {
        continue;
      }
      const rectA = a.rect;
      const rectB = b.rect;
      const intersection = elementIntersection(rectA, rectB);
      if (intersection.area <= OVERFLOW_EPSILON) {
        continue;
      }
      const smallerArea = Math.min(rectA.width * rectA.height, rectB.width * rectB.height);
      findings.push({
        type: "action-overlap",
        severity: "warning",
        title: "可操作区域重叠",
        message: `${a.label} 与 ${b.label} 的可操作区域交叠。`,
        evidence: {
          kind: "geometry",
          fontScale,
          actionA: a.label,
          actionB: b.label,
          rectA,
          rectB,
          intersection,
          overlapArea: intersection.area,
          overlapRatio: round(smallerArea > 0 ? intersection.area / smallerArea : 0),
          measurements: [
            `重叠面积 ${intersection.area.toFixed(1)}px²`,
            `交叠矩形 ${intersection.width}×${intersection.height}px`,
            `字号缩放 ${Math.round(fontScale * 100)}%`,
          ],
        },
      });
    }
  }
  return findings;
}

export function measureClickability(doc, actions, fontScale) {
  const findings = [];
  for (const action of actions) {
    let actionRect = action.rect;
    let center = centerOf(actionRect);
    let scrolledIntoView = false;
    if (!isInsideViewport(center, action.win)) {
      action.element.scrollIntoView({ block: "center", inline: "nearest" });
      actionRect = normalizeRect(action.element.getBoundingClientRect());
      center = centerOf(actionRect);
      scrolledIntoView = true;
      if (!isInsideViewport(center, action.win)) {
        continue;
      }
    }
    const style = action.win.getComputedStyle(action.element);
    const hitStack = hitElements(doc, center.x, center.y);
    const top = hitStack[0] || null;
    const topBelongsToAction = top ? action.element.contains(top) : false;
    const pointerNone = style.pointerEvents === "none";
    const disabled = Boolean(action.element.disabled || action.element.getAttribute("aria-disabled") === "true");

    if (!pointerNone && !disabled && topBelongsToAction) {
      continue;
    }
    if (disabled && !pointerNone) {
      continue;
    }

    const blockers = hitStack
      .filter((node) => !action.element.contains(node))
      .slice(0, 4)
      .map(describeElement);
    const reason = pointerNone
      ? "pointer-events-none"
      : topBelongsToAction
        ? "disabled"
        : top
          ? "overlay-blocks-center"
          : "hit-test-missed";
    findings.push({
      type: "action-unclickable",
      severity: "warning",
      title: "按钮不可点击",
      message: `${action.label} 的中心点击命中了其他元素。`,
      evidence: {
        kind: "hit-test",
        reason,
        action: action.label,
        center,
        actionRect,
        scrolledIntoView,
        topElement: top ? describeElement(top) : null,
        blockers,
        pointerEvents: style.pointerEvents,
        fontScale,
        measurements: [
          `中心点 (${center.x}, ${center.y})`,
          `局部滚动后命中 ${scrolledIntoView ? "是" : "否"}`,
          `上方元素 ${top ? describeElement(top) : "无"}`,
          `pointer-events: ${style.pointerEvents}`,
        ],
      },
    });
  }
  return findings;
}

function centerOf(rect) {
  return {
    x: round(rect.left + rect.width / 2),
    y: round(rect.top + rect.height / 2),
  };
}

function isInsideViewport(center, win) {
  return center.x >= 0 && center.y >= 0 &&
    center.x <= win.innerWidth && center.y <= win.innerHeight;
}

export function measureDocument(doc, { sampleId, locale, fontScale, width, height }) {
  const win = doc.defaultView;
  const findings = [];
  const notes = [];
  const textElements = collectDirectTextElements(doc);
  const scrollRegions = collectScrollRegions(doc);
  const actions = collectActions(doc, win);

  for (const element of textElements) {
    const evidence = measureOverflow(element, win, fontScale);
    const classified = classifyOverflow({
      ...evidence.scroll,
      clientWidth: evidence.client.width,
      clientHeight: evidence.client.height,
      scrollWidth: evidence.scroll.width,
      scrollHeight: evidence.scroll.height,
      overflowX: evidence.computed.overflowX,
      overflowY: evidence.computed.overflowY,
    });
    if (classified.status === "warning") {
      findings.push({
        type: "truncation",
        severity: "warning",
        title: "文本截断",
        message: `${evidence.element} 的内容被裁剪，存在不可见文本。`,
        evidence: {
          kind: "overflow",
          reason: classified.reason,
          ...evidence,
          measurements: overflowMeasurements(evidence, classified.warningAxis),
        },
      });
    } else if (classified.status === "explained") {
      notes.push(scrollNote(evidence, classified.noteAxis, fontScale));
    } else if (classified.status === "observed") {
      notes.push({
        type: "visible-overflow",
        message: `${evidence.element} 有可见溢出，但未发现裁剪，因此不标记为截断。`,
        evidence,
      });
    }
  }

  for (const region of scrollRegions) {
    const evidence = measureOverflow(region, win, fontScale);
    if (evidence.scroll.height > evidence.client.height + OVERFLOW_EPSILON ||
        evidence.scroll.width > evidence.client.width + OVERFLOW_EPSILON) {
      notes.push(scrollNote(evidence, "region", fontScale));
    }
  }

  findings.push(...measureActionOverlaps(actions, fontScale));
  findings.push(...measureClickability(doc, actions, fontScale));

  const dedupedNotes = dedupeNotes(notes);
  const summary = {
    truncation: findings.filter((item) => item.type === "truncation").length,
    actionOverlap: findings.filter((item) => item.type === "action-overlap").length,
    unclickable: findings.filter((item) => item.type === "action-unclickable").length,
    warnings: findings.length,
    explainedScroll: dedupedNotes.filter((item) => item.type === "scroll-explained").length,
  };
  return {
    sampleId,
    locale,
    viewport: { width, height, fontScale },
    findings,
    notes: dedupedNotes,
    summary,
    checkedActions: actions.length,
    checkedTextBlocks: textElements.length,
  };
}

export function validateEvidence(result) {
  const missing = [];
  for (const finding of result.findings || []) {
    if (finding.severity === "warning" && !finding.evidence) {
      missing.push(finding.type);
    }
  }
  return { valid: missing.length === 0, missing };
}

function collectDirectTextElements(doc) {
  return Array.from(doc.querySelectorAll("body *")).filter((element) => {
    if (!directText(element)) return false;
    if (element.matches("script, style, template, option")) return false;
    if (element.closest("[aria-hidden='true']")) return false;
    const rect = element.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) return false;
    const style = doc.defaultView.getComputedStyle(element);
    return style.display !== "none" && style.visibility !== "hidden";
  });
}

function collectScrollRegions(doc) {
  return Array.from(doc.querySelectorAll("body *")).filter((element) => {
    const style = doc.defaultView.getComputedStyle(element);
    const isScrollable =
      SCROLLING_OVERFLOW.has(style.overflowY) || SCROLLING_OVERFLOW.has(style.overflowX);
    if (!isScrollable) return false;
    return element.scrollHeight > element.clientHeight + OVERFLOW_EPSILON ||
      element.scrollWidth > element.clientWidth + OVERFLOW_EPSILON;
  });
}

function collectActions(doc, win) {
  const seen = new Set();
  return Array.from(doc.querySelectorAll(ACTION_SELECTOR))
    .filter((element) => {
      if (seen.has(element)) return false;
      seen.add(element);
      if (element.closest(ACTION_SELECTOR) !== element) return false;
      const rect = element.getBoundingClientRect();
      if (rect.width <= 0 || rect.height <= 0) return false;
      const style = win.getComputedStyle(element);
      return style.display !== "none" && style.visibility !== "hidden";
    })
    .map((element) => ({
      element,
      win,
      rect: normalizeRect(element.getBoundingClientRect()),
      label: describeElement(element),
    }));
}

function hitElements(doc, x, y) {
  if (typeof doc.elementsFromPoint === "function") {
    return doc.elementsFromPoint(x, y);
  }
  if (typeof doc.elementFromPoint === "function") {
    const hit = doc.elementFromPoint(x, y);
    return hit ? [hit] : [];
  }
  return [];
}

function scrollNote(evidence, axis, fontScale) {
  return {
    type: "scroll-explained",
    message:
      axis === "vertical"
        ? `${evidence.element} 在 ${Math.round(fontScale * 100)}% 字体下出现真实纵向滚动，按可滚动溢出说明，不误报为文本截断。`
        : `${evidence.element} 在 ${Math.round(fontScale * 100)}% 字体下出现真实横向滚动，按可滚动溢出说明，不误报为文本截断。`,
    evidence: {
      kind: "overflow",
      axis,
      ...evidence,
      measurements: [
        `scrollHeight ${evidence.scroll.height}px / clientHeight ${evidence.client.height}px`,
        `scrollWidth ${evidence.scroll.width}px / clientWidth ${evidence.client.width}px`,
        `overflow-y: ${evidence.computed.overflowY}`,
      ],
    },
  };
}

function overflowMeasurements(evidence, axis) {
  if (axis === "vertical") {
    return [
      `scrollHeight ${evidence.scroll.height}px / clientHeight ${evidence.client.height}px`,
      `纵向多出 ${evidence.delta.height.toFixed(1)}px`,
      `overflow-y: ${evidence.computed.overflowY}, white-space: ${evidence.computed.whiteSpace}`,
      `计算字号 ${evidence.computed.fontSize}`,
    ];
  }
  return [
    `scrollWidth ${evidence.scroll.width}px / clientWidth ${evidence.client.width}px`,
    `横向多出 ${evidence.delta.width.toFixed(1)}px`,
    `overflow-x: ${evidence.computed.overflowX}, text-overflow: ${evidence.computed.textOverflow}`,
    `计算字号 ${evidence.computed.fontSize}`,
  ];
}

function dedupeNotes(notes) {
  const seen = new Map();
  for (const note of notes) {
    const key = `${note.type}:${note.evidence?.element || ""}`;
    if (!seen.has(key)) {
      seen.set(key, note);
    }
  }
  return Array.from(seen.values());
}

function directText(element) {
  return Array.from(element.childNodes)
    .filter((node) => node.nodeType === Node.TEXT_NODE)
    .map((node) => node.textContent.trim())
    .filter(Boolean)
    .join(" ");
}

function describeElement(element) {
  if (!element || !element.tagName) return "未知元素";
  const tag = element.tagName.toLowerCase();
  const action = element.getAttribute?.("data-action");
  const classes = Array.from(element.classList || []).slice(0, 2);
  const suffix = action ? `[data-action="${action}"]` : classes.length ? `.${classes.join(".")}` : "";
  const text = directText(element).slice(0, 36);
  return text ? `${tag}${suffix} “${text}”` : `${tag}${suffix}`;
}

function normalizeRect(rect) {
  return {
    left: round(rect.left),
    top: round(rect.top),
    right: round(rect.right),
    bottom: round(rect.bottom),
    width: round(rect.width),
    height: round(rect.height),
  };
}

function round(value) {
  return Math.round(value * 10) / 10;
}
