import { JSDOM } from 'jsdom';
import fs from 'node:fs';

const portFile = fs.existsSync(new URL('./.port', import.meta.url))
  ? new URL('./.port', import.meta.url)
  : '/tmp/bidi.port';
const PORT = fs.readFileSync(portFile, 'utf8').trim();
const BASE = `http://127.0.0.1:${PORT}`;

const dom = await JSDOM.fromURL(BASE + '/', {
  runScripts: 'dangerously',
  resources: 'usable',
  pretendToBeVisual: true,
});
const { window } = dom;
// jsdom needs fetch + rAF; node 24 has global fetch.
window.fetch = (url, opts) => fetch(new URL(url, BASE).href, opts);
window.requestAnimationFrame = (cb) => setTimeout(() => cb(performance.now()), 0);
window.scrollTo = () => {};
window.HTMLElement.prototype.scrollIntoView = function () {};
if (!window.CSS || !window.CSS.escape) {
  window.CSS = window.CSS || {};
  window.CSS.escape = (value) => String(value).replace(/[^a-zA-Z0-9_-]/g, (c) => `\\${c}`);
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const doc = window.document;
const results = [];
const check = (name, cond, extra = '') =>
  results.push({ name, pass: !!cond, extra: String(extra).slice(0, 120) });

// wait for init() to finish rendering
for (let i = 0; i < 50 && !doc.querySelector('#fields .field'); i++) await sleep(50);
check('form renders fields', doc.querySelectorAll('#fields .field').length === 6,
  doc.querySelectorAll('#fields .field').length);
check('document starts RTL', doc.documentElement.dir === 'rtl', doc.documentElement.dir);

// 1. LTR pin classes on email/code/number inputs
const email = doc.querySelector('#f-email');
const orderNo = doc.querySelector('#f-orderNo');
const name = doc.querySelector('#f-contactName');
check('email pinned LTR', email.classList.contains('ltr-pin'));
check('order number pinned LTR', orderNo.classList.contains('ltr-pin'));
check('postal code pinned LTR', doc.querySelector('#f-postalCode').classList.contains('ltr-pin'));
check('free-text name NOT pinned', !name.classList.contains('ltr-pin'));

// 2. Logical tab order = schema order, stable across direction
const tabSeq = [...doc.querySelectorAll('#fields input, #fields select, #fields textarea')].map((e) => e.tabIndex);
check('tabIndex follows schema 1..6', tabSeq.join(',') === '1,2,3,4,5,6', tabSeq.join(','));

// 3. Replay: prefilled values loaded from Go snapshot
check('replay email value', email.value === 'khalid.mansour@example.com', email.value);
check('replay arabic name value', name.value === 'خالد المنصور', name.value);
check('seeded error rendered on email', doc.querySelector('[data-field="email"]').classList.contains('has-error'));

// 4. Switch to LTR: values retained, tab order unchanged, focus restored
name.focus();
name.value = 'خالد بعد التعديل';
name.dispatchEvent(new window.Event('input', { bubbles: true }));
doc.querySelector('#dirLtr').click();
await sleep(30);
check('dir becomes ltr', doc.documentElement.dir === 'ltr', doc.documentElement.dir);
check('values retained after dir switch', doc.querySelector('#f-contactName').value === 'خالد بعد التعديل', 'got=' + doc.querySelector('#f-contactName').value
);
const tabSeq2 = [...doc.querySelectorAll('#fields input, #fields select, #fields textarea')].map((e) => e.tabIndex);
check('tab order unchanged in LTR', tabSeq2.join(',') === '1,2,3,4,5,6', tabSeq2.join(','));
check('email still LTR-pinned in LTR doc', doc.querySelector('#f-email').classList.contains('ltr-pin'));
check('focus restored after switch', doc.activeElement && doc.activeElement.dataset.field === 'contactName',
  doc.activeElement && doc.activeElement.dataset.field);

// 5. Exit preview restores original direction (rtl) and keeps focus
doc.querySelector('#f-orderNo').focus();
doc.querySelector('#previewBtn').click();
await sleep(30);
check('exit preview restores rtl', doc.documentElement.dir === 'rtl', doc.documentElement.dir);
check('exit preview restores focus', doc.activeElement && doc.activeElement.dataset.field === 'orderNo',
  doc.activeElement && doc.activeElement.dataset.field);

// 6. Validation: empty the required name -> server error -> first logical field focused
doc.querySelector('#f-contactName').value = '';
doc.querySelector('#f-contactName').dispatchEvent(new window.Event('input', { bubbles: true }));
doc.querySelector('#validateBtn').click();
for (let i = 0; i < 50 && !doc.querySelector('#fields .field.has-error'); i++) await sleep(50);
await sleep(30);
check('validation renders errors', doc.querySelectorAll('#fields .field.has-error').length >= 1,
  doc.querySelectorAll('#fields .field.has-error').length);
check('error focus goes to first logical field (contactName)',
  doc.activeElement && doc.activeElement.dataset.field === 'contactName',
  doc.activeElement && doc.activeElement.dataset.field);

// 7. Diff panel lists entries with source + todo coordinate
await sleep(50);
const items = [...doc.querySelectorAll('#diffList .diff-item')];
check('diff lists entries', items.length >= 6, items.length);
check('every diff entry has coord', items.every((li) => /#\d+$/.test(li.dataset.coord)),
  items.map((i) => i.dataset.coord).join('|'));
check('every diff entry shows source', items.every((li) => /source: BIZ-/.test(li.textContent)));
check('diff marks added phone field', items.some((li) => li.classList.contains('kind-added') && li.dataset.field === 'phone'));

// 8. Switching records then back keeps per-record values; new record loads own snapshot
doc.querySelector('#recordSelect').value = 'BIZ-2026-0020';
doc.querySelector('#recordSelect').dispatchEvent(new window.Event('change', { bubbles: true }));
for (let i = 0; i < 50 && doc.querySelectorAll('#fields .field').length !== 7; i++) await sleep(50);
check('second record renders 7 fields', doc.querySelectorAll('#fields .field').length === 7);
check('second record uses Hebrew label', doc.querySelector('label[for="f-contactName"]').textContent.includes('שם מלא'));
// Diff todo-coordinate click focuses the matching field on the now-loaded target record.
const phoneDiff = items.find((li) => li.dataset.field === 'phone');
phoneDiff.click();
await sleep(20);
check('diff click focuses target field via todo coordinate',
  doc.activeElement && doc.activeElement.dataset.field === 'phone',
  doc.activeElement && doc.activeElement.dataset.field);
doc.querySelector('#f-contactName').value = 'דני כהן';
doc.querySelector('#f-contactName').dispatchEvent(new window.Event('input', { bubbles: true }));
// Marker on record B must also round-trip independently.
doc.querySelector('#recordSelect').value = 'BIZ-2026-0019';
doc.querySelector('#recordSelect').dispatchEvent(new window.Event('change', { bubbles: true }));
for (let i = 0; i < 50 && doc.querySelectorAll('#fields .field').length !== 6; i++) await sleep(50);
doc.querySelector('#f-orderNo').value = 'ORD-MARKER-19';
doc.querySelector('#f-orderNo').dispatchEvent(new window.Event('input', { bubbles: true }));
doc.querySelector('#recordSelect').value = 'BIZ-2026-0020';
doc.querySelector('#recordSelect').dispatchEvent(new window.Event('change', { bubbles: true }));
for (let i = 0; i < 50 && doc.querySelectorAll('#fields .field').length !== 7; i++) await sleep(50);
check('record B keeps its own edited value', doc.querySelector('#f-contactName').value === 'דני כהן',
  'got=' + doc.querySelector('#f-contactName').value);
doc.querySelector('#recordSelect').value = 'BIZ-2026-0019';
doc.querySelector('#recordSelect').dispatchEvent(new window.Event('change', { bubbles: true }));
for (let i = 0; i < 50 && doc.querySelectorAll('#fields .field').length !== 6; i++) await sleep(50);
check('record A keeps marker edit after round-trip',
  doc.querySelector('#f-orderNo').value === 'ORD-MARKER-19',
  'got=' + doc.querySelector('#f-orderNo').value);
check('first record still rtl after record round-trip', doc.documentElement.dir === 'rtl');

// 9. Long label does not squeeze input: grid uses minmax(0,1fr) — verify css text + label wraps
const css = await (await fetch(BASE + '/css/app.css')).text();
check('input column minmax(0,1fr) guard present', /--input-col:\s*minmax\(0, 1fr\)/.test(css));
check('label overflow-wrap guard present', /overflow-wrap:\s*anywhere/.test(css));
check('error lives in input column row 2', /\.field-error \{[\s\S]*?grid-column: 2/.test(css));

let failed = 0;
for (const r of results) {
  if (!r.pass) failed++;
  console.log(`${r.pass ? 'PASS' : 'FAIL'}  ${r.name}${r.extra ? '  [' + r.extra + ']' : ''}`);
}
console.log(`\n${results.length - failed}/${results.length} checks passed`);
process.exit(failed ? 1 : 0);
