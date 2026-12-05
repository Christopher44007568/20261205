// Filtering is presentation-only: it derives a view from stored records and
// never pauses collection or rewrites the record log.
export const EMPTY_FILTERS = Object.freeze({
  causes: Object.freeze([]),
  containerId: '',
  selector: '',
  sessionId: '',
});

export function normalizeFilters(input = {}) {
  return {
    causes: Array.isArray(input.causes) ? [...input.causes] : [],
    containerId: typeof input.containerId === 'string' ? input.containerId : '',
    selector: typeof input.selector === 'string' ? input.selector : '',
    sessionId: typeof input.sessionId === 'string' ? input.sessionId : '',
  };
}

export function applyFilters(records, filters) {
  const f = normalizeFilters(filters);
  const causeSet = new Set(f.causes);
  const selector = f.selector.trim().toLowerCase();
  const container = f.containerId.trim().toLowerCase();
  const session = f.sessionId.trim().toLowerCase();

  return records.filter((rec) => {
    if (causeSet.size > 0 && !causeSet.has(rec.cause)) return false;
    if (container && !String(rec.containerId || '').toLowerCase().includes(container)) return false;
    if (selector && !String(rec.selector || '').toLowerCase().includes(selector)) return false;
    if (session && !String(rec.sessionId || '').toLowerCase().includes(session)) return false;
    return true;
  });
}

// availableContainers powers the container filter dropdown without requiring
// a DOM round trip.
export function availableContainers(records) {
  const seen = new Map();
  for (const rec of records) {
    if (!rec.containerId) continue;
    seen.set(rec.containerId, rec.containerPath || rec.containerId);
  }
  return [...seen.entries()].map(([id, path]) => ({ id, path }));
}

export function isFilterActive(filters) {
  const f = normalizeFilters(filters);
  return f.causes.length > 0 || f.containerId !== '' || f.selector !== '' || f.sessionId !== '';
}
