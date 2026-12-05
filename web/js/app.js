'use strict';

const state = {
  records: [],
  currentNo: null,
  schema: null,
  tabOrder: [],
  values: {},
  errors: {},
  editsByRecord: {},
  baseDir: document.documentElement.dir,
  previewDir: null,
  savedFocus: null,
};

const $ = (sel) => document.querySelector(sel);
const els = {
  recordSelect: $('#recordSelect'),
  diffFrom: $('#diffFrom'),
  diffTo: $('#diffTo'),
  diffList: $('#diffList'),
  fields: $('#fields'),
  formTitle: $('#formTitle'),
  formMeta: $('#formMeta'),
  saveStatus: $('#saveStatus'),
  dirLtr: $('#dirLtr'),
  dirRtl: $('#dirRtl'),
  previewBtn: $('#previewBtn'),
};

async function api(path, opts = {}) {
  const res = await fetch(path, {
    headers: { 'Content-Type': 'application/json' },
    ...opts,
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body.error || `HTTP ${res.status}`);
  }
  return res.json();
}

function fieldById(id) {
  return state.schema.fields.find((f) => f.id === id);
}

function renderField(field, index) {
  const value = state.values[field.id] ?? '';
  const error = state.errors[field.id] || '';
  const ltrClass = field.ltrHint ? 'ltr-pin' : '';
  const safeId = `f-${field.id}`;
  const row = document.createElement('div');
  row.className = 'field' + (error ? ' has-error' : '');
  row.dataset.field = field.id;
  row.dataset.coord = `${field.id}#${index + 1}`;

  const label = document.createElement('label');
  label.className = 'field-label';
  label.htmlFor = safeId;
  label.append(field.label);
  if (field.required) {
    const mark = document.createElement('span');
    mark.className = 'req-mark';
    mark.setAttribute('aria-hidden', 'true');
    mark.textContent = '*';
    label.append(mark);
    const req = document.createElement('span');
    req.className = 'meta';
    req.textContent = ' (مطلوب / required)';
    label.append(req);
  }

  const controlWrap = document.createElement('div');
  controlWrap.className = 'field-control';
  let control;
  if (field.type === 'textarea') {
    control = document.createElement('textarea');
  } else if (field.type === 'select') {
    control = document.createElement('select');
    const blank = document.createElement('option');
    blank.value = '';
    blank.textContent = '-- اختر / select --';
    control.append(blank);
    for (const opt of field.options || []) {
      const o = document.createElement('option');
      o.value = opt;
      o.textContent = opt;
      if (opt === value) o.selected = true;
      control.append(o);
    }
  } else {
    control = document.createElement('input');
    control.type = field.type === 'email' ? 'email' : field.type === 'tel' ? 'tel' : 'text';
    control.value = value;
    if (field.placeholder) control.placeholder = field.placeholder;
    if (field.type === 'email') control.autocomplete = 'email';
    if (field.type === 'tel') control.inputMode = 'tel';
  }
  control.id = safeId;
  control.name = field.id;
  if (ltrClass) control.classList.add(ltrClass);
  control.dataset.field = field.id;
  // Logical tab order follows schema order regardless of document direction.
  control.tabIndex = index + 1;
  control.setAttribute('aria-invalid', error ? 'true' : 'false');
  if (error) control.setAttribute('aria-describedby', `${safeId}-err`);
  if (field.type !== 'select') control.value = value;

  const errEl = document.createElement('div');
  errEl.className = 'field-error';
  errEl.id = `${safeId}-err`;
  errEl.textContent = error;

  controlWrap.append(control);
  row.append(label, controlWrap, errEl);
  return row;
}

function renderForm() {
  els.fields.innerHTML = '';
  els.formTitle.textContent = state.schema.title;
  els.formMeta.textContent =
    `${state.schema.businessNo} · ${state.schema.fields.length} fields · dir=${effectiveDir()}`;
  state.schema.fields.forEach((field, index) => {
    els.fields.append(renderField(field, index));
  });
  bindFieldEvents();
  applyDirectionClasses();
}

function effectiveDir() {
  return state.previewDir || state.baseDir;
}

function applyDirectionClasses() {
  const dir = effectiveDir();
  document.documentElement.dir = dir;
  document.documentElement.dataset.previewDir = dir;
  els.dirLtr.classList.toggle('is-active', dir === 'ltr');
  els.dirRtl.classList.toggle('is-active', dir === 'rtl');
  els.formMeta.textContent =
    `${state.schema.businessNo} · ${state.schema.fields.length} fields · dir=${dir}`;
}

function currentFocusedField() {
  const el = document.activeElement;
  return el && el.dataset && el.dataset.field ? el.dataset.field : null;
}

function focusField(fieldId) {
  const el = els.fields.querySelector(`[data-field="${CSS.escape(fieldId)}"] input,
                                        [data-field="${CSS.escape(fieldId)}"] select,
                                        [data-field="${CSS.escape(fieldId)}"] textarea`);
  if (el) {
    el.focus();
    if (typeof el.select === 'function' && el.type !== 'select-one' && el.type !== 'textarea') {
      el.select();
    }
  }
}

function switchDirection(dir) {
  if (dir === effectiveDir()) return;
  // Preserve focus across the re-render so exiting RTL restores it.
  state.savedFocus = currentFocusedField();
  state.previewDir = dir === state.baseDir ? null : dir;
  applyDirectionClasses();
  if (state.savedFocus) {
    requestAnimationFrame(() => focusField(state.savedFocus));
  }
}

function exitPreview() {
  state.savedFocus = currentFocusedField();
  state.previewDir = null;
  document.documentElement.dir = state.baseDir;
  document.documentElement.lang = state.baseDir === 'rtl' ? 'ar' : 'en';
  applyDirectionClasses();
  if (state.savedFocus) {
    requestAnimationFrame(() => focusField(state.savedFocus));
  }
}

function bindFieldEvents() {
  els.fields.querySelectorAll('input, select, textarea').forEach((control) => {
    control.addEventListener('input', () => {
      state.values[control.dataset.field] = control.value;
      if (state.errors[control.dataset.field]) {
        delete state.errors[control.dataset.field];
        const row = control.closest('.field');
        row.classList.remove('has-error');
        control.setAttribute('aria-invalid', 'false');
        const err = row.querySelector('.field-error');
        if (err) err.textContent = '';
      }
    });
  });
}

function firstErrorField() {
  // Logical order = schema order, independent of visual direction.
  for (const field of state.schema.fields) {
    if (state.errors[field.id]) return field.id;
  }
  return null;
}

function showErrors(errors) {
  state.errors = errors || {};
  renderForm();
  const target = firstErrorField();
  if (target) {
    requestAnimationFrame(() => {
      focusField(target);
      const row = els.fields.querySelector(`[data-field="${CSS.escape(target)}"]`);
      if (row) row.scrollIntoView({ block: 'center', behavior: 'smooth' });
    });
  }
}

async function loadRecord(no, opts = {}) {
  const data = await api(`/api/records/${encodeURIComponent(no)}`);
  if (state.currentNo && state.schema) {
    state.editsByRecord[state.currentNo] = state.values;
  }
  state.currentNo = no;
  state.schema = data.schema;
  state.tabOrder = data.tabOrder;
  const cached = state.editsByRecord[no];
  // Filled values survive language/direction/record switches: prefer the
  // per-record in-memory edits, then the server snapshot, then empty strings.
  const next = {};
  for (const field of state.schema.fields) {
    if (cached && Object.prototype.hasOwnProperty.call(cached, field.id)) {
      next[field.id] = cached[field.id];
    } else if (data.snapshot && data.snapshot.values && field.id in data.snapshot.values) {
      next[field.id] = data.snapshot.values[field.id];
    } else {
      next[field.id] = '';
    }
  }
  state.values = next;
  state.errors = opts.keepErrors ? state.errors : (data.snapshot?.errors || {});
  renderForm();
}

async function validateForm() {
  const data = await api(`/api/records/${encodeURIComponent(state.currentNo)}/validate`, {
    method: 'POST',
    body: JSON.stringify({ values: state.values }),
  });
  showErrors(data.errors);
  return data;
}

async function saveSnapshot() {
  const snap = { values: state.values, errors: state.errors };
  await api(`/api/records/${encodeURIComponent(state.currentNo)}/snapshot`, {
    method: 'PUT',
    body: JSON.stringify(snap),
  });
  els.saveStatus.textContent = '✓ saved ' + new Date().toLocaleTimeString();
  setTimeout(() => { els.saveStatus.textContent = ''; }, 2500);
}

const KIND_LABEL = {
  added: 'added · إضافة',
  removed: 'removed · حذف',
  changed: 'changed · تغيير',
  unchanged: 'same · مطابق',
};

async function runDiff() {
  const from = els.diffFrom.value;
  const to = els.diffTo.value;
  if (!from || !to || from === to) {
    els.diffList.innerHTML = '<li class="meta">اختر سجلين مختلفين / pick two different records</li>';
    return;
  }
  const data = await api(`/api/diff?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`);
  els.diffList.innerHTML = '';
  for (const item of data.items) {
    const li = document.createElement('li');
    li.className = `diff-item kind-${item.kind}`;
    li.dataset.field = item.field;
    li.dataset.coord = item.coord;

    const head = document.createElement('div');
    head.className = 'head';
    const badge = document.createElement('span');
    badge.className = 'kind-badge';
    badge.textContent = KIND_LABEL[item.kind] || item.kind;
    const coord = document.createElement('span');
    coord.className = 'coord';
    coord.textContent = item.coord;
    head.append(badge, coord);

    const label = document.createElement('div');
    label.textContent = item.label || item.field;

    const source = document.createElement('div');
    source.className = 'source';
    source.textContent = `source: ${item.source}`;

    const detail = document.createElement('div');
    detail.className = 'detail';
    detail.textContent = item.detail;

    li.append(head, label, source, detail);
    li.addEventListener('click', () => {
      if (state.currentNo === data.to || state.currentNo === data.from) {
        focusField(item.field);
      }
    });
    els.diffList.append(li);
  }
}

function fillRecordSelects(records) {
  for (const sel of [els.recordSelect, els.diffFrom, els.diffTo]) {
    sel.innerHTML = '';
    for (const rec of records) {
      const opt = document.createElement('option');
      opt.value = rec.businessNo;
      opt.textContent = `${rec.businessNo} — ${rec.title}`;
      sel.append(opt);
    }
  }
  els.diffFrom.selectedIndex = 0;
  els.diffTo.selectedIndex = records.length > 1 ? 1 : 0;
}

async function init() {
  state.records = await api('/api/records');
  fillRecordSelects(state.records);
  state.baseDir = document.documentElement.dir || 'rtl';
  await loadRecord(state.records[0].businessNo);

  els.recordSelect.addEventListener('change', () => loadRecord(els.recordSelect.value));
  els.dirLtr.addEventListener('click', () => switchDirection('ltr'));
  els.dirRtl.addEventListener('click', () => switchDirection('rtl'));
  els.previewBtn.addEventListener('click', exitPreview);
  $('#validateBtn').addEventListener('click', validateForm);
  $('#saveBtn').addEventListener('click', saveSnapshot);
  $('#diffBtn').addEventListener('click', runDiff);
  await runDiff();
}

init().catch((err) => {
  console.error(err);
  els.saveStatus.textContent = 'error: ' + err.message;
});
