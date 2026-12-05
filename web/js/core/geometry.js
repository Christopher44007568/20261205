// Pure geometry for focus-ring placement and real occlusion analysis.
// All rectangles use { x, y, width, height } like DOMRectReadOnly.

export function expandRect(rect, amount) {
  return {
    x: rect.x - amount,
    y: rect.y - amount,
    width: rect.width + amount * 2,
    height: rect.height + amount * 2,
  };
}

export function rectsIntersect(a, b) {
  return (
    a.x < b.x + b.width &&
    a.x + a.width > b.x &&
    a.y < b.y + b.height &&
    a.y + a.height > b.y
  );
}

export function intersectionRect(a, b) {
  if (!rectsIntersect(a, b)) return null;
  const x = Math.max(a.x, b.x);
  const y = Math.max(a.y, b.y);
  const right = Math.min(a.x + a.width, b.x + b.width);
  const bottom = Math.min(a.y + a.height, b.y + b.height);
  return { x, y, width: right - x, height: bottom - y };
}

export function rectArea(rect) {
  return Math.max(0, rect.width) * Math.max(0, rect.height);
}

// The ring occupies the band between the offset edge and offset + width edge.
// A negative offset places the band inside the target; width is always positive
// so edge(offset) is the inner rect and edge(offset+width) the outer rect.
export function ringBand(rect, ring) {
  const inner = expandRect(rect, ring.offset);
  const outer = expandRect(rect, ring.offset + ring.width);
  return { outer, inner };
}

export function clampRectTo(rect, clip) {
  const x = Math.max(rect.x, clip.x);
  const y = Math.max(rect.y, clip.y);
  const right = Math.min(rect.x + rect.width, clip.x + clip.width);
  const bottom = Math.min(rect.y + rect.height, clip.y + clip.height);
  if (right <= x || bottom <= y) return null;
  return { x, y, width: right - x, height: bottom - y };
}

// Ring area after scroll-container clipping. A negative offset still renders a
// visible band outside the target edge, so clipping uses the outer edge.
export function visibleRingArea(rect, ring, clips) {
  const { outer, inner } = ringBand(rect, ring);
  let outerVisible = outer;
  for (const clip of clips) {
    outerVisible = outerVisible && clampRectTo(outerVisible, clip);
    if (!outerVisible) return 0;
  }
  const innerVisible = rectsIntersect(inner, outerVisible) ? clampRectTo(inner, outerVisible) : null;
  const outerArea = rectArea(outerVisible);
  const innerArea = innerVisible ? rectArea(innerVisible) : 0;
  return Math.max(0, outerArea - innerArea);
}

// Analyze how much of the ring band is hidden by siblings or scroll clips.
// candidates are { id, rect, zIndex } for elements painted above the target.
export function analyzeOcclusion(rect, ring, candidates, clips) {
  const { outer, inner } = ringBand(rect, ring);
  const fullArea = Math.max(0, rectArea(outer) - rectArea(inner));
  if (fullArea === 0) {
    return { fullArea: 0, blockedArea: 0, ratio: 1, clipped: false, blockers: [] };
  }

  let workArea = fullArea;
  const blockers = [];

  // Scroll containers clip the ring first.
  let clippedOuter = outer;
  let clipped = false;
  for (const clip of clips) {
    const next = clampRectTo(clippedOuter, clip);
    if (!next || rectArea(next) < rectArea(clippedOuter) - 0.001) clipped = true;
    clippedOuter = next;
    if (!clippedOuter) break;
  }
  if (!clippedOuter) {
    return { fullArea, blockedArea: fullArea, ratio: 0, clipped: true, blockers: [] };
  }
  const clippedInner = rectsIntersect(inner, clippedOuter) ? clampRectTo(inner, clippedOuter) : null;
  workArea = rectArea(clippedOuter) - (clippedInner ? rectArea(clippedInner) : 0);

  for (const candidate of candidates) {
    const overlap = intersectionRect(clippedOuter, candidate.rect);
    if (!overlap) continue;
    const innerOverlap = clippedInner ? intersectionRect(clippedInner, candidate.rect) : null;
    const blocked = rectArea(overlap) - (innerOverlap ? rectArea(innerOverlap) : 0);
    if (blocked <= 0.01) continue;
    blockers.push({ id: candidate.id, blockedArea: round2(blocked), zIndex: candidate.zIndex });
    workArea -= blocked;
  }

  const visibleArea = Math.max(0, workArea);
  return {
    fullArea: round2(fullArea),
    blockedArea: round2(Math.max(0, fullArea - visibleArea)),
    ratio: round1(visibleArea / fullArea),
    clipped,
    blockers,
  };
}

function round2(n) {
  return Math.round(n * 100) / 100;
}

function round1(n) {
  return Math.round(n * 1000) / 1000;
}
