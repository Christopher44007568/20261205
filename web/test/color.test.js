import test from 'node:test';
import assert from 'node:assert/strict';

import { parseHexColor, contrastRatio, isValidHexColor, withOpacity } from '../js/core/color.js';

test('parseHexColor supports 3 and 6 digit hex', () => {
  assert.deepEqual(parseHexColor('#fff'), { r: 255, g: 255, b: 255 });
  assert.deepEqual(parseHexColor('#1d4ed8'), { r: 29, g: 78, b: 216 });
  assert.equal(parseHexColor('red'), null);
  assert.equal(isValidHexColor('#ggg'), false);
});

test('contrast ratio matches known WCAG pairs', () => {
  assert.equal(contrastRatio('#ffffff', '#ffffff'), 1);
  const blackWhite = contrastRatio('#000000', '#ffffff');
  assert.ok(Math.abs(blackWhite - 21) < 0.01, `got ${blackWhite}`);
  const blueOnWhite = contrastRatio('#1d4ed8', '#ffffff');
  assert.ok(blueOnWhite > 5 && blueOnWhite < 9, `got ${blueOnWhite}`);
});

test('withOpacity clamps and formats alpha', () => {
  assert.equal(withOpacity('#000000', 50), 'rgba(0, 0, 0, 0.5)');
  assert.equal(withOpacity('#000000', 200), 'rgba(0, 0, 0, 1)');
});
