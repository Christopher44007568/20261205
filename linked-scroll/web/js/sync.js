// Pure scroll-sync helpers. They only consume the mapping table returned by
// the Go service, which keeps per-frame scroll work local and deterministic.

export function locateAnchor(anchors, offset) {
  if (!anchors.length) return null;
  for (const anchor of anchors) {
    if (offset >= anchor.start && offset < anchor.start + anchor.height) {
      return anchor;
    }
  }
  return offset <= 0 ? anchors[0] : anchors[anchors.length - 1];
}

export function findPair(table, sourceSide, blockId) {
  const pairs = table.pairs || [];
  return pairs.find((pair) => pair.sourceId === blockId) || null;
}

// Translate a source scroll offset to a target offset using the table.
// Returns null while linkage is paused so the caller can leave the other
// pane exactly where it is.
export function translateOffset(table, sourceSide, offset, paused) {
  if (paused) return null;
  const sourceAnchors = sourceSide === "left" ? table.leftAnchors : table.rightAnchors;
  const targetHeight = sourceSide === "left" ? table.rightHeight : table.leftHeight;
  const sourceHeight = sourceSide === "left" ? table.leftHeight : table.rightHeight;

  const anchor = locateAnchor(sourceAnchors, offset);
  if (!anchor || sourceHeight <= 0) {
    return { offset: 0, fallback: true, reason: "empty-document", blockId: null };
  }
  const pair = findPair(table, sourceSide, anchor.blockId);
  const ratio = Math.max(0, Math.min(1, offset / sourceHeight));
  const targetOffset = Math.round(ratio * targetHeight * 100) / 100;

  if (!pair) {
    return { offset: targetOffset, fallback: true, reason: "pair-missing", blockId: anchor.blockId };
  }
  return {
    offset: targetOffset,
    fallback: pair.fallback === true,
    reason: pair.reason || "",
    blockId: pair.targetId || null,
  };
}

// Choose a visible target block for an explicit jump. Hidden (collapsed)
// blocks never qualify; callers receive the fallback flag and reason.
export function resolveJump(table, sourceSide, blockId) {
  const sourceAnchors = sourceSide === "left" ? table.leftAnchors : table.rightAnchors;
  const targetAnchors = sourceSide === "left" ? table.rightAnchors : table.leftAnchors;
  const targetHeight = sourceSide === "left" ? table.rightHeight : table.leftHeight;

  const source = sourceAnchors.find((anchor) => anchor.blockId === blockId);
  if (!source) {
    const fallback = nearestAnchor(targetAnchors, 0);
    return fallbackResult(fallback, targetHeight, "source-block-collapsed");
  }
  const pair = findPair(table, sourceSide, blockId);
  if (!pair || !pair.targetId) {
    const fallback = nearestCommon(targetAnchors, source);
    return fallbackResult(fallback, targetHeight, "no-counterpart-nearest-common");
  }
  const target = targetAnchors.find((anchor) => anchor.blockId === pair.targetId);
  if (!target) {
    const fallback = nearestCommon(targetAnchors, source);
    return fallbackResult(fallback, targetHeight, "target-block-collapsed");
  }
  return {
    blockId: target.blockId,
    offset: target.start,
    ratio: round3(target.start / targetHeight),
    fallback: pair.fallback === true,
    reason: pair.reason || "",
  };
}

function fallbackResult(anchor, height, reason) {
  return {
    blockId: anchor ? anchor.blockId : null,
    offset: anchor ? anchor.start : 0,
    ratio: anchor ? round3(anchor.start / height) : 0,
    fallback: true,
    reason,
  };
}

export function nearestAnchor(anchors, offset) {
  if (!anchors.length) return null;
  return anchors.reduce((best, anchor) =>
    Math.abs(anchor.start - offset) < Math.abs(best.start - offset) ? anchor : best);
}

// Nearest common node: prefer an anchor in the same chapter index, otherwise
// the closest chapter heading on the target side.
export function nearestCommon(targetAnchors, sourceAnchor) {
  const chapters = targetAnchors.filter((anchor) => anchor.kind === "chapter");
  if (!chapters.length) return nearestAnchor(targetAnchors, sourceAnchor ? sourceAnchor.start : 0);
  const sourceChapterIndex = chapterIndexOf(targetAnchors, sourceAnchor);
  const chapter = chapters.reduce((best, candidate) =>
    Math.abs(candidate.index - sourceChapterIndex) < Math.abs(best.index - sourceChapterIndex)
      ? candidate : best);
  const inChapter = targetAnchors.filter(
    (anchor) => anchor.chapter === chapter.blockId || anchor.blockId === chapter.blockId);
  return inChapter.length ? nearestAnchor(inChapter, chapter.start) : chapter;
}

function chapterIndexOf(anchors, sourceAnchor) {
  if (!sourceAnchor) return 0;
  const chapter = anchors.find((anchor) => anchor.blockId === sourceAnchor.chapter);
  return chapter ? chapter.index : 0;
}

function round3(value) {
  return Math.round(value * 1000) / 1000;
}

// Throttle scroll events to animation frames so rapid dragging produces at
// most one mapping lookup per frame per pane.
export function createFrameGate() {
  let scheduled = false;
  let queued = null;
  return function gate(callback) {
    queued = callback;
    if (scheduled) return;
    scheduled = true;
    requestAnimationFrame(() => {
      scheduled = false;
      const job = queued;
      queued = null;
      if (job) job();
    });
  };
}
