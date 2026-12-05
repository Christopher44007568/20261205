// Undo entries are immutable layout snapshots. A snapshot includes the
// direction, node geometry, selection, and focus target so an undone RTL
// switch returns to the exact prior layout and keyboard location.

export function createHistory(limit = 80) {
  return { undo: [], redo: [], limit };
}

export function recordHistory(history, snapshot) {
  if (!snapshot) return history;
  const undo = [...history.undo, snapshot];
  if (undo.length > history.limit) undo.shift();
  return { undo, redo: [], limit: history.limit };
}

export function canUndo(history) {
  return history.undo.length > 0;
}

export function canRedo(history) {
  return history.redo.length > 0;
}

export function undoHistory(history, currentSnapshot) {
  if (!history.undo.length || !currentSnapshot) {
    return { history, snapshot: null, direction: 'none' };
  }
  const previous = history.undo[history.undo.length - 1];
  return {
    history: {
      undo: history.undo.slice(0, -1),
      redo: [...history.redo, currentSnapshot],
      limit: history.limit,
    },
    snapshot: previous,
    direction: 'undo',
  };
}

export function redoHistory(history, currentSnapshot) {
  if (!history.redo.length || !currentSnapshot) {
    return { history, snapshot: null, direction: 'none' };
  }
  const next = history.redo[history.redo.length - 1];
  return {
    history: {
      undo: [...history.undo, currentSnapshot],
      redo: history.redo.slice(0, -1),
      limit: history.limit,
    },
    snapshot: next,
    direction: 'redo',
  };
}

export function clearHistory(history) {
  return { undo: [], redo: [], limit: history.limit };
}
