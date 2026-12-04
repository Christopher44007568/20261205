// Highlight overlay lives in the top layer via the Popover API, so it never
// joins the page's stacking tree and cannot change page z-order. It draws
// rectangles with absolutely positioned divs and is pointer-transparent.

import { markOwned } from './collector.js';

export class HighlightOverlay {
  constructor() {
    this.el = document.createElement('div');
    this.el.setAttribute('popover', 'manual');
    markOwned(this.el);
    Object.assign(this.el.style, {
      position: 'fixed',
      inset: '0',
      margin: '0',
      border: '0',
      padding: '0',
      background: 'transparent',
      pointerEvents: 'none',
    });
    document.documentElement.appendChild(this.el);
    try {
      this.el.showPopover?.();
    } catch {
      this.el.style.zIndex = '2147483646';
    }
  }

  clear() {
    this.el.replaceChildren();
  }

  _box(rect, color, extra = '') {
    const box = document.createElement('div');
    Object.assign(box.style, {
      position: 'absolute',
      left: `${rect.x}px`,
      top: `${rect.y}px`,
      width: `${rect.width}px`,
      height: `${rect.height}px`,
      outline: `2px solid ${color}`,
      outlineOffset: '-2px',
      background: extra ? `${color}22` : 'transparent',
      boxSizing: 'border-box',
    });
    this.el.appendChild(box);
  }

  render({ selected, occluders = [], clipped = [], analyzer }) {
    this.clear();
    for (const rect of clipped) {
      if (rect) this._box(rect, '#f59e0b', true);
    }
    for (const id of occluders) {
      const rect = analyzer.effectiveRect(id);
      if (rect) this._box(rect, '#ef4444');
    }
    if (selected) {
      const rect = analyzer.effectiveRect(selected);
      if (rect) this._box(rect, '#22d3ee', true);
    }
  }

  destroy() {
    try {
      this.el.hidePopover?.();
    } catch {
      /* fallback host was never in the top layer */
    }
    this.el.remove();
  }
}
