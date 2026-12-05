import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

import { formatMessage } from '../js/i18n.js';

const here = dirname(fileURLToPath(import.meta.url));
const goldenPath = join(here, '..', '..', 'backend', 'testdata', 'golden.json');
const golden = JSON.parse(readFileSync(goldenPath, 'utf8'));

test('every Go-rendered golden message renders identically in JavaScript', () => {
  for (const sample of golden.messages) {
    const jsText = formatMessage(sample.locale, sample.messageId, sample.args ?? {});
    assert.equal(
      jsText,
      sample.text,
      `mismatch for ${sample.locale}/${sample.messageId} with args ${JSON.stringify(sample.args)}`,
    );
  }
});

test('golden batch announcements match the JavaScript formatter', () => {
  for (const [locale, messages] of Object.entries(golden.batchMessages)) {
    for (const [messageId, text] of Object.entries(messages)) {
      const args =
        messageId === 'batch.summary'
          ? {
              batchId: golden.batch.batchId,
              succeeded: String(golden.batch.succeeded),
              failed: String(golden.batch.failed),
            }
          : { batchId: golden.batch.batchId, detail: golden.batch.failures[0].reason
                ? `${golden.batch.failed} record(s) rejected, first id: ${golden.batch.failures[0].id}`
                : '' };
      assert.equal(formatMessage(locale, messageId, args), text);
    }
  }
});

test('the deterministic simulator marks every third record as failed', () => {
  const failedIds = golden.batch.failures.map((failure) => failure.id);
  assert.deepEqual(failedIds, ['r-3', 'r-6']);
  assert.equal(golden.batch.succeeded, 4);
  assert.equal(golden.batch.failed, 2);
  assert.equal(golden.batch.retryToken, 'B-GOLDEN#1');
});
