import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  buildQueryText, createCondition, dedupeConditions, evaluateQuery, findConflicts,
  matchCondition, parseVariantQuery,
} from '../web/js/core/match.js';

const fullSupport = new Proxy({}, { get: () => true });
const env = {
  orientation: 'landscape',
  'prefers-contrast': 'no-preference',
  'forced-colors': 'none',
  'prefers-reduced-motion': 'no-preference',
  pointer: 'fine',
  'any-pointer': 'fine',
  hover: 'hover',
  'any-hover': 'hover',
  widthPx: 1000,
};

test('buildQueryText 组合方向/对比度/减少动效/指针/宽度', () => {
  const conditions = [
    createCondition('orientation', ':', 'landscape'),
    createCondition('prefers-contrast', ':', 'more'),
    createCondition('prefers-reduced-motion', ':', 'reduce'),
    createCondition('pointer', ':', 'fine'),
    createCondition('min-width', '>=', '600px'),
  ];
  const text = buildQueryText(conditions);
  assert.match(text, /\(orientation: landscape\)/);
  assert.match(text, /\(prefers-contrast: more\)/);
  assert.match(text, /\(prefers-reduced-motion: reduce\)/);
  assert.match(text, /\(pointer: fine\)/);
  assert.match(text, /\(min-width >= 600px\)/);
});

test('重复组合条件去重，不产生两个视觉状态', () => {
  const a = createCondition('pointer', ':', 'fine');
  const b = createCondition('pointer', ':', 'fine');
  const out = dedupeConditions([a, b]);
  assert.equal(out.length, 1);
});

test('宽度条件按模拟视口匹配', () => {
  const hit = matchCondition({ feature: 'min-width', op: '>=', value: '600px' }, env, fullSupport);
  assert.equal(hit.matched, true);
  const miss = matchCondition({ feature: 'max-width', op: '<=', value: '480px' }, env, fullSupport);
  assert.equal(miss.matched, false);
});

test('枚举特性冲突被检出', () => {
  const conflicts = findConflicts([
    createCondition('orientation', ':', 'landscape'),
    createCondition('orientation', ':', 'portrait'),
  ]);
  assert.equal(conflicts.length, 1);
  assert.match(conflicts[0].reason, /不能同时/);
});

test('min-width 大于 max-width 冲突', () => {
  const conflicts = findConflicts([
    createCondition('min-width', '>=', '900px'),
    createCondition('max-width', '<=', '400px'),
  ]);
  assert.equal(conflicts.length, 1);
});

test('冲突查询仍展示实际命中组合（部分命中）', () => {
  const result = evaluateQuery('(pointer: fine) and (pointer: coarse)', env, fullSupport);
  assert.equal(result.fullHit, false);
  const branch = result.orResults[0];
  assert.equal(branch.hits.length, 1);
  assert.equal(branch.hits[0].value, 'fine');
  assert.equal(branch.misses.length, 1);
});

test('浏览器不支持特性时标记回退', () => {
  const support = { 'prefers-contrast': false, pointer: true };
  const result = evaluateQuery('(prefers-contrast: more)', env, support);
  assert.equal(result.fullHit, false);
  assert.equal(result.fallback, true);
  assert.equal(result.orResults[0].unsupported.length, 1);
});

test('OR 查询任一分支全命中即命中', () => {
  const result = evaluateQuery(
    '(pointer: coarse), (min-width: 600px)', env, fullSupport);
  assert.equal(result.fullHit, true);
});

test('空查询解析为基础版本', () => {
  const parsed = parseVariantQuery('');
  assert.deepEqual(parsed, { or: [[]] });
  const result = evaluateQuery('', env, fullSupport);
  assert.equal(result.fullHit, true);
});
