// LayerAnalyzer: occlusion graph + stacking-context metadata.
// All inputs are plain descriptor objects, so this module is DOM-free and
// unit testable. Recomputation is scoped by stacking-context version numbers:
// changing one z-index only invalidates relations whose contexts changed.

import { buildPaintOrder, isStackingContext, rectsIntersect, intersectRect, stackingReasons } from './stackutil.js';

export class LayerAnalyzer {
  constructor(descriptors = []) {
    this.descriptors = [];
    this.byId = new Map();
    this.paintOrder = [];
    this.paintPosition = new Map();
    this.scopeVersions = new Map();
    this.pairCache = new Map();
    this.setDescriptors(descriptors);
  }

  setDescriptors(descriptors) {
    const previousIds = new Set(this.descriptors.map((d) => d.id));
    const sameStructure = descriptors.length === this.descriptors.length &&
      descriptors.every((d) => previousIds.has(d.id));
    this.descriptors = descriptors.map((d) => ({ ...d }));
    this.byId = new Map(this.descriptors.map((d) => [d.id, d]));
    this._rebuildOrder();
    if (!sameStructure) {
      this.scopeVersions = new Map();
      for (const d of this.descriptors) this.scopeVersions.set(d.id, 1);
      this.pairCache = new Map();
    }
    this._recomputeAll();
  }

  _rebuildOrder() {
    this.paintOrder = buildPaintOrder(this.descriptors);
    this.paintPosition = new Map(this.paintOrder.map((id, i) => [id, i]));
  }

  get(id) {
    return this.byId.get(id) || null;
  }

  listStackingContexts() {
    return this.descriptors.filter(isStackingContext).map((d) => ({
      id: d.id,
      label: d.label,
      zIndex: d.zIndex,
      reasons: stackingReasons(d),
      version: this.scopeVersions.get(d.id) || 0,
    }));
  }

  // Ancestors that influence occlusion: stacking contexts, clippers and
  // scroll containers, from the element up to the root.
  ancestorChain(id) {
    const chain = [];
    let current = this.byId.get(id);
    while (current) {
      chain.push({
        id: current.id,
        label: current.label,
        isStackingContext: isStackingContext(current),
        clips: !!current.clipsContent,
        scrollable: !!current.scrollable,
        zIndex: current.zIndex,
        position: current.position,
      });
      current = current.parentId ? this.byId.get(current.parentId) : null;
    }
    return chain;
  }

  // Effective visible rect after clipping ancestors inside the element's
  // stacking context. Fixed elements escape normal ancestor clipping.
  effectiveRect(id) {
    const d = this.byId.get(id);
    if (!d) return null;
    let rect = { ...d.rect };
    if (d.position === 'fixed') return rect;
    let current = d.parentId ? this.byId.get(d.parentId) : null;
    while (current) {
      if (current.clipsContent && current.clipRect) {
        rect = intersectRect(rect, current.clipRect);
        if (rect.width === 0 || rect.height === 0) break;
      }
      current = current.parentId ? this.byId.get(current.parentId) : null;
    }
    return rect;
  }

  _nearestScId(id) {
    const d = this.byId.get(id);
    return d ? (d.nearestScId || 'root') : 'root';
  }

  // The order of two elements is decided in their nearest common stacking
  // context. A pair's cache signature is therefore the version of that scope
  // plus both nodes' geometry versions for zoom re-measurement.
  _pairSignature(lowerId, upperId) {
    const scope = this._commonScope(lowerId, upperId);
    return `${scope}@${this.scopeVersions.get(scope) || 0}#${lowerId}:${upperId}`;
  }

  _commonScope(aId, bId) {
    const chain = new Set(this._scopeChain(aId));
    for (const scId of this._scopeChain(bId)) {
      if (chain.has(scId)) return scId;
    }
    return 'root';
  }

  _recomputeAll() {
    this.pairCache = new Map();
    const n = this.paintOrder.length;
    for (let i = 0; i < n; i++) {
      for (let j = i + 1; j < n; j++) {
        this._evaluatePair(this.paintOrder[i], this.paintOrder[j]);
      }
    }
  }

  _evaluatePair(lowerId, upperId) {
    const lower = this.byId.get(lowerId);
    const upper = this.byId.get(upperId);
    if (!lower || !upper) return;
    const key = `${lowerId}::${upperId}`;
    const signature = this._pairSignature(lowerId, upperId);
    const cached = this.pairCache.get(key);
    if (cached && cached.signature === signature) return;

    const lowerRect = this.effectiveRect(lowerId);
    const upperRect = this.effectiveRect(upperId);
    let relation = null;
    if (lowerRect && upperRect && rectsIntersect(lowerRect, upperRect)) {
      const overlap = intersectRect(lowerRect, upperRect);
      const lowerArea = lowerRect.width * lowerRect.height || 1;
      relation = {
        key,
        lowerId,
        upperId,
        signature,
        overlap,
        coveredRatio: (overlap.width * overlap.height) / lowerArea,
        lowerHidden: !!lower.hidden,
        upperHidden: !!upper.hidden,
      };
    } else {
      relation = { key, lowerId, upperId, signature, overlap: null, coveredRatio: 0,
        lowerHidden: !!lower.hidden, upperHidden: !!upper.hidden };
    }
    this.pairCache.set(key, relation);
  }

  // Apply a z-index edit and recompute only relations touching the contexts
  // whose order can change. Returns the list of affected stacking-context ids.
  applyZIndexChange(id, zIndex) {
    const d = this.byId.get(id);
    if (!d) return [];
    const affected = new Set([this._nearestScId(id)]);
    d.zIndex = zIndex === null || zIndex === '' ? null : Number(zIndex);
    this._rebuildOrder();
    for (const scId of affected) this._bumpScope(scId);
    this._recomputeAffected(affected);
    return [...affected];
  }

  _bumpScope(scId) {
    this.scopeVersions.set(scId, (this.scopeVersions.get(scId) || 0) + 1);
  }

  _scopeChain(id) {
    const ids = [];
    let current = this.byId.get(id);
    while (current) {
      if (isStackingContext(current)) ids.push(current.id);
      current = current.parentId ? this.byId.get(current.parentId) : null;
    }
    return ids;
  }

  _recomputeAffected(affectedScopes) {
    const n = this.paintOrder.length;
    const validKeys = new Set();
    for (let i = 0; i < n; i++) {
      for (let j = i + 1; j < n; j++) {
        const lowerId = this.paintOrder[i];
        const upperId = this.paintOrder[j];
        const scope = this._commonScope(lowerId, upperId);
        const pairKey = `${lowerId}::${upperId}`;
        validKeys.add(pairKey);
        if (affectedScopes.has(scope)) this._evaluatePair(lowerId, upperId);
      }
    }
    for (const key of this.pairCache.keys()) {
      if (!validKeys.has(key)) this.pairCache.delete(key);
    }
  }

  occlusionFor(id, { includeHidden = true } = {}) {
    const covers = [];
    const coveredBy = [];
    for (const pair of this.pairCache.values()) {
      if (!pair.overlap) continue;
      if (!includeHidden && (pair.lowerHidden || pair.upperHidden)) continue;
      if (pair.upperId === id) covers.push(pair);
      if (pair.lowerId === id) coveredBy.push(pair);
    }
    return {
      covers: covers.sort((a, b) => b.coveredRatio - a.coveredRatio),
      coveredBy: coveredBy.sort((a, b) => b.coveredRatio - a.coveredRatio),
    };
  }

  // Zoom/resize only changes geometry; keep the paint order and bump every
  // scope so pair geometry is re-measured on demand.
  geometryChanged() {
    for (const scId of this.scopeVersions.keys()) {
      this.scopeVersions.set(scId, (this.scopeVersions.get(scId) || 0) + 1);
    }
    this._recomputeAll();
  }

  stats() {
    let overlapping = 0;
    let visibleOverlapping = 0;
    for (const pair of this.pairCache.values()) {
      if (!pair.overlap) continue;
      overlapping++;
      if (!pair.lowerHidden && !pair.upperHidden) visibleOverlapping++;
    }
    return {
      nodes: this.descriptors.length,
      pairs: this.pairCache.size,
      overlapping,
      visibleOverlapping,
    };
  }
}
