// Pure diagnostic logic shared by the browser detector and the Node test
// suite. No DOM, FontFace or canvas access lives in this file.

export const DIAGNOSTIC = Object.freeze({
  OK: 'ok',
  MISSING_FONT: 'missing-font',
  TIMEOUT: 'timeout',
  MISSING_GLYPH: 'missing-glyph',
});

export const STRATEGIES = Object.freeze(['block', 'swap', 'optional', 'fallback']);

// classifyLoad turns a raw FontFace load attempt into one of the three error
// diagnostics, or ok when the font resolved.
export function classifyLoad({ loaded, errorName, timedOut, hasGlyphCoverage }) {
  if (!loaded) {
    if (timedOut || errorName === 'TimeoutError' || errorName === 'AbortError') {
      return DIAGNOSTIC.TIMEOUT;
    }
    return DIAGNOSTIC.MISSING_FONT;
  }
  if (hasGlyphCoverage === false) {
    return DIAGNOSTIC.MISSING_GLYPH;
  }
  return DIAGNOSTIC.OK;
}

// diffLayout compares fallback and final geometry for one text region.
export function diffLayout(fallbackBox, finalBox, glyphWidthsBefore = [], glyphWidthsAfter = []) {
  const deltaX = round3(finalBox.x - fallbackBox.x);
  const deltaY = round3(finalBox.y - fallbackBox.y);
  const deltaWidth = round3(finalBox.width - fallbackBox.width);
  const deltaHeight = round3(finalBox.height - fallbackBox.height);
  const maxShift = round3(Math.max(Math.abs(deltaX), Math.abs(deltaY),
    Math.abs(deltaWidth), Math.abs(deltaHeight)));

  let shiftedGlyphs = 0;
  const limit = Math.min(glyphWidthsBefore.length, glyphWidthsAfter.length);
  for (let i = 0; i < limit; i += 1) {
    if (Math.abs(glyphWidthsAfter[i] - glyphWidthsBefore[i]) > 0.01) {
      shiftedGlyphs += 1;
    }
  }
  return { deltaX, deltaY, deltaWidth, deltaHeight, maxShift, shiftedGlyphs };
}

// diffReadability compares glyph coverage and ink density independently from
// geometry, so layout shifts and readability changes are reported separately.
export function diffReadability({ missingRunes = [], sampledRunes = [], inkBefore = 0, inkAfter = 0 }) {
  const sampledChars = sampledRunes.length;
  const missingChars = missingRunes.length;
  const coverageRatio = sampledChars === 0 ? 1
    : round3((sampledChars - missingChars) / sampledChars);
  return {
    sampledChars,
    missingChars,
    coverageRatio,
    inkDelta: round3(inkAfter - inkBefore),
    affectedRunes: missingRunes.slice(0, 12),
  };
}

// affectedRegions implements the incremental-update filter: after a change
// (strategy switch, filter change, font update) only regions intersecting the
// supplied dirty rectangles need re-measurement.
export function affectedRegions(regions, dirtyRects) {
  if (!Array.isArray(dirtyRects) || dirtyRects.length === 0) {
    return regions.map((region) => region.id);
  }
  const selected = new Set();
  for (const region of regions) {
    for (const rect of dirtyRects) {
      if (intersects(region.box, rect)) {
        selected.add(region.id);
        break;
      }
    }
  }
  return [...selected];
}

export function intersects(a, b) {
  return !(a.x + a.width < b.x
    || b.x + b.width < a.x
    || a.y + a.height < b.y
    || b.y + b.height < a.y);
}

// pendingWork applies the "only recompute unconfirmed results" rule. A
// measurement marked confirmed is never recomputed; the strategy filter and
// affected-region list narrow the remaining work.
export function pendingWork(measurements, { strategy = '', regionIds = null } = {}) {
  const regionFilter = regionIds === null ? null : new Set(regionIds);
  return measurements
    .filter((m) => !m.confirmed)
    .filter((m) => strategy === '' || m.strategy === strategy)
    .filter((m) => regionFilter === null || regionFilter.has(m.regionId))
    .map((m) => ({ resourceId: m.resourceId, strategy: m.strategy, regionId: m.regionId }));
}

// mergeMeasurement upserts one result keyed by resource/strategy/region,
// mirroring the backend rule that repeated detection never stacks records.
export function mergeMeasurement(list, incoming) {
  const idx = list.findIndex((m) => m.resourceId === incoming.resourceId
    && m.strategy === incoming.strategy
    && m.regionId === incoming.regionId);
  if (idx === -1) {
    return [...list, incoming];
  }
  const copy = list.slice();
  copy[idx] = { ...copy[idx], ...incoming, id: copy[idx].id };
  return copy;
}

// summarizeRollup aggregates layout and readability counters independently.
export function summarizeRollup(measurements) {
  const rollup = {
    total: measurements.length,
    confirmed: 0,
    diagnostics: { ok: 0, 'missing-font': 0, timeout: 0, 'missing-glyph': 0 },
    layout: { affected: 0, maxShift: 0, shiftedGlyphs: 0 },
    readability: { regionsWithMissing: 0, missingChars: 0 },
  };
  for (const m of measurements) {
    if (m.confirmed) rollup.confirmed += 1;
    rollup.diagnostics[m.diagnostic] = (rollup.diagnostics[m.diagnostic] || 0) + 1;
    if (m.layout && m.layout.maxShift > 0.5) {
      rollup.layout.affected += 1;
      rollup.layout.maxShift = Math.max(rollup.layout.maxShift, m.layout.maxShift);
      rollup.layout.shiftedGlyphs += m.layout.shiftedGlyphs || 0;
    }
    if (m.readability && m.readability.missingChars > 0) {
      rollup.readability.regionsWithMissing += 1;
      rollup.readability.missingChars += m.readability.missingChars;
    }
  }
  rollup.layout.maxShift = round3(rollup.layout.maxShift);
  return rollup;
}

export function round3(value) {
  return Math.round(value * 1000) / 1000;
}

// uniqueRunKey collapses repeat detection of the same resource so timers are
// never double-counted.
export function uniqueRunKey(resourceId, strategy) {
  return `${resourceId}::${strategy}`;
}
