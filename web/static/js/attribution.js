// Element identity and container attribution. Every shift record points at
// both the moved target and the nearest layout container that owns it.
import { round2 } from './causes.js';

export function stableSelector(element) {
  if (!isElement(element)) return '';
  if (element.id) return `#${cssEscape(element.id)}`;

  const parts = [];
  let current = element;
  while (isElement(current) && parts.length < 6) {
    let part = current.tagName.toLowerCase();
    if (current.id) {
      part = `#${cssEscape(current.id)}`;
      parts.unshift(part);
      break;
    }
    const parent = current.parentElement;
    if (parent) {
      const siblings = [...parent.children].filter(
        (child) => child.tagName === current.tagName,
      );
      if (siblings.length > 1) {
        part += `:nth-of-type(${siblings.indexOf(current) + 1})`;
      }
    }
    if (current.classList.length > 0) {
      part += `.${[...current.classList].map(cssEscape).join('.')}`;
    }
    parts.unshift(part);
    current = parent;
  }
  return parts.join(' > ');
}

function cssEscape(value) {
  if (typeof CSS !== 'undefined' && CSS.escape) return CSS.escape(value);
  return String(value).replace(/([^a-zA-Z0-9_-])/g, '\\$1');
}

const CONTAINER_SELECTOR = 'main, section, article, aside, header, footer, [data-layout-container]';

// nearestContainer walks up the DOM to the closest structural container.
export function nearestContainer(element) {
  if (!isElement(element)) return null;
  const hit = element.closest(CONTAINER_SELECTOR);
  return hit || element.parentElement || null;
}

export function describeContainer(element) {
  const container = nearestContainer(element);
  if (!container) {
    return { containerId: 'document', containerPath: 'document' };
  }
  return {
    containerId: container.id ? `#${cssEscape(container.id)}` : stableSelector(container),
    containerPath: stableSelector(container),
  };
}

export function describeTarget(element) {
  if (!isElement(element)) {
    return { targetId: 'unknown', targetTag: 'unknown', selector: 'unknown' };
  }
  return {
    targetId: element.id ? `#${cssEscape(element.id)}` : stableSelector(element),
    targetTag: element.tagName.toLowerCase(),
    selector: stableSelector(element),
  };
}

function isElement(value) {
  return Boolean(value && value.nodeType === 1 && typeof value.tagName === 'string');
}

let counter = 0;

export function createRecordId(now = Date.now()) {
  counter += 1;
  return `shift-${now.toString(36)}-${counter.toString(36)}`;
}

// buildRecord assembles the canonical record shape shared with Go samples.
export function buildRecord({
  element,
  cause,
  prevRect,
  nextRect,
  score,
  sessionId,
  version,
  hadRecentInput = false,
  now = new Date().toISOString(),
}) {
  const target = describeTarget(element);
  const container = describeContainer(element);
  return {
    id: createRecordId(),
    sessionId,
    version,
    occurredAt: now,
    cause,
    ...target,
    ...container,
    fromX: round2(prevRect.left),
    fromY: round2(prevRect.top),
    toX: round2(nextRect.left),
    toY: round2(nextRect.top),
    deltaX: round2(nextRect.left - prevRect.left),
    deltaY: round2(nextRect.top - prevRect.top),
    score: round2(score),
    hadRecentInput,
    source: 'browser-live',
  };
}
