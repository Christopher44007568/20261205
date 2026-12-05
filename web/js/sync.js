import { captureLayout, restoreLayout } from './model.js';

function stamp(value) {
  if (typeof value === 'number' && Number.isFinite(value)) return value;
  const parsed = Date.parse(String(value));
  return Number.isFinite(parsed) ? parsed : 0;
}

function archiveKey(entry) {
  return `${entry.view}:${entry.revision}:${entry.confirmedAt}`;
}

function cloneLayout(layout) {
  if (!layout) return null;
  return {
    ...layout,
    nodes: layout.nodes.map((node) => ({ ...node })),
    edges: layout.edges.map((edge) => ({ ...edge })),
    selectionIds: [...layout.selectionIds],
    lastContentFocus: layout.lastContentFocus ? { ...layout.lastContentFocus } : null,
    focus: layout.focus ? { ...layout.focus } : null,
  };
}

function withArchive(archive, entry) {
  const key = archiveKey(entry);
  if (archive.some((item) => archiveKey(item) === key)) return archive;
  return [entry, ...archive].slice(0, 40);
}

export function confirmView(state, view, options = {}) {
  const viewId = view === 'structure' ? 'structure' : 'canvas';
  const now = options.now ?? Date.now();
  const sequence = Math.max(
    state.confirmations.canvas?.sequence ?? 0,
    state.confirmations.structure?.sequence ?? 0,
    0,
  ) + 1;
  const confirmation = {
    view: viewId,
    revision: state.revision,
    confirmedAt: now,
    sequence,
    fingerprint: captureFingerprint(state),
    layout: captureLayout(state, options.focus || null),
  };
  let archive = state.archive;
  const previous = state.confirmations[viewId];
  if (previous && previous.revision < confirmation.revision) {
    archive = withArchive(archive, {
      view: viewId,
      revision: previous.revision,
      confirmedAt: previous.confirmedAt,
      archivedAt: now,
      reason: 'superseded-by-newer-confirmation',
      layout: cloneLayout(previous.layout),
    });
  }
  return {
    ...state,
    archive,
    confirmations: { ...state.confirmations, [viewId]: confirmation },
    winner: null,
  };
}

export function syncViews(state, options = {}) {
  const now = options.now ?? Date.now();
  const canvas = state.confirmations.canvas;
  const structure = state.confirmations.structure;
  if (!canvas || !structure) {
    return {
      state,
      ok: false,
      reason: 'both-views-must-be-confirmed',
      winner: null,
      archived: [],
    };
  }

  const canvasAt = stamp(canvas.confirmedAt);
  const structureAt = stamp(structure.confirmedAt);
  let winner = structure;
  let loser = canvas;
  const hasSequence = Number.isFinite(canvas.sequence) && Number.isFinite(structure.sequence);
  if (hasSequence && canvas.sequence > structure.sequence) {
    winner = canvas;
    loser = structure;
  } else if (!hasSequence && (canvasAt > structureAt || (canvasAt === structureAt && canvas.revision > structure.revision))) {
    winner = canvas;
    loser = structure;
  }
  if (!hasSequence && loser.revision === winner.revision && loser.confirmedAt === winner.confirmedAt) {
    winner = canvas;
    loser = structure;
  }

  const archivedEntry = {
    view: loser.view,
    revision: loser.revision,
    confirmedAt: loser.confirmedAt,
    archivedAt: now,
    reason: 'superseded-by-latest-confirmed-conclusion',
    layout: cloneLayout(loser.layout),
  };
  const winnerInfo = {
    view: winner.view,
    revision: winner.revision,
    confirmedAt: winner.confirmedAt,
  };
  const applied = restoreLayout(state, winner.layout);
  return {
    state: {
      ...applied,
      confirmations: {
        canvas: winner.view === 'canvas' ? winner : null,
        structure: winner.view === 'structure' ? winner : null,
      },
      archive: withArchive(state.archive, archivedEntry),
      winner: winnerInfo,
    },
    ok: true,
    reason: 'latest-confirmed-conclusion-wins',
    winner: winnerInfo,
    archived: [archivedEntry],
  };
}

export function captureFingerprint(state) {
  return state.nodes
    .map((node) => `${node.id}@${node.x},${node.y}`)
    .sort()
    .join('|');
}

export function confirmationLabel(confirmation) {
  if (!confirmation) return '尚未确认';
  return `rev ${confirmation.revision} · ${new Date(confirmation.confirmedAt).toLocaleTimeString('zh-CN', { hour12: false })}`;
}
