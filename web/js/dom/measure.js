// DOM measurement: converts real rendered controls into the pure analyzer's
// input model, including scroll clipping and actual painted occluders.

import { isVisible as modelVisible } from '../core/analysis.js';

function toPlainRect(domRect) {
  return { x: domRect.x, y: domRect.y, width: domRect.width, height: domRect.height };
}

function effectiveBackground(element) {
  let node = element;
  while (node && node !== document.documentElement) {
    const bg = getComputedStyle(node).backgroundColor;
    if (bg && bg !== 'rgba(0, 0, 0, 0)' && bg !== 'transparent') return bg;
    node = node.parentElement;
  }
  return '#ffffff';
}

function isActuallyHidden(element) {
  const style = getComputedStyle(element);
  if (style.display === 'none' || style.visibility === 'hidden' || style.opacity === '0') return true;
  const rect = element.getBoundingClientRect();
  return rect.width === 0 || rect.height === 0;
}

function scrollClipsFor(element) {
  const clips = [];
  let node = element.parentElement;
  while (node) {
    const style = getComputedStyle(node);
    const clipsContent = /(auto|scroll|hidden|clip)/.test(style.overflow + style.overflowX + style.overflowY);
    if (clipsContent) {
      clips.push(toPlainRect(node.getBoundingClientRect()));
    }
    node = node.parentElement;
  }
  return clips;
}

function occludersFor(element, rect) {
  // elementFromPoint probes the ring band's four edge midpoints. When the
  // topmost element at a probe point is neither the target nor one of its
  // descendants, it genuinely paints over the ring.
  const probes = [
    { x: rect.x + rect.width / 2, y: rect.y - 1 },
    { x: rect.x + rect.width / 2, y: rect.y + rect.height + 1 },
    { x: rect.x - 1, y: rect.y + rect.height / 2 },
    { x: rect.x + rect.width + 1, y: rect.y + rect.height / 2 },
  ];
  const found = new Map();
  for (const point of probes) {
    if (point.x < 0 || point.y < 0) continue;
    const top = document.elementFromPoint(point.x, point.y);
    if (!top || top === element || element.contains(top)) continue;
    if (!found.has(top)) {
      found.set(top, {
        id: top.id || top.dataset.testId || top.tagName.toLowerCase(),
        rect: toPlainRect(top.getBoundingClientRect()),
        zIndex: Number(getComputedStyle(top).zIndex) || 0,
      });
    }
  }
  return [...found.values()];
}

export function measureControl(element) {
  const rect = toPlainRect(element.getBoundingClientRect());
  const hidden = isActuallyHidden(element);
  const style = getComputedStyle(element);
  return {
    id: element.id || element.dataset.testId || element.tagName.toLowerCase(),
    label: element.dataset.label || element.getAttribute('aria-label') || element.textContent?.trim().slice(0, 40) || element.id,
    visible: !hidden,
    display: style.display,
    visibility: style.visibility,
    opacity: Number(style.opacity),
    rect,
    background: effectiveBackground(element),
    interactive: element.matches('button, a, input, select, textarea, [tabindex], [role="button"]'),
    clips: hidden ? [] : scrollClipsFor(element),
    occluders: hidden ? [] : occludersFor(element, rect),
  };
}

export function measureScene(scope) {
  const controls = [...scope.querySelectorAll('[data-focus-target]')];
  return controls.map(measureControl).filter((entry) => modelVisible(entry) || entry.visible === false);
}

export function forcedColorsActive() {
  return window.matchMedia('(forced-colors: active)').matches;
}
