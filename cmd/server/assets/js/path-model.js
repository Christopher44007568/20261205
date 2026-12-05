// Pure return-path history model. No DOM access here so the same logic runs
// under Node's test runner and in the browser.

import { EVENT_META } from './version.js';

export const HISTORY_LIMIT = 200;

export function createPathState() {
  return {
    records: [],
    cursor: -1,
    browseMode: false,
    contentVersion: 0,
  };
}

let recordSeq = 0;

// Build a path record from an event payload. `source` is the captured actual
// focus source; `returnTarget` is the point this transition points back to.
export function createRecord({
  kind,
  layerId,
  layerTitle,
  pageId = '',
  pageTitle = '',
  source,
  destination = null,
  returnTarget = null,
  batchId = null,
  epoch = 0,
  now = () => Date.now(),
}) {
  recordSeq += 1;
  return {
    seq: recordSeq,
    id: `rec-${recordSeq}`,
    kind,
    kindLabel: EVENT_META[kind]?.label ?? kind,
    layerId,
    layerTitle,
    pageId,
    pageTitle,
    source,
    destination,
    returnTarget,
    validity: 'pending',
    resolution: null,
    batchId,
    epoch,
    at: now(),
  };
}

// Append a record. The cursor follows the newest record only when the user
// was already at the tail (or had no selection); inspecting old history is
// never hijacked by a new event.
export function appendRecord(state, record) {
  const records = [...state.records, record].slice(-HISTORY_LIMIT);
  const tailIndex = records.length - 1;
  const wasAtTail = state.cursor === -1 || state.cursor === state.records.length - 1;
  return {
    ...state,
    records,
    cursor: wasAtTail ? tailIndex : Math.min(state.cursor, records.length - 1),
  };
}

export function moveCursor(state, delta) {
  const count = state.records.length;
  if (count === 0) return { ...state, cursor: -1 };
  const current = state.cursor < 0 ? count - 1 : state.cursor;
  const next = Math.max(0, Math.min(count - 1, current + delta));
  return { ...state, cursor: next };
}

export function selectCursor(state, index) {
  if (index < 0 || index >= state.records.length) return state;
  return { ...state, cursor: index };
}

export function setBrowseMode(state, enabled) {
  return { ...state, browseMode: Boolean(enabled) };
}

export function selectedRecord(state) {
  return state.cursor >= 0 ? state.records[state.cursor] ?? null : null;
}

// Classify a return target through an injected lookup:
//   lookup(desc) -> node-ish or null ; isUsable(node) -> boolean
// This mirrors focus.resolveReturnTarget but stays DOM-free for tests.
export function classifyTarget(target, lookup, isUsable = () => true) {
  if (!target) return { status: 'missing', node: null, ancestor: null };
  const exact = lookup(target);
  if (exact && isUsable(exact)) {
    return { status: 'valid', node: exact, ancestor: target.ancestorChain?.[0] ?? null };
  }
  const chain = target.ancestorChain ?? [];
  for (let i = 1; i < chain.length; i += 1) {
    const desc = chain[i];
    if (!desc?.key && !desc?.id) continue;
    const candidate = lookup(desc);
    if (candidate && isUsable(candidate)) {
      return { status: 'ancestor', node: candidate, ancestor: desc, distance: i };
    }
  }
  return { status: 'missing', node: null, ancestor: null };
}

// Mark a record with its resolution result (immutable update).
export function withResolution(state, recordId, resolution) {
  return {
    ...state,
    records: state.records.map((rec) => (
      rec.id === recordId
        ? { ...rec, validity: resolution.status, resolution: summarizeResolution(resolution) }
        : rec
    )),
  };
}

function summarizeResolution(resolution) {
  if (!resolution) return null;
  return {
    status: resolution.status,
    ancestorLabel: resolution.ancestor?.label ?? null,
    ancestorKey: resolution.ancestor?.key ?? null,
    distance: resolution.distance ?? null,
  };
}

// Build the visual path-tree rows from the live modal stack.
// stack: [{ id, title, depth, page:{id,title}, opener:{label}, lastKind, lastSeq }]
export function buildPathTree(stack) {
  const rows = [];
  rows.push({
    id: 'root-page',
    depth: 0,
    kind: 'page',
    title: '工作台页面',
    subtitle: '最初触发控件所在页面',
    eventKind: null,
  });
  for (const layer of stack) {
    rows.push({
      id: layer.id,
      depth: layer.depth ?? 1,
      kind: 'layer',
      title: layer.title,
      subtitle: layer.page ? `当前页：${layer.page.title}` : '',
      openerLabel: layer.opener?.label ?? '未知触发控件',
      eventKind: layer.lastKind ?? EventMeta(layer),
      recordSeq: layer.lastSeq ?? null,
      validity: layer.openerValidity ?? 'pending',
      ancestorLabel: layer.openerAncestorLabel ?? null,
    });
  }
  return rows;
}

function EventMeta(layer) {
  return layer.lastKind || 'open';
}

// Reconcile a client batch snapshot against the Go server ledger snapshot.
// Returns per-branch differences and a boolean match. Branch result versions
// are compared so frontend/backend version drift is visible.
export function reconcileLedgers(clientBatch, serverBatch) {
  const differences = [];
  if (!clientBatch || !serverBatch) {
    return { match: false, differences: [{ field: 'batch', client: !!clientBatch, server: !!serverBatch }] };
  }
  const serverById = new Map((serverBatch.branches ?? []).map((b) => [b.id, b]));
  const clientById = new Map((clientBatch.branches ?? []).map((b) => [b.id, b]));
  for (const [id, cb] of clientById) {
    const sb = serverById.get(id);
    if (!sb) {
      differences.push({ branchId: id, field: 'presence', client: 'present', server: 'missing' });
      continue;
    }
    const cStatus = cb.status;
    const sStatus = sb.status;
    if (cStatus !== sStatus) {
      differences.push({ branchId: id, field: 'status', client: cStatus, server: sStatus });
    }
    const cVer = cb.responseVersion ?? cb.result?.responseVersion ?? null;
    const sVer = sb.responseVersion ?? null;
    if (cVer && sVer && cVer !== sVer) {
      differences.push({ branchId: id, field: 'responseVersion', client: cVer, server: sVer });
    }
  }
  for (const id of serverById.keys()) {
    if (!clientById.has(id)) {
      differences.push({ branchId: id, field: 'presence', client: 'missing', server: 'present' });
    }
  }
  return { match: differences.length === 0, differences };
}

export function summarizeLedger(batch) {
  if (!batch) return { total: 0, succeeded: [], failed: [], pending: [] };
  const branches = batch.branches ?? [];
  return {
    total: branches.length,
    succeeded: branches.filter((b) => b.status === 'succeeded'),
    failed: branches.filter((b) => b.status === 'failed'),
    pending: branches.filter((b) => b.status === 'pending' || b.status === 'running'),
  };
}
