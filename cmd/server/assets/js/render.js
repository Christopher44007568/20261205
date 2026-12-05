// DOM rendering helpers for the preview UI. All functions assume a browser
// document; pure logic lives in engine.js / truncation.js / state.js.

import { render as renderEngine } from './engine.js';
import { controlSelector } from './truncation.js';

export function el(tag, props = {}, children = []) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(props || {})) {
    if (value === null || value === undefined || value === false) continue;
    if (key === 'class') node.className = value;
    else if (key === 'text') node.textContent = value;
    else if (key === 'html') node.innerHTML = value;
    else if (key.startsWith('data-')) node.setAttribute(key, value === true ? '' : String(value));
    else if (key === 'on' && typeof value === 'function') node.addEventListener('click', value);
    else node.setAttribute(key, value);
  }
  for (const child of [].concat(children)) {
    if (child === null || child === undefined) continue;
    node.appendChild(typeof child === 'string' ? document.createTextNode(child) : child);
  }
  return node;
}

export function displayText(entry, state) {
  const ratio = state.pseudoEnabled ? state.ratio : 1;
  return renderEngine(entry.source, { ratio }).text;
}

export function toast(stack, message, kind = 'info', timeoutMs = 3600) {
  const node = el('div', { class: `toast toast-${kind}`, role: 'status', text: message });
  stack.appendChild(node);
  window.setTimeout(() => {
    node.style.opacity = '0';
    node.style.transition = 'opacity .25s';
    window.setTimeout(() => node.remove(), 260);
  }, timeoutMs);
  return node;
}

export function safeUrl(url) {
  return typeof url === 'string' && /^(https?:|mailto:)/i.test(url);
}

// Extract the visible label + target from one protected link construct.
export function parseLinkConstruct(raw) {
  let m = /^<a\b[^>]*\shref\s*=\s*("([^"]*)"|'([^']*)')([^>]*)>([\s\S]*?)<\/a>$/i.exec(raw);
  if (m) {
    return { url: m[2] ?? m[3] ?? '', label: (m[5] || '').replace(/<[^>]*>/g, '') || raw };
  }
  m = /^\[([^\]]*)\]\(([^)\s]+)(?:\s+["'][^"']*["'])?\)$/.exec(raw);
  if (m) return { url: m[2], label: m[1] || m[2] };
  m = /^(https?:\/\/\S+)$/.exec(raw);
  if (m) return { url: m[1], label: m[1] };
  return null;
}

// Render a pseudo result as segmented DOM: plain text nodes plus highlighted
// protected chips. Link chips expose a real, sanitized anchor when possible.
export function renderRichPseudo(container, result) {
  container.replaceChildren();
  for (const seg of result.segments) {
    if (seg.type === 'text') {
      container.appendChild(document.createTextNode(seg.text));
      continue;
    }
    const chip = document.createElement(seg.type === 'variable' ? 'code' : seg.type === 'shortcut' ? 'kbd' : 'span');
    chip.className = `tok tok-${seg.type}`;
    if (seg.type === 'link') {
      const parsed = parseLinkConstruct(seg.text);
      if (parsed) {
        const anchor = document.createElement('a');
        anchor.textContent = parsed.label;
        if (safeUrl(parsed.url)) {
          anchor.href = parsed.url;
          anchor.target = '_blank';
          anchor.rel = 'noopener noreferrer';
        }
        chip.appendChild(anchor);
      } else {
        chip.textContent = seg.text;
      }
    } else {
      chip.textContent = seg.text;
    }
    container.appendChild(chip);
  }
}

export function renderCatalog(listEl, state, truncatedIds) {
  const filterOnly = state.ui.truncationFilterOnly;
  listEl.replaceChildren();
  for (const entry of state.entries) {
    const result = renderEngine(entry.source, { ratio: state.pseudoEnabled ? state.ratio : 1 });
    const isTruncated = truncatedIds.has(entry.id);
    const card = el('article', {
      class: `str-card${isTruncated ? ' is-truncated' : ''}`,
      'data-entry-id': entry.id,
    });
    const meta = el('div', { class: 'str-meta' }, [
      el('span', { class: 'str-key', text: entry.key }),
      el('span', { class: 'tag tag-context', text: entry.context }),
      el('span', { class: 'tag', text: entry.placement }),
      el('span', { class: 'str-fp', text: `#${result.fingerprint}` }),
    ]);
    const orig = el('div', { class: 'str-orig', text: entry.source });
    const pseudoBox = el('div', { class: 'str-pseudo', 'data-pseudo-box': 'true' });
    renderRichPseudo(pseudoBox, result);
    const stats = el('div', { class: 'str-stats' }, [
      el('span', { text: `原文 ${result.originalRunes} 字` }),
      el('span', { text: `伪译 ${result.pseudoRunes} 字` }),
      el('span', { class: 'grow', text: state.pseudoEnabled ? `膨胀 ${state.ratio.toFixed(2)}×` : '原文模式' }),
      el('span', { text: `保护 ${result.protectedValues.length} 段` }),
    ]);
    card.append(meta, orig, pseudoBox, stats);
    if (filterOnly && !isTruncated) card.hidden = true;
    listEl.appendChild(card);
  }
  const countEl = document.getElementById('catalogCount');
  if (countEl) countEl.textContent = `${state.entries.length} 条`;
}

export function renderAudit(listEl, emptyEl, countEl, items) {
  listEl.replaceChildren();
  for (const item of items) {
    const locateBtn = el('button', {
      type: 'button',
      class: 'btn btn-primary',
      'data-locate': item.id,
      text: '定位',
    });
    const info = el('div', { class: 'audit-info' }, [
      el('div', { class: 'audit-id', text: item.id }),
      el('div', { class: 'audit-text', title: item.text, text: item.text }),
      el('div', { class: 'audit-meta', text: `${item.key || ''} · 溢出 ${Math.round(item.overflowPx)}px · ${item.mode}` }),
    ]);
    listEl.appendChild(el('li', { class: 'audit-item', 'data-audit-id': item.id }, [info, locateBtn]));
  }
  if (emptyEl) emptyEl.hidden = items.length > 0;
  if (countEl) {
    countEl.textContent = String(items.length);
    countEl.classList.toggle('zero', items.length === 0);
  }
}

// Scroll a control into view inside every nested scroll container and flash it.
export function locateControl(id) {
  const target = document.querySelector(controlSelector(id));
  if (!target) return false;
  target.scrollIntoView({ behavior: 'smooth', block: 'center', inline: 'center' });
  target.classList.remove('pl-flash');
  void target.offsetWidth; // restart the animation
  target.classList.add('pl-flash');
  window.setTimeout(() => target.classList.remove('pl-flash'), 1700);
  return true;
}
