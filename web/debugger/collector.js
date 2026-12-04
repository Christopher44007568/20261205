// DOM collector: walks the host page and produces plain descriptors for the
// pure analyzer. It never writes styles into page elements and skips every
// node owned by the debugger itself.

const DEBUG_ATTR = 'data-layerdebug-owned';

export function markOwned(root) {
  root.setAttribute(DEBUG_ATTR, '');
}

function isOwned(el) {
  return el.closest(`[${DEBUG_ATTR}]`) ||
    (el.getRootNode && el.getRootNode() instanceof ShadowRoot &&
      el.getRootNode().host && el.getRootNode().host.hasAttribute(DEBUG_ATTR));
}

function parseNumber(value) {
  const n = parseFloat(value);
  return Number.isFinite(n) ? n : null;
}

function isHidden(el, style) {
  if (style.display === 'none' || style.visibility === 'hidden' ||
      style.visibility === 'collapse' || Number(style.opacity) === 0) {
    return true;
  }
  const rect = el.getBoundingClientRect();
  return rect.width === 0 && rect.height === 0;
}

function labelFor(el) {
  const tag = el.tagName ? el.tagName.toLowerCase() : 'node';
  const id = el.id ? `#${el.id}` : '';
  const cls = (el.className && typeof el.className === 'string')
    ? '.' + el.className.trim().split(/\s+/).slice(0, 2).join('.')
    : '';
  return `${tag}${id}${cls}`.slice(0, 80);
}

function clipsContent(el, style) {
  if (style.overflow === 'hidden' || style.overflow === 'clip' ||
      style.overflowX === 'hidden' || style.overflowY === 'hidden' ||
      style.overflowX === 'clip' || style.overflowY === 'clip') {
    return true;
  }
  if (style.contain && /paint|strict|content/.test(style.contain)) return true;
  if (style.clipPath && style.clipPath !== 'none') return true;
  return false;
}

function isScrollable(style) {
  return /(auto|scroll)/.test(`${style.overflow} ${style.overflowX} ${style.overflowY}`);
}

function descriptorFor(el, id, parentId, nearestScId, order) {
  const style = window.getComputedStyle(el);
  const rect = el.getBoundingClientRect();
  const zIndex = style.zIndex === 'auto' ? null : parseNumber(style.zIndex);
  const d = {
    id,
    parentId,
    nearestScId,
    order,
    label: labelFor(el),
    elementRef: el,
    hidden: isHidden(el, style),
    position: style.position,
    zIndex,
    display: style.display,
    float: style.cssFloat,
    opacity: Number(style.opacity),
    isolation: style.isolation,
    mixBlendMode: style.mixBlendMode,
    filter: style.filter,
    transform: style.transform,
    willChange: style.willChange,
    scrollable: isScrollable(style),
    clipsContent: clipsContent(el, style),
    rect: { x: rect.left, y: rect.top, width: rect.width, height: rect.height },
    clipRect: null,
  };
  if (d.clipsContent) {
    d.clipRect = { x: rect.left, y: rect.top, width: rect.width, height: rect.height };
  }
  return d;
}

export function collectDescriptors(root = document.body) {
  const descriptors = [];
  let order = 0;

  const visit = (el, parentId, parentScId) => {
    if (!(el instanceof Element) || isOwned(el)) return;
    const id = `n${order}`;
    const nearestScId = parentScId || 'root';
    const descriptor = descriptorFor(el, id, parentId, nearestScId, order);

    // Hidden nodes stay in the graph: filtering is a view-level concern and
    // must never delete underlying occlusion relations.
    descriptors.push(descriptor);
    order++;

    const createsSc = parentId === null
      ? true
      : detectStackingContext(descriptor);
    visitChildren(el, id, createsSc ? id : nearestScId);
  };

  const visitChildren = (el, parentId, scId) => {
    for (const child of el.children) visit(child, parentId, scId);
  };

  const rootDescriptor = {
    id: 'root',
    parentId: null,
    nearestScId: 'root',
    order: order++,
    label: 'document root',
    elementRef: document.documentElement,
    hidden: false,
    position: 'static',
    zIndex: null,
    display: 'block',
    float: 'none',
    opacity: 1,
    isolation: 'auto',
    mixBlendMode: 'normal',
    filter: 'none',
    transform: 'none',
    willChange: 'auto',
    scrollable: false,
    clipsContent: false,
    rect: { x: 0, y: 0, width: window.innerWidth, height: window.innerHeight },
    clipRect: null,
    rootSc: true,
  };
  descriptors.push(rootDescriptor);
  visitChildren(root, null, 'root');
  return descriptors;
}

function detectStackingContext(d) {
  const positioned = ['absolute', 'relative', 'fixed', 'sticky'].includes(d.position);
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
