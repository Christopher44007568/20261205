#!/usr/bin/env node
// Reconciles the web formatter against the Go simulator over HTTP.
// Usage: node scripts/reconcile.mjs [baseUrl]

import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

import { formatMessage } from '../web/js/i18n.js';

const here = dirname(fileURLToPath(import.meta.url));
const baseUrl = process.argv[2] ?? 'http://127.0.0.1:8080';

let failures = 0;

async function checkLive() {
  const response = await fetch(`${baseUrl}/api/samples`);
  if (!response.ok) throw new Error(`samples endpoint returned ${response.status}`);
  const golden = await response.json();
  for (const sample of golden.messages) {
    const jsText = formatMessage(sample.locale, sample.messageId, sample.args ?? {});
    if (jsText !== sample.text) {
      failures += 1;
      console.error(`LIVE MISMATCH ${sample.locale}/${sample.messageId}: JS=${JSON.stringify(jsText)} GO=${JSON.stringify(sample.text)}`);
    }
  }
  console.log(`live reconciliation: ${golden.messages.length} samples checked against ${baseUrl}`);
}

function checkGoldenFile() {
  const goldenPath = join(here, '..', 'backend', 'testdata', 'golden.json');
  const golden = JSON.parse(readFileSync(goldenPath, 'utf8'));
  for (const sample of golden.messages) {
    const jsText = formatMessage(sample.locale, sample.messageId, sample.args ?? {});
    if (jsText !== sample.text) {
      failures += 1;
      console.error(`GOLDEN MISMATCH ${sample.locale}/${sample.messageId}`);
    }
  }
  console.log(`golden-file reconciliation: ${golden.messages.length} samples checked`);
}

checkGoldenFile();
try {
  await checkLive();
} catch (error) {
  console.warn(`live check skipped (${error.message}); golden-file check still applies`);
}

if (failures > 0) {
  console.error(`reconciliation failed with ${failures} mismatch(es)`);
  process.exit(1);
}
console.log('reconciliation OK');
