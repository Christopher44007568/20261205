import test from 'node:test';
import assert from 'node:assert/strict';

import { AccessibilityAnnouncer, Priority } from '../js/announcer.js';
import { formatMessage, MESSAGE_IDS } from '../js/i18n.js';
import { selectPlural } from '../js/plural.js';

class FakeTimers {
  constructor() {
    this.queue = [];
    this.id = 0;
  }
  set(fn, delay) {
    this.id += 1;
    this.queue.push({ id: this.id, fn, delay, at: this.now + delay });
    return this.id;
  }
  clear(id) {
    this.queue = this.queue.filter((job) => job.id !== id);
  }
  runAll() {
    const jobs = [...this.queue].sort((a, b) => a.at - b.at);
    this.queue = [];
    for (const job of jobs) job.fn();
  }
  get pending() {
    return this.queue.length;
  }
}

class FakeLiveRegion {
  constructor() {
    this.utterances = [];
  }
  speak(text, priority) {
    this.utterances.push({ text, priority });
  }
}

function makeAnnouncer(options = {}) {
  const timers = new FakeTimers();
  const region = new FakeLiveRegion();
  const announcer = new AccessibilityAnnouncer({
    liveRegion: region,
    setTimeoutFn: (fn, delay) => timers.set(fn, delay),
    clearTimeoutFn: (id) => timers.clear(id),
    nowFn: () => timers.now,
    ...options,
  });
  return { announcer, timers, region };
}

test('coalesces rapid updates and speaks only the merged final state', () => {
  const { announcer, timers, region } = makeAnnouncer();
  for (let count = 1; count <= 19; count += 1) announcer.filterApplied(count);
  assert.equal(region.utterances.length, 0, 'no speech before the debounce fires');
  assert.equal(timers.pending, 1);
  timers.runAll();
  assert.equal(region.utterances.length, 1);
  assert.equal(region.utterances[0].text, formatMessage('en', MESSAGE_IDS.FILTER_APPLIED, { count: '19' }));
});

test('the 20th rapid update flushes the merged final state immediately', () => {
  const { announcer, region } = makeAnnouncer();
  for (let count = 1; count <= 20; count += 1) announcer.filterApplied(count);
  assert.equal(region.utterances.length, 1);
  assert.equal(region.utterances[0].text, formatMessage('en', MESSAGE_IDS.FILTER_APPLIED, { count: '20' }));
});

test('an error is never overwritten by an ordinary save message', () => {
  const { announcer, timers, region } = makeAnnouncer();
  announcer.saveFailed('network timeout');
  announcer.saveSucceeded();
  timers.runAll();
  assert.equal(region.utterances.length, 1);
  assert.match(region.utterances[0].text, /network timeout/);
  assert.equal(region.utterances[0].priority, Priority.ERROR);
});

test('a later error replaces a pending ordinary message for the same key', () => {
  const { announcer, timers, region } = makeAnnouncer();
  announcer.saveSucceeded();
  announcer.saveFailed('disk full');
  timers.runAll();
  assert.equal(region.utterances.length, 1);
  assert.match(region.utterances[0].text, /disk full/);
});

test('switching locale re-renders pending and future messages in the new locale', () => {
  const { announcer, timers, region } = makeAnnouncer({ locale: 'en' });
  announcer.saveSucceeded();
  announcer.setLocale('zh');
  assert.equal(timers.pending, 1, 'flush is rescheduled after locale switch');
  timers.runAll();
  assert.deepEqual(region.utterances.map((u) => u.text), ['保存成功。']);

  announcer.filterApplied(5);
  timers.runAll();
  assert.equal(region.utterances.at(-1).text, '已应用筛选：5 条匹配记录。');
});

test('hiding the page pauses speech; resume speaks final state in current locale', () => {
  const { announcer, timers, region } = makeAnnouncer({ locale: 'en' });
  announcer.filterApplied(1);
  announcer.filterApplied(2);
  announcer.setVisible(false);
  assert.equal(timers.pending, 0, 'pending utterance is cancelled while hidden');
  timers.runAll();
  assert.equal(region.utterances.length, 0);

  // More coalescing happens while hidden, then the language changes.
  announcer.filterApplied(3);
  announcer.setLocale('zh');
  announcer.setVisible(true);
  assert.equal(region.utterances.length, 1);
  assert.equal(region.utterances[0].text, '已应用筛选：3 条匹配记录。');
});

test('language switch while hidden does not speak; resume uses the new locale', () => {
  const { announcer, region } = makeAnnouncer();
  announcer.saveSucceeded();
  announcer.setVisible(false);
  announcer.setLocale('pl');
  announcer.setVisible(true);
  assert.deepEqual(region.utterances.map((u) => u.text), ['Zapisano pomyślnie.']);
});

test('disabling announcements does not throw and keeps business calls working', () => {
  const { announcer, timers, region } = makeAnnouncer();
  announcer.setEnabled(false);
  assert.doesNotThrow(() => {
    announcer.saveSucceeded();
    announcer.saveFailed('x');
    announcer.batchSummary('B-1', 3, 0);
  });
  timers.runAll();
  assert.equal(region.utterances.length, 0);

  announcer.setEnabled(true);
  announcer.saveSucceeded();
  timers.runAll();
  assert.equal(region.utterances.length, 1);
});

test('retrying the same batch with unchanged final state does not repeat the old summary', () => {
  const { announcer, timers, region } = makeAnnouncer();
  announcer.batchSummary('B-9', 4, 2, 'B-9#0');
  timers.runAll();
  assert.equal(region.utterances.length, 1);

  announcer.batchSummary('B-9', 4, 2, 'B-9#1');
  timers.runAll();
  assert.equal(region.utterances.length, 1, 'identical final state after retry is suppressed');

  announcer.batchSummary('B-9', 6, 0, 'B-9#2');
  timers.runAll();
  assert.equal(region.utterances.length, 2, 'changed final state is announced');
});

test('errors sort ahead of normal messages in the same flush', () => {
  const { announcer, timers, region } = makeAnnouncer();
  announcer.saveSucceeded();
  announcer.error('boom');
  timers.runAll();
  assert.equal(region.utterances[0].priority, Priority.ERROR);
});

test('a failed batch announces both the summary and the failure detail once', () => {
  const { announcer, timers, region } = makeAnnouncer({ locale: 'zh' });
  announcer.batchSummary('B-4', 4, 2, 'B-4#0');
  announcer.batchFailed('B-4', 'simulated rejection', 'B-4#0');
  timers.runAll();
  assert.equal(region.utterances.length, 2);
  assert.equal(region.utterances[0].priority, Priority.ERROR);
  assert.match(region.utterances[0].text, /失败/);

  // Retrying with the same final state and detail suppresses both messages.
  announcer.batchSummary('B-4', 4, 2, 'B-4#1');
  announcer.batchFailed('B-4', 'simulated rejection', 'B-4#1');
  timers.runAll();
  assert.equal(region.utterances.length, 2, 'retry must not re-announce the old batch summary');
});

test('plural rules match the CLDR expectations for en, zh and pl', () => {
  assert.equal(selectPlural('en', '1'), 'one');
  assert.equal(selectPlural('en', '2'), 'other');
  assert.equal(selectPlural('zh', '3'), 'other');
  assert.equal(selectPlural('pl', '1'), 'one');
  assert.equal(selectPlural('pl', '2'), 'few');
  assert.equal(selectPlural('pl', '5'), 'many');
  assert.equal(selectPlural('pl', '12'), 'many');
  assert.equal(selectPlural('pl', '22'), 'few');
  assert.equal(selectPlural('pl', '1.5'), 'other');
});

test('polish batch summary renders the correct plural forms', () => {
  const text = formatMessage('pl', MESSAGE_IDS.BATCH_SUMMARY, {
    batchId: 'B-7',
    succeeded: '2',
    failed: '5',
  });
  assert.equal(
    text,
    'Partia B-7: 2 rekordy udały się, 5 rekordów nie udało się.',
  );
});
