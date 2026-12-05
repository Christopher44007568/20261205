import test from 'node:test';
import assert from 'node:assert/strict';
import { createNavigationGuard } from '../web/js/navigation.js';

test('未手动导航时允许恢复保存的上次页', () => {
  const guard = createNavigationGuard(1);
  const result = guard.restore(4);
  assert.deepEqual(result, { restored: true, page: 4 });
  assert.equal(guard.page, 4);
});

test('用户后来选择的新页面不能被恢复覆盖', () => {
  const guard = createNavigationGuard(1);
  guard.userSelect(3);
  const result = guard.restore(1);
  assert.equal(result.restored, false);
  assert.equal(guard.page, 3);
});

test('systemSync 不视为用户选择，之后仍可恢复', () => {
  const guard = createNavigationGuard(1);
  guard.systemSync(2);
  assert.equal(guard.hasUserNavigated, false);
  const result = guard.restore(5);
  assert.equal(result.restored, true);
  assert.equal(guard.page, 5);
});

test('无保存页时恢复被安全跳过', () => {
  const guard = createNavigationGuard(2);
  const result = guard.restore(null);
  assert.deepEqual(result, { restored: false, page: 2 });
});
