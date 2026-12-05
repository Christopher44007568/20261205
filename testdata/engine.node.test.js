import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { render, protectedTokensPreserved, countOccurrences, RATIOS } from '../cmd/server/assets/js/engine.js';
import { tokenize } from '../cmd/server/assets/js/tokens.js';

const here = dirname(fileURLToPath(import.meta.url));
const fixture = JSON.parse(readFileSync(join(here, 'cases.json'), 'utf8'));

test('golden fixtures match the JS engine byte-for-byte', () => {
  assert.ok(fixture.cases.length >= 18);
  for (const c of fixture.cases) {
    const r = render(c.source, { ratio: c.ratio });
    assert.equal(r.text, c.golden, `golden mismatch for ${c.name}`);
    assert.equal(r.fingerprint, c.fingerprint, `fingerprint mismatch for ${c.name}`);
    assert.ok(protectedTokensPreserved(r), `protected order broken for ${c.name}`);
  }
});

test('repeated generation of the same source is stable', () => {
  const sources = [
    '保存（Ctrl+S）',
    '欢迎 {userName}，<a href="https://example.com">链接</a>',
    '极端长度下仍能定位被截断的控件',
  ];
  for (const src of sources) {
    const first = render(src, { ratio: 2 });
    for (let i = 0; i < 10; i += 1) {
      const again = render(src, { ratio: 2 });
      assert.equal(again.text, first.text);
      assert.equal(again.fingerprint, first.fingerprint);
    }
  }
});

test('ratio 1 keeps the source verbatim', () => {
  const src = '保存（Ctrl+S）欢迎 {name} https://example.com';
  assert.equal(render(src, { ratio: 1 }).text, src);
});

test('length grows monotonically with ratio', () => {
  const src = '伪本地化预览会把界面字符串按所选膨胀比例确定性地拉长以检查布局';
  let prev = render(src, { ratio: 1 }).pseudoRunes;
  for (const ratio of RATIOS.slice(1)) {
    const r = render(src, { ratio });
    assert.ok(r.pseudoRunes >= prev, `ratio ${ratio} length ${r.pseudoRunes} < ${prev}`);
    prev = r.pseudoRunes;
  }
});

test('plain segment reaches exact target rune count', () => {
  const src = '新建文档'; // 4 runes
  const want = { 1: 4, 1.25: 5, 1.5: 6, 2: 8, 3: 12, 4: 16, 8: 32 };
  for (const [ratio, n] of Object.entries(want)) {
    assert.equal(render(src, { ratio: Number(ratio) }).pseudoRunes, n);
  }
});

test('placeholders and protected spans are neither duplicated nor lost', () => {
  const sources = [
    '变量 {userName} 与 {count} 重复 {userName}',
    '快捷键 Ctrl+S、Ctrl+Shift+P 与 ⌘C',
    '链接 <a href="https://a.example/x">A</a>、[B](https://b.example/y)、https://c.example/z',
    'printf %s %1$d %.2f %% 与 ${traceId}',
  ];
  for (const src of sources) {
    const r = render(src, { ratio: 3 });
    for (const value of r.protectedValues) {
      assert.equal(
        countOccurrences(r.text, value),
        countOccurrences(src, value),
        `count changed for ${JSON.stringify(value)} in ${JSON.stringify(src)}`,
      );
    }
    assert.ok(protectedTokensPreserved(r), `order broken for ${src}`);
  }
});

test('switching ratio keeps the same protected sequence', () => {
  const src = '保存（Ctrl+S）：{userName} 请访问 https://example.com 或 [文档](https://d.example)';
  const base = render(src, { ratio: 1.5 });
  for (const ratio of RATIOS) {
    const r = render(src, { ratio });
    assert.deepEqual(r.protectedValues, base.protectedValues, `protected changed at ${ratio}`);
    assert.ok(protectedTokensPreserved(r));
  }
});

test('tokenizer classifies every protection category', () => {
  const count = (src, type) => tokenize(src).filter((t) => t.type === type).length;
  assert.equal(count('保存（Ctrl+S）', 'shortcut'), 1);
  assert.equal(count('保存（Ctrl+S）', 'text'), 2);
  assert.equal(count('{name} 与 {{count}}', 'variable'), 2);
  assert.equal(count('<a href="u">x</a>', 'link'), 1);
  assert.equal(count('[x](https://y)', 'link'), 1);
  assert.equal(count('https://a.b/c', 'link'), 1);
  assert.equal(count('F5 与 Esc 与 Ctrl+Shift+P', 'shortcut'), 3);
  assert.equal(count('Ctrl+,', 'shortcut'), 1);
  assert.equal(count('普通英文 Table 与 F50 不应误判', 'shortcut'), 0);
  assert.equal(count('复制 ⌘C 或 Ctrl+C', 'shortcut'), 2);
});

test('extreme ratio still produces a bounded deterministic string', () => {
  const src = '极端长度下仍能定位被截断的控件';
  const r8 = render(src, { ratio: 8 });
  assert.equal(r8.pseudoRunes, 15 * 8);
  assert.equal(r8.text, render(src, { ratio: 8 }).text);
});
