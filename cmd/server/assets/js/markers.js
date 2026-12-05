// On-page focus markers, ancestor badges and toasts. These are the visual
// "mark the actual source / return target" step of the component.

import { h } from './viz.js';

const MARK_CLASSES = ['nrpa-mark-source', 'nrpa-mark-target', 'nrpa-mark-ancestor', 'nrpa-mark-invalid'];

export function flashElement(el, className, { duration = 2600 } = {}) {
  if (!el || typeof el.classList?.add !== 'function') return null;
  el.classList.remove(...MARK_CLASSES);
  // Force reflow so re-adding the same animation restarts.
  void el.offsetWidth;
  el.classList.add(className);
  const timer = setTimeout(() => el.classList.remove(className), duration);
  const onEnd = (event) => {
    if (event.target === el && (event.animationName || '').includes('nrpa')) {
      el.classList.remove(className);
      clearTimeout(timer);
      el.removeEventListener('animationend', onEnd);
    }
  };
  el.addEventListener('animationend', onEnd);
  return timer;
}

let activeBadge = null;

export function showAncestorBadge(element, text, { duration = 4200 } = {}) {
  removeAncestorBadge();
  if (!element || typeof element.getBoundingClientRect !== 'function') return null;
  const rect = element.getBoundingClientRect();
  const badge = h('div', { class: 'nrpa-ancestor-badge', 'data-ancestor-badge': 'true', text });
  const top = Math.max(12, rect.top - 34);
  const left = Math.min(window.innerWidth - 220, Math.max(12, rect.left));
  badge.style.top = `${top}px`;
  badge.style.left = `${left}px`;
  document.body.appendChild(badge);
  activeBadge = badge;
  setTimeout(removeAncestorBadge, duration);
  return badge;
}

export function removeAncestorBadge() {
  activeBadge?.remove();
  activeBadge = null;
}

export function showToast(region, message, tone = 'info', { duration = 3600 } = {}) {
  if (!region) return null;
  const toast = h('div', { class: `toast ${tone}`, role: 'status', 'data-toast': 'true', text: message });
  region.appendChild(toast);
  while (region.children.length > 4) region.firstElementChild?.remove();
  const timer = setTimeout(() => dismiss(), duration);
  function dismiss() {
    clearTimeout(timer);
    toast.classList.add('out');
    setTimeout(() => toast.remove(), 320);
  }
  toast.addEventListener('click', dismiss);
  return toast;
}

// Keep the floating badge positioned if the layout scrolls/resizes while shown.
export function trackBadgeReposition(getTarget) {
  const reposition = () => {
    const badge = document.querySelector('[data-ancestor-badge="true"]');
    const target = getTarget?.();
    if (!badge || !target) return;
    const rect = target.getBoundingClientRect();
    badge.style.top = `${Math.max(12, rect.top - 34)}px`;
    badge.style.left = `${Math.min(window.innerWidth - 220, Math.max(12, rect.left))}px`;
  };
  window.addEventListener('scroll', reposition, true);
  window.addEventListener('resize', reposition);
  return () => {
    window.removeEventListener('scroll', reposition, true);
    window.removeEventListener('resize', reposition);
  };
}
