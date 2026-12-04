// Node test runner: node --test testdata/icu.node.test.js
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

import { parse } from '../cmd/server/assets/js/parser.js';
import { validate } from '../cmd/server/assets/js/validator.js';
import { format } from '../cmd/server/assets/js/formatter.js';

const here = dirname(fileURLToPath(import.meta.url));
const cases = JSON.parse(readFileSync(join(here, 'cases.json'), 'utf8'));

test('syntax errors are rejected', () => {
  for (const src of cases.syntaxErrors) {
    assert.throws(() => parse(src), undefined, src);
  }
});

test('valid syntax parses', () => {
  for (const src of cases.validSyntax) {
    assert.ok(Array.isArray(parse(src)), src);
  }
});

test('validation kinds', () => {
  for (const tc of cases.validation) {
    const res = validate(tc.source, tc.locale, tc.params);
    const got = [...new Set(res.diagnostics.map((d) => d.kind))].sort();
    const want = [...tc.wantKinds].sort();
    assert.deepEqual(got, want, `${tc.name}: kinds`);
    assert.equal(res.valid, tc.valid, `${tc.name}: valid`);
  }
});

test('rendering', () => {
  for (const group of cases.render) {
    for (const tc of group.cases) {
      const res = format(group.source, group.locale, tc.params);
      assert.equal(res.text, tc.want, `${group.name}: text`);
      if (tc.wantIssues) assert.equal(res.issues.length, tc.wantIssues, `${group.name}: issues`);
    }
  }
});

test('nested message variables are all checked', () => {
  const res = validate(
    '{a, plural, other {{b, select, x {{c}} other {d}}}}',
    'en',
    ['a'],
  );
  assert.ok(res.diagnostics.some((d) => d.kind === 'missing_variable' && d.name === 'b'));
  assert.ok(res.diagnostics.some((d) => d.kind === 'missing_variable' && d.name === 'c'));
});
