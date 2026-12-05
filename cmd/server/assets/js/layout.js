// Build and update the mock application layout whose controls are bound to
// catalog entries via stable data-control-id / data-pl-label hooks.

import { render as renderEngine } from './engine.js';
import { el, displayText, renderRichPseudo } from './render.js';
import { iconSVG } from './icons.js';

const DIALOG_ORDER = [
  'field_name', 'field_owner', 'welcome_var', 'upload', 'delete_confirm',
  'help_link', 'long_notice', 'btn_cancel', 'btn_delete',
];

function entryById(state, id) {
  return state.entries.find((e) => e.id === id);
}

function labelSpan(id) {
  return el('span', { class: 'pl-label', 'data-pl-label': id });
}

function buildToolbarButton(entry) {
  const icon = el('span', { class: 'pl-icon', 'aria-hidden': 'true', html: iconSVG(entry.id) });
  const label = labelSpan(entry.id);
  return el('button', {
    type: 'button',
    class: `pl-control pl-btn${entry.id === 'btn_delete' ? ' is-danger' : ''}`,
    'data-control-id': entry.id,
    title: entry.source,
  }, [icon, label]);
}

// Construct the static mock chrome once. Labels are filled on every render.
export function buildMockLayout(state) {
  const menu = document.getElementById('mockMenu');
  const toolbar = document.getElementById('mockToolbar');
  const sidebar = document.getElementById('mockSidebar');
  const tabs = document.getElementById('mockTabs');
  const dialog = document.getElementById('mockDialog');
  const status = document.getElementById('mockStatus');
  for (const container of [menu, toolbar, sidebar, tabs, dialog, status]) container.replaceChildren();

  for (const entry of state.entries.filter((e) => e.placement === 'menu')) {
    const label = labelSpan(entry.id);
    menu.appendChild(el('button', {
      type: 'button', class: 'pl-control pl-menu-item', 'data-control-id': entry.id,
      role: 'menuitem', title: entry.source,
    }, [label]));
  }

  for (const entry of state.entries.filter((e) => e.placement === 'toolbar')) {
    toolbar.appendChild(buildToolbarButton(entry));
  }

  state.entries.filter((e) => e.placement === 'sidebar').forEach((entry, i) => {
    const label = labelSpan(entry.id);
    sidebar.appendChild(el('button', {
      type: 'button', class: 'pl-control pl-nav', 'data-control-id': entry.id,
      'aria-current': i === 0 ? 'true' : 'false', title: entry.source,
    }, [el('span', { 'aria-hidden': 'true', text: '▸' }), label]));
  });

  state.entries.filter((e) => e.placement === 'tabs').forEach((entry, i) => {
    const label = labelSpan(entry.id);
    tabs.appendChild(el('button', {
      type: 'button', class: 'pl-control pl-tab', 'data-control-id': entry.id,
      role: 'tab', 'aria-selected': i === 0 ? 'true' : 'false', title: entry.source,
    }, [label]));
  });

  // Dialog: form rows with real inputs, wrapping prose, clamped notice, actions.
  for (const id of DIALOG_ORDER) {
    const entry = entryById(state, id);
    if (!entry) continue;
    if (id === 'field_name' || id === 'field_owner') {
      const row = el('div', { class: 'form-row pl-control', 'data-control-id': id });
      const label = el('label', {
        class: 'form-label pl-label', 'data-pl-label': id,
        for: `mock-input-${id}`,
      });
      label.textContent = entry.source;
      const input = el('input', {
        id: `mock-input-${id}`, class: 'form-input', type: 'text', readonly: 'true',
        value: id === 'field_name' ? '我的第一个本地化项目' : '林小满',
      });
      row.append(label, input);
      dialog.appendChild(row);
    } else if (id === 'btn_cancel' || id === 'btn_delete') {
      const label = labelSpan(id);
      dialog.appendChild(el('div', { class: 'dialog-actions' }, [el('button', {
        type: 'button',
        class: `pl-control pl-btn${id === 'btn_delete' ? ' is-danger' : ''}`,
        'data-control-id': id, title: entry.source,
      }, [label])]));
    } else if (id === 'long_notice') {
      const p = el('p', {
        class: 'dialog-text notice-clamp pl-control pl-label no-corner-badge',
        'data-control-id': id, 'data-pl-label': id, 'data-clip-mode': 'clamp',
      });
      dialog.appendChild(p);
    } else if (id === 'help_link') {
      const p = el('p', { class: 'dialog-text', 'data-control-id': id });
      dialog.appendChild(p);
    } else {
      dialog.appendChild(el('p', {
        class: 'dialog-text pl-control',
        'data-control-id': id,
        'data-pl-label': id,
        'data-clip-mode': 'wrap',
      }));
    }
  }

  const statusEntry = entryById(state, 'status_url');
  if (statusEntry) {
    const wrap = el('span', { class: 'pl-control status-control', 'data-control-id': 'status_url' });
    const label = el('span', { class: 'pl-label', 'data-pl-label': 'status_url' });
    wrap.appendChild(label);
    status.appendChild(el('span', { text: '● 本地服务 ' }));
    status.appendChild(wrap);
  }

  updateLayoutLabels(state);
}

// Refresh every bound label from the original source at the current ratio.
// Switching ratio only rewrites these text nodes and re-measures; the control
// tree, ids and layout structure are never rebuilt.
export function updateLayoutLabels(state) {
  const root = document.getElementById('mockWindow');
  if (root) {
    root.dataset.pseudo = state.pseudoEnabled ? 'on' : 'off';
    root.dataset.ratio = String(state.ratio);
  }
  document.body.dataset.pseudo = state.pseudoEnabled ? 'on' : 'off';
  document.body.dataset.ratio = String(state.ratio);

  for (const label of document.querySelectorAll('[data-pl-label]')) {
    const id = label.getAttribute('data-pl-label');
    const entry = state.entries.find((e) => e.id === id);
    if (!entry) continue;
    const text = displayText(entry, state);
    label.textContent = text;
    label.title = text;
  }

  // Rich (clickable) rendering for the dialog link paragraph.
  const help = document.querySelector('[data-control-id="help_link"]');
  const helpEntry = state.entries.find((e) => e.id === 'help_link');
  if (help && helpEntry) {
    renderRichPseudo(help, renderEngine(helpEntry.source, { ratio: state.pseudoEnabled ? state.ratio : 1 }));
  }
}

// Measure all bound controls and return audit view-model inputs.
export function collectMeasurements(state) {
  const controls = [];
  for (const label of document.querySelectorAll('[data-pl-label]')) {
    const id = label.getAttribute('data-pl-label');
    const entry = state.entries.find((e) => e.id === id);
    const control = document.querySelector(`[data-control-id="${CSS.escape(id)}"]`) || label;
    const clipMode = label.getAttribute('data-clip-mode');
    const mode = clipMode === 'clamp' ? 'clamp' : clipMode === 'wrap' ? 'wrap' : 'nowrap';
    controls.push({
      id,
      key: entry?.key || '',
      text: label.textContent || '',
      found: Boolean(control),
      metrics: {
        scrollWidth: label.scrollWidth,
        clientWidth: label.clientWidth,
        scrollHeight: label.scrollHeight,
        clientHeight: label.clientHeight,
        mode,
      },
    });
  }
  return controls;
}

// Toggle truncated markers on mock controls and catalog cards.
export function applyTruncatedMarkers(truncatedIds) {
  for (const control of document.querySelectorAll('#mockWindow [data-control-id]')) {
    const id = control.getAttribute('data-control-id');
    control.classList.toggle('is-truncated', truncatedIds.has(id));
  }
  for (const card of document.querySelectorAll('.str-card[data-entry-id]')) {
    card.classList.toggle('is-truncated', truncatedIds.has(card.getAttribute('data-entry-id')));
  }
}
