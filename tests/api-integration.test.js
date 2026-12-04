// End-to-end HTTP contract tests. They start the Go server as a subprocess,
// so run `go build -o /tmp/ff-server ./cmd/server` first; the test skips
// itself when the binary or Go toolchain is unavailable.
import test from 'node:test';
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { existsSync, mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const BINARY = process.env.FF_SERVER_BIN || '/tmp/ff-server';
const BASE = process.env.FF_BASE_URL || '';

async function getJson(url, options = {}) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), options.timeoutMs || 3000);
  try {
    const response = await fetch(url, { signal: controller.signal, ...options });
    const text = await response.text();
    return { status: response.status, body: text ? JSON.parse(text) : null };
  } finally {
    clearTimeout(timer);
  }
}

async function withServer(run) {
  if (BASE) {
    await run(BASE);
    return;
  }
  if (!existsSync(BINARY)) {
    test.skip('Go server binary missing; set FF_SERVER_BIN or FF_BASE_URL');
    return;
  }
  const dir = mkdtempSync(join(tmpdir(), 'ff-e2e-'));
  const port = 43000 + Math.floor(Math.random() * 2000);
  const child = spawn(BINARY, ['-addr', `:${port}`, '-base', process.cwd(), '-data', join(dir, 'store.json')]);
  const base = `http://127.0.0.1:${port}`;
  await new Promise((resolve, reject) => {
    const ready = setTimeout(() => reject(new Error('server did not start')), 5000);
    const onData = (chunk) => {
      if (String(chunk).includes('listening')) {
        clearTimeout(ready);
        resolve();
      }
    };
    child.stdout.on('data', onData);
    child.stderr.on('data', onData);
    child.on('exit', (code) => reject(new Error(`server exited early: ${code}`)));
  });
  try {
    await run(base);
  } finally {
    child.kill('SIGTERM');
    rmSync(dir, { recursive: true, force: true });
  }
}

test('end-to-end: diagnostics, idempotent steps and retained measurements', async () => {
  await withServer(async (base) => {
    const created = await getJson(`${base}/api/resources`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ id: 'e2e-1', family: 'DejaVu Sans', url: '/x', format: 'truetype' }),
    });
    assert.equal(created.status, 201);

    const measurement = {
      resourceId: 'e2e-1', strategy: 'swap', regionId: 'r1',
      diagnostic: 'missing-glyph',
      layout: { maxShift: 2.5, shiftedGlyphs: 2 },
      readability: { sampledChars: 8, missingChars: 2, coverageRatio: 0.75, inkDelta: -0.04 },
    };
    await getJson(`${base}/api/measurements`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(measurement),
    });
    const repeat = await getJson(`${base}/api/measurements`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ...measurement, diagnostic: 'ok' }),
    });
    const list = await getJson(`${base}/api/measurements`);
    assert.equal(list.body.measurements.length, 1);
    assert.equal(repeat.body.diagnostic, 'ok');

    const step = { runId: 'e2e-run', resourceId: 'e2e-1', stepKey: 'load', status: 'failure', attempt: 1, errorCode: 'timeout', durationMs: 900 };
    const first = await getJson(`${base}/api/steps`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(step),
    });
    const second = await getJson(`${base}/api/steps`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(step),
    });
    assert.equal(first.body.deduplicated, false);
    assert.equal(second.body.deduplicated, true);
    const third = await getJson(`${base}/api/steps`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(step),
    });
    assert.equal(third.body.deduplicated, true);
    const trace = await getJson(`${base}/api/steps?runId=e2e-run`);
    assert.equal(trace.body.steps.length, 1);

    const removed = await getJson(`${base}/api/resources/e2e-1`, { method: 'DELETE' });
    assert.equal(removed.body.measurementsRetained, true);
    const afterDelete = await getJson(`${base}/api/measurements?resourceId=e2e-1`);
    assert.equal(afterDelete.body.measurements.length, 1);

    const missing = await getJson(`${base}/api/fonts/ghost.ttf/raw`);
    assert.equal(missing.status, 404);
    assert.equal(missing.body.error.code, 'missing-font');
  });
});

test('end-to-end: Go timeout-retry endpoint first stalls then resends with metadata', async () => {
  await withServer(async (base) => {
    const token = `e2e-${Date.now()}`;
    await assert.rejects(
      () => getJson(`${base}/api/test/timeout-retry?token=${token}&timeoutMs=200`, { timeoutMs: 250 }),
      /aborted/,
    );
    const resent = await getJson(`${base}/api/test/timeout-retry?token=${token}&timeoutMs=200`);
    assert.equal(resent.status, 200);
    assert.equal(resent.body.metadata.idempotency, 'token');
    assert.equal(resent.body.metadata.name, 'timeout-retry');
    assert.equal(resent.body.result.attempt, 2);
    assert.equal(resent.body.result.diagnostic, 'ok');
  });
});
