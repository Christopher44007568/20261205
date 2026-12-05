import { clampNodePosition, normalizeDirection } from './geometry.js';

export function createState(payload) {
  const nodes = payload.nodes.map((node) => ({ ...node }));
  const edges = payload.edges.map((edge) => ({ ...edge }));
  const byId = nodes.find((node) => node.id === 'triage') || nodes[0] || null;
  return {
    schemaVersion: payload.schemaVersion,
    requestId: payload.requestId,
    canvas: { ...payload.canvas },
    nodes,
    edges,
    statuses: payload.statuses.map((status) => ({ ...status })),
    panels: payload.panels.map((panel) => ({ ...panel, fields: [...panel.fields] })),
    menus: payload.menus.map((menu) => ({ ...menu, items: [...menu.items] })),
    direction: normalizeDirection(payload.direction),
    selectionIds: byId ? [byId.id] : [],
    focusedNodeId: byId ? byId.id : null,
    lastContentFocus: byId ? { kind: 'node', id: byId.id } : null,
    view: 'canvas',
    menuOpen: false,
    revision: 1,
    responseTimeMs: payload.responseTimeMs,
    serverTime: payload.serverTime,
    confirmations: { canvas: null, structure: null },
    archive: [],
    winner: null,
  };
}

export function cloneState(state) {
  return {
    ...state,
    canvas: { ...state.canvas },
    nodes: state.nodes.map((node) => ({ ...node })),
    edges: state.edges.map((edge) => ({ ...edge })),
    statuses: state.statuses.map((status) => ({ ...status })),
    panels: state.panels.map((panel) => ({ ...panel, fields: [...panel.fields] })),
    menus: state.menus.map((menu) => ({ ...menu, items: [...menu.items] })),
    selectionIds: [...state.selectionIds],
    lastContentFocus: state.lastContentFocus ? { ...state.lastContentFocus } : null,
    confirmations: {
      canvas: state.confirmations.canvas ? cloneConfirmation(state.confirmations.canvas) : null,
      structure: state.confirmations.structure ? cloneConfirmation(state.confirmations.structure) : null,
    },
    archive: state.archive.map((entry) => ({
      ...entry,
      layout: entry.layout ? {
        ...entry.layout,
        nodes: entry.layout.nodes.map((node) => ({ ...node })),
        edges: entry.layout.edges.map((edge) => ({ ...edge })),
        selectionIds: [...entry.layout.selectionIds],
        focus: entry.layout.focus ? { ...entry.layout.focus } : null,
        lastContentFocus: entry.layout.lastContentFocus ? { ...entry.layout.lastContentFocus } : null,
      } : null,
    })),
    winner: state.winner ? { ...state.winner } : null,
  };
}

function cloneConfirmation(confirmation) {
  return {
    ...confirmation,
    layout: {
      ...confirmation.layout,
      nodes: confirmation.layout.nodes.map((node) => ({ ...node })),
      edges: confirmation.layout.edges.map((edge) => ({ ...edge })),
      selectionIds: [...confirmation.layout.selectionIds],
      focus: confirmation.layout.focus ? { ...confirmation.layout.focus } : null,
    },
  };
}

export function nodeById(state, id) {
  return state.nodes.find((node) => node.id === id) || null;
}

export function selectedNode(state) {
  const id = state.selectionIds[0] || state.focusedNodeId;
  return id ? nodeById(state, id) : null;
}

export function statusForNode(state, id) {
  return state.statuses.find((status) => status.nodeId === id) || null;
}

export function edgesForNode(state, id) {
  return state.edges.filter((edge) => edge.source === id || edge.target === id);
}

export function isNodeSelected(state, id) {
  return state.selectionIds.includes(id);
}

export function selectNode(state, id, focus = true) {
  if (!nodeById(state, id)) return state;
  return {
    ...state,
    selectionIds: [id],
    focusedNodeId: id,
    lastContentFocus: focus ? { kind: 'node', id } : state.lastContentFocus,
  };
}

export function setView(state, view) {
  const nextView = view === 'structure' ? 'structure' : 'canvas';
  if (state.view === nextView) return state;
  return { ...state, view: nextView };
}

export function setDirection(state, direction) {
  const next = normalizeDirection(direction);
  if (state.direction === next) return state;
  return { ...state, direction: next, revision: state.revision + 1 };
}

export function moveNode(state, id, logicalDx, logicalDy = 0) {
  const node = nodeById(state, id);
  if (!node) return state;
  const nextPosition = clampNodePosition({
    ...node,
    x: node.x + logicalDx,
    y: node.y + logicalDy,
  }, state.canvas);
  if (nextPosition.x === node.x && nextPosition.y === node.y) return state;
  const nodes = state.nodes.map((item) => (
    item.id === id ? { ...item, x: nextPosition.x, y: nextPosition.y } : item
  ));
  return {
    ...state,
    nodes,
    selectionIds: state.selectionIds.filter((selectedId) => nodes.some((item) => item.id === selectedId)),
    focusedNodeId: state.focusedNodeId && nodes.some((item) => item.id === state.focusedNodeId)
      ? state.focusedNodeId
      : id,
    revision: state.revision + 1,
  };
}

export function moveNodeTo(state, id, x, y) {
  const node = nodeById(state, id);
  if (!node) return state;
  const position = clampNodePosition({ ...node, x, y }, state.canvas);
  if (position.x === node.x && position.y === node.y) return state;
  const nodes = state.nodes.map((item) => (
    item.id === id ? { ...item, ...position } : item
  ));
  return { ...state, nodes, revision: state.revision + 1 };
}

// Replaces layout nodes while preserving selection and focus by stable IDs.
export function replaceNodes(state, nodes) {
  const validIds = new Set(nodes.map((node) => node.id));
  return {
    ...state,
    nodes: nodes.map((node) => ({ ...node })),
    selectionIds: state.selectionIds.filter((id) => validIds.has(id)),
    focusedNodeId: state.focusedNodeId && validIds.has(state.focusedNodeId) ? state.focusedNodeId : null,
  };
}

export function captureLayout(state, focus = null) {
  return {
    direction: state.direction,
    nodes: state.nodes.map((node) => ({ ...node })),
    edges: state.edges.map((edge) => ({ ...edge })),
    selectionIds: [...state.selectionIds],
    focusedNodeId: state.focusedNodeId,
    lastContentFocus: state.lastContentFocus ? { ...state.lastContentFocus } : null,
    view: state.view,
    revision: state.revision,
    responseTimeMs: state.responseTimeMs,
    focus: focus ? { ...focus } : (state.lastContentFocus ? { ...state.lastContentFocus } : null),
  };
}

export function restoreLayout(state, snapshot) {
  return {
    ...state,
    direction: normalizeDirection(snapshot.direction),
    nodes: snapshot.nodes.map((node) => ({ ...node })),
    edges: snapshot.edges.map((edge) => ({ ...edge })),
    selectionIds: [...snapshot.selectionIds],
    focusedNodeId: snapshot.focusedNodeId,
    lastContentFocus: snapshot.lastContentFocus ? { ...snapshot.lastContentFocus } : null,
    view: snapshot.view === 'structure' ? 'structure' : 'canvas',
    revision: snapshot.revision,
    responseTimeMs: snapshot.responseTimeMs,
  };
}

export function layoutFingerprint(state) {
  const nodes = [...state.nodes]
    .sort((left, right) => left.id.localeCompare(right.id))
    .map((node) => [node.id, node.x, node.y])
    .join('|');
  const edges = state.edges
    .map((edge) => edge.id)
    .sort()
    .join('|');
  return `${state.direction}:${nodes}:${edges}`;
}
