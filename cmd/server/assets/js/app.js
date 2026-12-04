import { api } from './api.js';
import { createState } from './state.js';
import { DIAGNOSTIC_KIND } from './validator.js';
import { wireEvents, startBackgroundSync } from './events.js';

const $ = (sel) => document.querySelector(sel);

const KIND_LABEL = {
  [DIAGNOSTIC_KIND.syntax]: 'Syntax',
  [DIAGNOSTIC_KIND.missingVar]: 'Missing variable',
  [DIAGNOSTIC_KIND.extraVar]: 'Extra variable',
  [DIAGNOSTIC_KIND.missingPlural]: 'Missing plural branch',
  [DIAGNOSTIC_KIND.missingSelect]: 'Missing select branch',
};

async function boot() {
  const initial = await api.getMessages();
  const store = createState(initial);

  const render = () => renderAll(store);
  store.subscribe(render);
  wireEvents(store);
  startBackgroundSync(store);
  render();
}

function renderAll(store) {
  const { state } = store;
  renderLocaleTabs(store);
  renderKeyList(store);
  renderEditor(store);
  renderDiagnostics(store);
  renderPreviews(store);
  $('#versionBadge').textContent = `v${state.version}`;
  const select = $('#defaultSelect');
  if (select.options.length !== state.locales.length) {
    select.innerHTML = '';
    for (const locale of state.locales) {
      const opt = document.createElement('option');
      opt.value = locale;
      opt.textContent = locale;
      select.appendChild(opt);
    }
  }
  select.value = state.defaultLocale;
}

function renderLocaleTabs(store) {
  const el = $('#localeTabs');
  el.innerHTML = '';
  for (const locale of store.state.locales) {
    const btn = document.createElement('button');
    btn.className = 'tab' + (locale === store.state.activeLocale ? ' active' : '');
    btn.textContent = locale + (locale === store.state.defaultLocale ? ' ★' : '');
    btn.addEventListener('click', () => store.selectLocale(locale));
    el.appendChild(btn);
  }
}

function keyStatus(store, key) {
  const msg = store.state.messages.get(key);
  let errors = 0;
  let dirty = false;
  for (const locale of store.state.locales) {
    const res = store.validationFor(key, locale);
    if (!res.valid) errors += 1;
    if (msg.dirty[locale]) dirty = true;
  }
  return { errors, dirty };
}

function renderKeyList(store) {
  const el = $('#keyList');
  el.innerHTML = '';
  for (const key of [...store.state.messages.keys()].sort()) {
    const status = keyStatus(store, key);
    const row = document.createElement('div');
    row.className = 'key-row' + (key === store.state.activeKey ? ' selected' : '');
    const name = document.createElement('span');
    name.className = 'key-name';
    name.textContent = key;
    row.appendChild(name);
    const badge = document.createElement('span');
    badge.className = 'badge ' + (status.errors ? 'badge-error' : status.dirty ? 'badge-dirty' : 'badge-ok');
    badge.textContent = status.errors ? `${status.errors} error locale(s)` : status.dirty ? 'draft' : 'ok';
    row.appendChild(badge);
    row.addEventListener('click', () => store.selectKey(key));
    el.appendChild(row);
  }
}

function renderEditor(store) {
  const msg = store.state.messages.get(store.state.activeKey);
  const locale = store.state.activeLocale;
  const editor = $('#editor');
  const keyLabel = $('#activeKeyLabel');
  if (!msg) {
    editor.value = '';
    keyLabel.textContent = '';
    return;
  }
  keyLabel.textContent = `${msg.key} · ${locale}`;
  const next = msg.drafts[locale] ?? '';
  if (editor.value !== next) editor.value = next;
  editor.dataset.key = msg.key;
  editor.dataset.locale = locale;
}

function groupDiagnostics(diags) {
  const groups = new Map();
  for (const d of diags) {
    if (!groups.has(d.kind)) groups.set(d.kind, []);
    groups.get(d.kind).push(d);
  }
  return groups;
}

function renderDiagnostics(store) {
  const msg = store.state.messages.get(store.state.activeKey);
  const el = $('#diagnostics');
  el.innerHTML = '';
  if (!msg) return;
  const res = store.validationFor(msg.key, store.state.activeLocale);
  if (res.diagnostics.length === 0) {
    const ok = document.createElement('div');
    ok.className = 'diag ok';
    ok.textContent = 'No problems detected. Variables: ' + (res.variables.join(', ') || 'none');
    el.appendChild(ok);
    return;
  }
  for (const [kind, items] of groupDiagnostics(res.diagnostics)) {
    const section = document.createElement('div');
    section.className = 'diag-group';
    const title = document.createElement('div');
    title.className = 'diag-title ' + kind;
    title.textContent = `${KIND_LABEL[kind] || kind} (${items.length})`;
    section.appendChild(title);
    for (const d of items) {
      const line = document.createElement('div');
      line.className = 'diag-line ' + d.severity;
      line.textContent = d.message + (typeof d.pos === 'number' ? `  ·  at ${d.pos}` : '');
      section.appendChild(line);
    }
    el.appendChild(section);
  }
}

function renderPreviews(store) {
  const msg = store.state.messages.get(store.state.activeKey);
  const el = $('#previews');
  el.innerHTML = '';
  if (!msg) return;
  for (const locale of store.state.locales) {
    const card = document.createElement('div');
    card.className = 'preview-card' + (locale === store.state.activeLocale ? ' current' : '');
    const head = document.createElement('div');
    head.className = 'preview-head';
    head.textContent = locale + (locale === store.state.defaultLocale ? ' ★ default' : '');
    card.appendChild(head);
    // Each locale renders independently; a broken locale never blocks others.
    store.state.paramSets.forEach((_, index) => {
      const result = store.previewFor(msg.key, locale, index);
      const line = document.createElement('div');
      line.className = 'preview-line' + (result.issues.length ? ' has-issue' : '');
      line.innerHTML = `<span class="param-name">${result.setName}</span><span class="preview-text"></span>`;
      line.querySelector('.preview-text').textContent = result.text || '—';
      if (result.issues.length) {
        const warn = document.createElement('span');
        warn.className = 'preview-warn';
        warn.textContent = result.issues.map((i) => i.message).join('; ');
        line.appendChild(warn);
      }
      card.appendChild(line);
    });
    el.appendChild(card);
  }
}

boot().catch((err) => {
  $('#app').innerHTML = `<div class="fatal">Failed to start: ${err.message}</div>`;
});
