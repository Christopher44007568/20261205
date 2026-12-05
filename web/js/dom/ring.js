// Applies a draft ring to real controls as a preview overlay. Previews only
// touch data-attributes and CSS custom properties on a dedicated style tag;
// production theme files are never written.

import { withOpacity } from '../core/color.js';

const STYLE_ID = 'fv-preview-style';

export function renderPreviewStyles(policy, scenario, forced) {
  const ring = forced
    ? { ...policy.highContrast, color: '#ffffff', contrastMin: Math.max(policy.highContrast.contrastMin, 7) }
    : policy[scenario] || policy.default;
  const style = getOrCreateStyleTag();
  style.textContent = `
    [data-focus-target]:focus-visible,
    [data-focus-target].fv-keyboard-focus {
      outline: ${ring.width}px ${ring.style} ${withOpacity(ring.color, ring.opacity)};
      outline-offset: ${ring.offset}px;
    }
    [data-focus-target]:focus:not(:focus-visible) {
      outline: ${Math.max(1, ring.width - 1)}px ${ring.style} ${withOpacity(ring.color, Math.min(ring.opacity, 60))};
      outline-offset: ${ring.offset}px;
    }
    body.fv-forced-colors [data-focus-target]:focus-visible {
      outline-color: Highlight;
    }
  `;
  document.body.classList.toggle('fv-forced-colors', Boolean(forced));
  return ring;
}

export function clearPreviewStyles() {
  const style = document.getElementById(STYLE_ID);
  if (style) style.remove();
  document.body.classList.remove('fv-forced-colors');
}

function getOrCreateStyleTag() {
  let style = document.getElementById(STYLE_ID);
  if (!style) {
    style = document.createElement('style');
    style.id = STYLE_ID;
    document.head.appendChild(style);
  }
  return style;
}
