// Reports freeze a set of evidence records into a named snapshot. Evidence
// referenced by any report cannot be deleted until the report is removed.
export function createReport({ title, recordIds, note, now = Date.now() }) {
  if (!Array.isArray(recordIds) || recordIds.length === 0) {
    throw new Error('a report needs at least one evidence record');
  }
  return {
    id: `report-${now.toString(36)}-${Math.random().toString(36).slice(2, 8)}`,
    title: title || '布局偏移报告',
    note: note || '',
    evidenceIds: [...new Set(recordIds)],
    createdAt: now,
  };
}

export function publishReport(storage, input) {
  const existing = new Set(storage.getRecords().map((rec) => rec.id));
  const validIds = input.recordIds.filter((id) => existing.has(id));
  if (validIds.length === 0) {
    return { published: false, reason: 'no-evidence' };
  }
  const report = createReport({ ...input, recordIds: validIds });
  storage.saveReport(report);
  return { published: true, report };
}

export function reportEvidence(storage, report) {
  const ids = new Set(report.evidenceIds);
  return storage.getRecords().filter((rec) => ids.has(rec.id));
}

export function listReports(storage) {
  return storage.getReports();
}

// removeReport releases its evidence references; the records themselves stay
// untouched unless separately cleared.
export function removeReport(storage, reportId) {
  storage.deleteReport(reportId);
}

export function protectedEvidence(storage) {
  return storage.referencedIds();
}
