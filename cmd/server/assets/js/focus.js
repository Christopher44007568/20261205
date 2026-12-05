// Focus-source descriptors and return-target resolution.
//
// The visualizer records the *actual* active element at every open / switch /
// close / cancel event (never a guessed selector). Descriptors carry a stable
// focus key plus the full ancestor chain so a removed return point can be
// mapped to its nearest still-legal ancestor after content changes.

export const BODY_KEY = '__body__';

function normalizeText(value) {
  return String(value ?? '').replace(/\s+/g, ' ').trim();
}

function accessibleName(el) {
  if (!el || typeof el.getAttribute !== 'function') return '';
  const ariaLabel = normalizeText(el.getAttribute('aria-label'));
  if (ariaLabel) return ariaLabel;
  const labelledBy = el.getAttribute('aria-labelledby');
  if (labelledBy && typeof el.ownerDocument?.getElementById === 'function') {
    const parts = labelledBy.split(/\s+/).map((id) => {
      const node = el.ownerDocument.getElementById(id);
      return node ? normalizeText(node.textContent) : '';
    }).filter(Boolean);
    if (parts.length) return parts.join(' ');
  }
  const title = normalizeText(el.getAttribute('title'));
  if (title) return title;
  if (el.tagName === 'IMG') return normalizeText(el.getAttribute('alt'));
  if (el.tagName === 'INPUT') {
    return normalizeText(el.getAttribute('aria-label') || el.placeholder || el.name || '输入框');
  }
  const text = normalizeText(el.textContent);
  if (text) return text.slice(0, 48);
  const value = normalizeText(el.value);
  if (value) return value.slice(0, 48);
  return '';
}

// Stable resolution key for an element. Prefer explicit data-focus-key,
// then id, then data-control-id.
export function focusKeyOf(el) {
  if (!el || typeof el.getAttribute !== 'function') return null;
  const explicit = el.getAttribute('data-focus-key');
  if (explicit) return { key: explicit, keyKind: 'data-focus-key' };
  if (el.id) return { key: el.id, keyKind: 'id' };
  const controlId = el.getAttribute('data-control-id');
  if (controlId) return { key: controlId, keyKind: 'data-control-id' };
  return null;
}

function describeChain(el, limit = 8) {
  const chain = [];
  let node = el;
  let depth = 0;
  while (node && depth < limit) {
    const fk = focusKeyOf(node);
    chain.push({
      key: fk?.key ?? null,
      keyKind: fk?.keyKind ?? null,
      tag: (node.tagName || '').toLowerCase(),
      id: node.id || '',
      controlId: node.getAttribute?.('data-control-id') || '',
      label: accessibleName(node).slice(0, 40),
    });
    node = node.parentElement || null;
    depth += 1;
  }
  return chain;
}

// Describe any element-like object (works with real DOM nodes and test stubs).
export function describeElement(el) {
  if (!el) {
    return { kind: 'none', label: '无焦点元素', key: null, keyKind: null, tag: '', id: '', controlId: '', selector: '', ancestorChain: [] };
  }
  if (el === (el.ownerDocument?.body ?? null) || el.tagName === 'BODY') {
    return {
      kind: 'body',
      label: '页面主体',
      key: BODY_KEY,
      keyKind: 'body',
      tag: 'body',
      id: el.id || '',
      controlId: '',
      selector: 'body',
      ancestorChain: [{ key: BODY_KEY, keyKind: 'body', tag: 'body', id: el.id || '', controlId: '', label: '页面主体' }],
    };
  }
  const fk = focusKeyOf(el);
  const label = accessibleName(el) || `${(el.tagName || 'element').toLowerCase()} 控件`;
  let selector = '';
  if (fk) {
    selector = fk.keyKind === 'id' ? `#${cssEscape(fk.key)}` : `[data-focus-key="${cssAttr(fk.key)}"]`;
    if (fk.keyKind === 'data-control-id') selector = `[data-control-id="${cssAttr(fk.key)}"]`;
  } else {
    selector = `${(el.tagName || 'div').toLowerCase()}${el.id ? `#${cssEscape(el.id)}` : ''}`;
  }
  return {
    kind: 'element',
    tag: (el.tagName || '').toLowerCase(),
    id: el.id || '',
    controlId: el.getAttribute?.('data-control-id') || '',
    key: fk?.key ?? null,
    keyKind: fk?.keyKind ?? null,
    label,
    selector,
    ancestorChain: describeChain(el),
  };
}

function cssEscape(value) {
  return String(value).replace(/[^a-zA-Z0-9_-]/g, (ch) => `\\${ch}`);
}

function cssAttr(value) {
  return String(value).replace(/"/g, '\\"');
}

// Capture the actual current focus source. Call this synchronously at the
// very start of an action handler, before any focus movement.
export function captureFocusSource(doc = globalThis.document) {
  const active = doc?.activeElement ?? null;
  if (!active || active === doc.body || active.tagName === 'BODY' || active.tagName === 'HTML') {
    return describeElement(doc?.body ?? active);
  }
  return describeElement(active);
}

// Build a serializable return target from a captured focus source.
export function targetFromSource(source) {
  return {
    key: source.key,
    keyKind: source.keyKind,
    label: source.label,
    tag: source.tag,
    selector: source.selector,
    ancestorChain: Array.isArray(source.ancestorChain) ? source.ancestorChain : [],
    capturedLabel: source.label,
  };
}

// Look up a descriptor in a real document.
export function lookupDescriptor(doc, desc) {
  if (!desc || !doc) return null;
  if (desc.keyKind === 'body' || desc.key === BODY_KEY) return doc.body ?? null;
  let el = null;
  if (desc.keyKind === 'id' && desc.key) {
    el = doc.getElementById(desc.key);
  } else if (desc.key) {
    const attr = desc.keyKind === 'data-control-id' ? 'data-control-id' : 'data-focus-key';
    el = doc.querySelector(`[${attr}="${cssAttr(desc.key)}"]`);
  } else if (desc.selector) {
    try { el = doc.querySelector(desc.selector); } catch { el = null; }
  }
  if (el && el.isConnected === false) return null;
  return el;
}

export function isUsable(el) {
  if (!el || el.isConnected === false) return false;
  if (el.disabled) return false;
  // Hidden via [hidden] or display:none / visibility:hidden.
  if (el.hasAttribute?.('hidden')) return false;
  const win = el.ownerDocument?.defaultView;
  if (win && typeof win.getComputedStyle === 'function') {
    const style = win.getComputedStyle(el);
    if (style.display === 'none' || style.visibility === 'hidden' || Number(style.opacity) === 0) return false;
  }
  return true;
}

// Resolve a return target. When the exact point is gone (content changed),
// walk the captured ancestor chain nearest-first and return the first still
// legal ancestor. Never falls back to body/top-of-page automatically.
//
// Returns { status: 'valid'|'ancestor'|'missing', element, ancestor }.
export function resolveReturnTarget(target, doc = globalThis.document) {
  if (!target) return { status: 'missing', element: null, ancestor: null };
  const exact = lookupDescriptor(doc, target);
  if (exact && isUsable(exact)) {
    return { status: 'valid', element: exact, ancestor: target.ancestorChain?.[0] ?? null };
  }
  const chain = target.ancestorChain ?? [];
  for (let i = 1; i < chain.length; i += 1) {
    const ancestorDesc = chain[i];
    if (!ancestorDesc?.key && !ancestorDesc?.id) continue;
    const candidate = lookupDescriptor(doc, ancestorDesc);
    if (candidate && isUsable(candidate)) {
      return { status: 'ancestor', element: candidate, ancestor: ancestorDesc, distance: i };
    }
  }
  // Last resort: the documented root region key if the chain did not include
  // a resolvable descriptor (e.g. unstubbed environments).
  const rootRegion = doc?.querySelector?.('[data-focus-key="region-app-root"]');
  if (rootRegion && isUsable(rootRegion)) {
    return {
      status: 'ancestor', element: rootRegion,
      ancestor: { key: 'region-app-root', keyKind: 'data-focus-key', tag: 'main', label: '应用根区域' },
      distance: 99,
    };
  }
  return { status: 'missing', element: null, ancestor: null };
}

// Restore focus to a resolved target. Returns the element that received focus
// or null when nothing could be resolved. The caller decides whether to
// highlight the ancestor (the visualizer does) — this function never scrolls
// to the top and never focuses body as a fallback.
export function restoreFocus(resolution, { preventScroll = true } = {}) {
  const el = resolution?.element;
  if (!el || typeof el.focus !== 'function') return null;
  try {
    el.focus({ preventScroll });
  } catch {
    try { el.focus(); } catch { return null; }
  }
  return el;
}
