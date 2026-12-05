#!/usr/bin/env node
// smoke-api.mjs — 不依赖浏览器的 API 契约冒烟检查。
// 用法：BASE_URL=http://127.0.0.1:18080 node scripts/smoke-api.mjs
const base = process.env.BASE_URL || 'http://127.0.0.1:18080';

let failures = 0;
function check(name, cond, detail) {
  if (cond) {
    console.log('  ✓ ' + name);
  } else {
    failures++;
    console.error('  ✗ ' + name + (detail ? ' — ' + detail : ''));
  }
}

async function api(method, path, body) {
  const res = await fetch(base + path, {
    method,
    headers: body ? { 'Content-Type': 'application/json' } : undefined,
    body: body ? JSON.stringify(body) : undefined
  });
  let json = null;
  try { json = await res.json(); } catch {}
  return { status: res.status, json };
}

console.log('smoke against ' + base);

const health = await api('GET', '/api/health');
check('health 200', health.status === 200 && health.json.ok === true, JSON.stringify(health.json));

const wsList = await api('GET', '/api/workspaces');
check('three workspaces', wsList.json?.workspaces?.length === 3, JSON.stringify(wsList.json?.workspaces?.map(w => w.id)));

for (const [scenario, wantStatus, wantBranch, wantCode] of [
  ['empty', 200, 'empty-data', 'WORKSPACE_EMPTY'],
  ['error', 500, 'load-error', 'SIMULATED_LOAD_FAILURE'],
  ['no-results', 200, 'search-no-results', 'SEARCH_NO_RESULTS'],
  ['forbidden', 403, 'forbidden', 'WORKSPACE_FORBIDDEN'],
]) {
  await api('POST', '/api/simulator/scenario', { workspace: 'all', scenario });
  const r = await api('GET', '/api/workspaces/projects/items?q=%E7%84%A6%E7%82%B9&status=all');
  const payload = r.json;
  const branch = payload?.failureBranch || payload?.error?.failureBranch;
  const code = payload?.notice?.code || payload?.error?.code;
  const reason = payload?.notice?.reason || payload?.error?.reason || '';
  const steps = payload?.notice?.nextSteps || payload?.error?.nextSteps || [];
  check(`state ${scenario}: HTTP ${wantStatus}`, r.status === wantStatus, `got ${r.status}`);
  check(`state ${scenario}: branch ${wantBranch}`, branch === wantBranch, `got ${branch}`);
  check(`state ${scenario}: code ${wantCode}`, code === wantCode, `got ${code}`);
  check(`state ${scenario}: non-empty reason`, typeof reason === 'string' && reason.length > 10);
  check(`state ${scenario}: >=2 next steps`, Array.isArray(steps) && steps.length >= 2, `got ${steps.length}`);
}

await api('POST', '/api/simulator/reset', {});
const normal = await api('GET', '/api/workspaces/projects/items?q=%E7%84%A6%E7%82%B9');
check('reset restores filtered data', normal.status === 200 && normal.json.total === 2, `total=${normal.json?.total}`);
check('query echoed for retry preservation', normal.json.query?.q === '焦点', JSON.stringify(normal.json.query));

const guide = await api('GET', '/api/action-guide?workspace=projects');
check('guide has source/version/failureBranch',
  guide.json?.source && typeof guide.json?.version === 'number' && guide.json?.failureBranch === 'none',
  JSON.stringify({ s: guide.json?.source, v: guide.json?.version, b: guide.json?.failureBranch }));
check('guide embeds empty-result sample', guide.json?.emptySample?.count === 0 && Array.isArray(guide.json.emptySample.items));

const emptyGuide = await api('GET', '/api/action-guide?workspace=projects&mode=empty');
check('guide empty branch', emptyGuide.json?.failureBranch === 'empty-result' && emptyGuide.json.source === 'go-empty-sample');

const errorGuide = await api('GET', '/api/action-guide?workspace=projects&mode=error');
check('guide error branch HTTP 500', errorGuide.status === 500 && errorGuide.json?.failureBranch === 'service-error' && !!errorGuide.json?.error?.reason);

const gv = guide.json.version;
const races = await Promise.all([1, 2, 3].map(i => api('POST', '/api/action-guide/modify', {
  workspaceId: 'projects', expectedVersion: gv, actor: 'smoke-' + i,
  steps: [{ id: 's' + i, title: 'smoke ' + i, action: 'create-item' }]
})));
const wins = races.filter(r => r.json?.failureBranch === 'none').length;
const conflicts = races.filter(r => r.json?.failureBranch === 'version-conflict').length;
check('concurrent guide modify: exactly 1 win', wins === 1, `wins=${wins}`);
check('concurrent guide modify: 2 version conflicts', conflicts === 2, `conflicts=${conflicts}`);
check('every race result has source/version/branch', races.every(r => r.json?.source != null && r.json?.version != null && r.json?.failureBranch));

const resetSim = await api('POST', '/api/simulator/reset', {});
check('simulator reset ok', resetSim.json?.ok === true);

if (failures > 0) {
  console.error(`\nsmoke failed: ${failures} check(s) failed`);
  process.exit(1);
}
console.log('\nall smoke checks passed');
