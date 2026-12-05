// Truncation detection and localization helpers. The classification is pure
// so Node tests can cover it; the DOM auditor in app.js supplies measurements.

export const OVERFLOW_TOLERANCE_PX = 1;

// Classify a measured label.
// mode 'nowrap': single-line ellipsis -> compare scrollWidth/clientWidth.
// mode 'clamp':  multi-line line-clamp -> compare scrollHeight/clientHeight.
export function isClipped(metrics) {
  const tolerance = OVERFLOW_TOLERANCE_PX;
  if (metrics.mode === 'clamp') {
    return metrics.scrollHeight - metrics.clientHeight > tolerance;
  }
  if (metrics.mode === 'wrap') {
    // Wrapping prose reflows instead of clipping; it is not a truncation target.
    return false;
  }
  return metrics.scrollWidth - metrics.clientWidth > tolerance;
}

export function classifyMetrics(metrics) {
  const clipped = isClipped(metrics);
  return {
    clipped,
    mode: metrics.mode || 'nowrap',
    overflowPx:
      metrics.mode === 'clamp'
        ? Math.max(0, metrics.scrollHeight - metrics.clientHeight)
        : Math.max(0, metrics.scrollWidth - metrics.clientWidth),
  };
}

// Build the audit view model from measured controls.
// controls: [{ id, key, text, metrics, found }]
export function buildAuditItems(controls) {
  return controls
    .map((c) => {
      const classification = c.metrics ? classifyMetrics(c.metrics) : { clipped: false, overflowPx: 0, mode: 'nowrap' };
      return {
        id: c.id,
        key: c.key || '',
        text: c.text || '',
        clipped: Boolean(c.found) && classification.clipped,
        overflowPx: classification.overflowPx,
        mode: classification.mode,
      };
    })
    .filter((c) => c.clipped)
    .sort((a, b) => b.overflowPx - a.overflowPx || a.id.localeCompare(b.id));
}

// Stable selector for locating a control even inside nested scroll containers.
export function controlSelector(id) {
  return `[data-control-id="${String(id).replace(/"/g, '\\"')}"]`;
}

// Summarize audit results for the count badge / tests.
export function summarizeAudit(items) {
  return {
    truncatedCount: items.length,
    ids: items.map((i) => i.id),
    maxOverflow: items.reduce((m, i) => Math.max(m, i.overflowPx), 0),
  };
}
