// AccessibilityAnnouncer coalesces rapid screen-reader messages so that
// only final merged state is ever spoken. It is a pure side channel:
// disabling announcements never affects business operations.

import { formatMessage } from './i18n.js';
import { MESSAGE_IDS } from './catalog.js';

export const Priority = Object.freeze({
  NORMAL: 10,
  ERROR: 100,
});

const DEFAULT_FLUSH_DELAY_MS = 120;
const DEFAULT_RAPID_LIMIT = 20;

function stableStringify(value) {
  if (value === null || typeof value !== 'object') return JSON.stringify(value);
  const sorted = {};
  for (const key of Object.keys(value).sort()) sorted[key] = value[key];
  return JSON.stringify(sorted);
}

export class AccessibilityAnnouncer {
  constructor(options = {}) {
    this.liveRegion = options.liveRegion ?? null;
    this.locale = options.locale ?? 'en';
    this.flushDelayMs = options.flushDelayMs ?? DEFAULT_FLUSH_DELAY_MS;
    this.rapidLimit = options.rapidLimit ?? DEFAULT_RAPID_LIMIT;
    this.enabled = options.enabled ?? true;
    this.visible = options.visible ?? true;
    this.setTimeoutFn = options.setTimeoutFn ?? setTimeout;
    this.clearTimeoutFn = options.clearTimeoutFn ?? clearTimeout;
    this.nowFn = options.nowFn ?? (() => Date.now());

    this.pendingByKey = new Map();
    this.spokenSignatures = new Set();
    this.timer = null;
    this.rapidCount = 0;
    this.sequence = 0;
  }

  // Semantic entry points -------------------------------------------------

  saveSucceeded() {
    this.push({
      key: 'save',
      priority: Priority.NORMAL,
      messageId: MESSAGE_IDS.SAVE_SUCCEEDED,
      args: {},
    });
  }

  saveFailed(detail) {
    this.push({
      key: 'save',
      priority: Priority.ERROR,
      messageId: MESSAGE_IDS.SAVE_FAILED,
      args: { detail: String(detail) },
    });
  }

  filterApplied(count) {
    this.push({
      key: 'filter',
      priority: Priority.NORMAL,
      messageId: MESSAGE_IDS.FILTER_APPLIED,
      args: { count: String(count) },
    });
  }

  batchSummary(batchId, succeeded, failed, retryToken = null) {
    const entry = {
      key: `batch:${batchId}`,
      batchId: String(batchId),
      priority: failed > 0 ? Priority.ERROR : Priority.NORMAL,
      messageId: MESSAGE_IDS.BATCH_SUMMARY,
      args: {
        batchId: String(batchId),
        succeeded: String(succeeded),
        failed: String(failed),
      },
    };
    if (retryToken !== null) entry.retryToken = String(retryToken);
    this.push(entry);
  }

  batchFailed(batchId, detail, retryToken = null) {
    const entry = {
      key: `batch:${batchId}:failed`,
      batchId: String(batchId),
      priority: Priority.ERROR,
      messageId: MESSAGE_IDS.BATCH_FAILED,
      args: { batchId: String(batchId), detail: String(detail) },
    };
    if (retryToken !== null) entry.retryToken = String(retryToken);
    this.push(entry);
  }

  error(detail) {
    this.push({
      key: `error:${this.sequence}`,
      priority: Priority.ERROR,
      messageId: MESSAGE_IDS.ERROR_GENERIC,
      args: { detail: String(detail) },
    });
  }

  // Core state machine ----------------------------------------------------

  push(entry) {
    // Announcements are advisory only; callers' business logic continues
    // regardless of the on/off switch.
    if (!this.enabled) return;

    const normalized = {
      ...entry,
      locale: this.locale,
      sequence: this.sequence++,
      enqueuedAt: this.nowFn(),
    };
    const existing = this.pendingByKey.get(normalized.key);

    // Errors are never overwritten by ordinary messages for the same key.
    if (existing && existing.priority === Priority.ERROR && normalized.priority !== Priority.ERROR) {
      return;
    }
    this.pendingByKey.set(normalized.key, normalized);
    this.rapidCount += 1;

    if (!this.visible) {
      // While hidden, keep coalescing the final state but never schedule
      // speech; resume() flushes once in the current locale.
      return;
    }
    if (this.rapidCount >= this.rapidLimit) {
      // Twenty rapid updates: speak only the merged final state.
      this.flush();
      return;
    }
    this.scheduleFlush();
  }

  scheduleFlush() {
    if (this.timer !== null) this.clearTimeoutFn(this.timer);
    this.timer = this.setTimeoutFn(() => this.flush(), this.flushDelayMs);
  }

  setLocale(locale) {
    if (locale === this.locale) return;
    this.locale = locale;
    // Cancel anything waiting to be spoken; pending entries retain their
    // message ID + args and are re-rendered in the new locale on flush.
    if (this.timer !== null) {
      this.clearTimeoutFn(this.timer);
      this.timer = null;
    }
    for (const entry of this.pendingByKey.values()) entry.locale = locale;
    if (this.visible && this.pendingByKey.size > 0) this.scheduleFlush();
  }

  setVisible(visible) {
    const next = Boolean(visible);
    if (next === this.visible) return;
    this.visible = next;
    if (!next) {
      // Pause: hold pending entries but cancel the pending utterance.
      if (this.timer !== null) {
        this.clearTimeoutFn(this.timer);
        this.timer = null;
      }
      return;
    }
    // Resume: speak only the coalesced final state, in the current locale.
    if (this.pendingByKey.size > 0) this.flush();
  }

  setEnabled(enabled) {
    this.enabled = Boolean(enabled);
    if (!this.enabled) {
      this.pendingByKey.clear();
      this.rapidCount = 0;
      if (this.timer !== null) {
        this.clearTimeoutFn(this.timer);
        this.timer = null;
      }
    }
  }

  signatureOf(entry) {
    // Deliberately excludes retryToken/sequence: retrying the same batch
    // with an unchanged final state must not re-announce the old summary.
    return [
      entry.locale,
      entry.batchId ?? '',
      entry.messageId,
      stableStringify(entry.args),
    ].join('|');
  }

  flush() {
    if (this.timer !== null) {
      this.clearTimeoutFn(this.timer);
      this.timer = null;
    }
    if (!this.visible || !this.enabled || this.pendingByKey.size === 0) {
      this.pendingByKey.clear();
      this.rapidCount = 0;
      return [];
    }
    const entries = [...this.pendingByKey.values()]
      .map((entry) => ({ ...entry, locale: this.locale }))
      .sort((a, b) => b.priority - a.priority || a.sequence - b.sequence);
    this.pendingByKey.clear();
    this.rapidCount = 0;

    const spoken = [];
    for (const entry of entries) {
      const signature = this.signatureOf(entry);
      if (this.spokenSignatures.has(signature)) continue;
      const text = formatMessage(this.locale, entry.messageId, entry.args);
      this.spokenSignatures.add(signature);
      if (this.liveRegion) this.liveRegion.speak(text, entry.priority);
      spoken.push({ text, priority: entry.priority, signature });
    }
    return spoken;
  }

  // Test/teardown helper.
  resetDedupHistory() {
    this.spokenSignatures.clear();
  }
}
