// Pure stacking-context helpers operating on plain descriptor objects.
// No DOM access here so the ordering logic can be unit tested in Node.

export function isStackingContext(d) {
  if (d.rootSc) return true;
  if (d.createsStackingContext) return true;
  const positioned = d.position === 'absolute' || d.position === 'relative' ||
    d.position === 'fixed' || d.position === 'sticky';
  if (positioned && typeof d.zIndex === 'number') return true;
  if (d.position === 'fixed' || d.position === 'sticky') return true;
  if (d.isolation === 'isolate') return true;
  if (d.opacity < 1) return true;
  if (d.mixBlendMode && d.mixBlendMode !== 'normal') return true;
  if (d.filter && d.filter !== 'none') return true;
  if (d.transform && d.transform !== 'none') return true;
  if (d.willChange && /transform|opacity|filter|mix-blend-mode/.test(d.willChange)) return true;
  return false;
}

export function stackingReasons(d) {
  const reasons = [];
  if (d.rootSc) reasons.push('root stacking context');
  const positioned = ['absolute', 'relative', 'fixed', 'sticky'].includes(d.position);
  if (positioned && typeof d.zIndex === 'number') {
    reasons.push(`positioned + z-index:${d.zIndex}`);
  }
  if (d.position === 'fixed') reasons.push('position:fixed');
  if (d.position === 'sticky') reasons.push('position:sticky');
  if (d.isolation === 'isolate') reasons.push('isolation:isolate');
  if (d.opacity < 1) reasons.push(`opacity:${d.opacity}`);
  if (d.mixBlendMode && d.mixBlendMode !== 'normal') reasons.push(`mix-blend-mode:${d.mixBlendMode}`);
  if (d.filter && d.filter !== 'none') reasons.push('filter creates context');
  if (d.transform && d.transform !== 'none') reasons.push('transform creates context');
  if (d.willChange && d.willChange !== 'auto') reasons.push(`will-change:${d.willChange}`);
  return reasons;
}

// Classify a scope member into the seven painting phases.
// 0 negative z, 1 block, 2 float, 3 inline, 4 positioned auto / level-0 SC,
// 5 positive z.
function phase(member, sc) {
  if (sc && typeof member.zIndex === 'number') {
    if (member.zIndex < 0) return 0;
    if (member.zIndex > 0) return 5;
    return 4;
  }
  if (member.float && member.float !== 'none') return 2;
  if (member.display === 'inline' || member.display === 'inline-block') return 3;
  return 1;
}

function byTreeOrder(a, b) {
  return a.order - b.order;
}

// Build a flat global paint order. Each stacking context subtree is emitted as
// a contiguous atom at the position where its root element participates in the
// parent scope. Hidden nodes are kept in the order; occlusion filtering handles
// visibility separately so underlying relations are never deleted.
export function buildPaintOrder(descriptors) {
  const byId = new Map(descriptors.map((d) => [d.id, d]));
  const orderIndex = new Map(descriptors.map((d, i) => [d.id, i]));
  const membersOf = new Map();

  for (const d of descriptors) {
    d.order = orderIndex.get(d.id);
    if (!membersOf.has(d.nearestScId)) membersOf.set(d.nearestScId, []);
    if (d.nearestScId !== d.id) membersOf.get(d.nearestScId).push(d);
  }

  const paintOrder = [];
  const visit = (scId) => {
    const root = byId.get(scId);
    if (!root) return;
    paintOrder.push(scId);
    const members = (membersOf.get(scId) || []).slice();
    const buckets = [[], [], [], [], [], []];
    for (const member of members) {
      buckets[phase(member, isStackingContext(member))].push(member);
    }
    for (let i = 0; i < buckets.length; i++) {
      buckets[i].sort(byTreeOrder);
      if (i === 0 || i === 5) {
        buckets[i].sort((a, b) => (a.zIndex - b.zIndex) || (a.order - b.order));
      }
      for (const member of buckets[i]) {
        if (isStackingContext(member)) visit(member.id);
        else paintOrder.push(member.id);
      }
    }
  };

  const root = descriptors.find((d) => d.rootSc) || descriptors[0];
  visit(root.id);
  return paintOrder;
}

export function rectsIntersect(a, b) {
  if (!a || !b || a.width <= 0 || a.height <= 0 || b.width <= 0 || b.height <= 0) return false;
  return a.x < b.x + b.width && a.x + a.width > b.x &&
    a.y < b.y + b.height && a.y + a.height > b.y;
}

export function intersectRect(a, b) {
  if (!a) return b ? { ...b } : null;
  if (!b) return { ...a };
  const x = Math.max(a.x, b.x);
  const y = Math.max(a.y, b.y);
  const right = Math.min(a.x + a.width, b.x + b.width);
  const bottom = Math.min(a.y + a.height, b.y + b.height);
  return { x, y, width: Math.max(0, right - x), height: Math.max(0, bottom - y) };
}
