import test from 'node:test';
import assert from 'node:assert/strict';
import {
  baseDirection,
  bidiRuns,
  visualOrder,
  caretMap,
  moveCaret,
  normalizePastedText,
  countBidiControls,
  parseClipboardPayload,
  stripBidiControls,
  charDirection,
} from '../web/js/bidi.js';

test('base direction follows first strong character', () => {
  assert.equal(baseDirection('abc'), 'ltr');
  assert.equal(baseDirection('مرحبا'), 'rtl');
  assert.equal(baseDirection('123 abc'), 'ltr');
  assert.equal(baseDirection('123 مرحبا'), 'rtl');
  assert.equal(baseDirection('123'), 'ltr');
});

test('arabic letters and latin letters split into separate runs', () => {
  const runs = bidiRuns('Hello مرحبا');
  assert.deepEqual(runs.map((run) => run.dir), ['ltr', 'rtl']);
  assert.equal(runs[0].text, 'Hello ');
  assert.equal(runs[1].text, 'مرحبا');
});

test('punctuation between opposite runs follows paragraph base direction', () => {
  const runs = bidiRuns('abc: def', 'ltr');
  assert.ok(runs.every((run) => run.dir === 'ltr'));
});

test('visual order reverses rtl paragraph runs and rtl run characters', () => {
  const visual = visualOrder('مرحبا', 'rtl');
  assert.equal(visual.length, 1);
  assert.equal(visual[0].dir, 'rtl');
  assert.equal(visual[0].text, 'ابحرم');
});

test('caret moves one visual slot at a time across direction boundary', () => {
  const text = 'aب';
  const map = caretMap(text, 'ltr');
  assert.equal(map.length, 3);
  assert.deepEqual(map[0].candidates, [0]);
  assert.deepEqual(map[1].candidates, [1]);
  assert.deepEqual(map[2].candidates.sort((x, y) => x - y), [1, 2]);

  // First right step reaches the boundary; next step enters the RTL run end.
  assert.equal(moveCaret(text, 0, 'right', 'ltr'), 1);
  assert.equal(moveCaret(text, 1, 'right', 'ltr'), 2);
  assert.equal(moveCaret(text, 2, 'left', 'ltr'), 1);
  assert.equal(moveCaret(text, 1, 'left', 'ltr'), 0);
});

test('caret movement inside rtl paragraph stays visually consistent', () => {
  const text = 'با';
  // Logical offset 0 is visually rightmost: Left arrow walks toward offset 2.
  assert.equal(moveCaret(text, 0, 'left', 'rtl'), 1);
  assert.equal(moveCaret(text, 1, 'left', 'rtl'), 2);
  assert.equal(moveCaret(text, 2, 'right', 'rtl'), 1);
  assert.equal(moveCaret(text, 1, 'right', 'rtl'), 0);
});

test('pasted bidi controls and isolates are stripped without touching content', () => {
  const dirty = 'a\u200eb\u2066c\u2069د\u200f';
  const clean = normalizePastedText(dirty);
  assert.equal(clean, 'abcد');
  assert.equal(countBidiControls(clean), 0);
  // Original input is untouched: filtering never mutates the source object.
  assert.equal(countBidiControls(dirty), 4);
});

test('repeated normalize round trips keep marker count at zero', () => {
  let text = 'Hello \u2067مرحبا\u2069 123';
  for (let i = 0; i < 10; i += 1) {
    text = normalizePastedText(`\u0001${text}\u2068`);
    assert.equal(countBidiControls(text), 0);
  }
  assert.ok(text.includes('Hello مرحبا 123'));
});

test('stripBidiControls preserves digits and punctuation', () => {
  const text = 'a, b. 12.5 -3 +4 ؛ :';
  assert.equal(stripBidiControls(text), text);
});

test('clipboard payload parsing handles json, strings and invalid input', () => {
  assert.deepEqual(parseClipboardPayload({ text: 'a\u200eb', dir: 'rtl' }), {
    text: 'ab',
    dir: 'rtl',
  });
  const parsed = parseClipboardPayload('abc');
  assert.equal(parsed.text, 'abc');
  assert.equal(parsed.dir, 'ltr');
  assert.deepEqual(parseClipboardPayload(null), { text: '', dir: 'ltr' });
  // Argument object must not be mutated.
  const payload = { text: 'x\u2067y', dir: 'ltr' };
  parseClipboardPayload(payload);
  assert.equal(payload.text, 'x\u2067y');
});

test('arabic-indic digits attach to rtl while european digits stay ltr', () => {
  assert.equal(charDirection('٥'), null);
  const runs = bidiRuns('١٢٣', 'rtl');
  assert.equal(runs[0].dir, 'rtl');
  const latinRuns = bidiRuns('123', 'ltr');
  assert.equal(latinRuns[0].dir, 'ltr');
});
