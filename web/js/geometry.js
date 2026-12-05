// Logical coordinates never depend on the document direction. RTL rendering
// mirrors each node around the canvas inline axis, and pointer deltas are
// converted back into logical movement before the model is touched.

export function normalizeDirection(value) {
  return value === 'rtl' ? 'rtl' : 'ltr';
}

export function visualX(node, canvasWidth, direction) {
  const dir = normalizeDirection(direction);
  return dir === 'rtl'
    ? canvasWidth - node.x - node.width
    : node.x;
}

export function visualRect(node, canvas, direction) {
  return {
    x: visualX(node, canvas.width, direction),
    y: node.y,
    width: node.width,
    height: node.height,
  };
}

export function visualCenter(node, canvas, direction) {
  const rect = visualRect(node, canvas, direction);
  return {
    x: rect.x + rect.width / 2,
    y: rect.y + rect.height / 2,
  };
}

// Convert a physical pointer movement (CSS pixels) to logical movement.
export function pointerDeltaToLogical(dx, dy, direction) {
  return {
    x: normalizeDirection(direction) === 'rtl' ? -dx : dx,
    y: dy,
  };
}

export function clampNodePosition(node, canvas, padding = 8) {
  const maxX = Math.max(padding, canvas.width - node.width - padding);
  const maxY = Math.max(padding, canvas.height - node.height - padding);
  return {
    x: Math.min(maxX, Math.max(padding, Math.round(node.x))),
    y: Math.min(maxY, Math.max(padding, Math.round(node.y))),
  };
}

export function edgeAnchors(source, target, canvas, direction) {
  const sourceRect = visualRect(source, canvas, direction);
  const targetRect = visualRect(target, canvas, direction);
  const sourceCenter = {
    x: sourceRect.x + sourceRect.width / 2,
    y: sourceRect.y + sourceRect.height / 2,
  };
  const targetCenter = {
    x: targetRect.x + targetRect.width / 2,
    y: targetRect.y + targetRect.height / 2,
  };
  const forward = targetCenter.x >= sourceCenter.x;
  const sourcePoint = {
    x: sourceCenter.x + (forward ? sourceRect.width / 2 : -sourceRect.width / 2),
    y: sourceCenter.y,
  };
  const targetPoint = {
    x: targetCenter.x + (forward ? -targetRect.width / 2 : targetRect.width / 2),
    y: targetCenter.y,
  };
  return { sourcePoint, targetPoint, forward };
}

export function edgeGeometry(source, target, canvas, direction) {
  const { sourcePoint, targetPoint, forward } = edgeAnchors(source, target, canvas, direction);
  const span = Math.max(42, Math.abs(targetPoint.x - sourcePoint.x) * 0.45);
  const bend = forward ? span : -span;
  const cp1 = { x: sourcePoint.x + bend, y: sourcePoint.y };
  const cp2 = { x: targetPoint.x - bend, y: targetPoint.y };

  // Cubic Bézier value at t = 0.5, used to place the edge label.
  const midpoint = {
    x: (sourcePoint.x + 3 * cp1.x + 3 * cp2.x + targetPoint.x) / 8,
    y: (sourcePoint.y + 3 * cp1.y + 3 * cp2.y + targetPoint.y) / 8,
  };
  return {
    sourcePoint,
    targetPoint,
    cp1,
    cp2,
    midpoint,
    d: `M ${sourcePoint.x} ${sourcePoint.y} C ${cp1.x} ${cp1.y}, ${cp2.x} ${cp2.y}, ${targetPoint.x} ${targetPoint.y}`,
  };
}

export function nodeAtLogicalPosition(nodes, x, y) {
  return nodes.find((node) => (
    x >= node.x &&
    x <= node.x + node.width &&
    y >= node.y &&
    y <= node.y + node.height
  )) || null;
}
