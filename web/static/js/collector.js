// Live collection. The collector keeps running regardless of the active
// filters: filters only change which stored records the UI displays.
import { CAUSES, classifyCause, recordSignal, rectDelta } from './causes.js';
import { buildRecord } from './attribution.js';

export class Collector {
  constructor({ storage, sessionId, version, root = typeof document !== 'undefined' ? document : null }) {
    this.storage = storage;
    this.sessionId = sessionId;
    this.version = version;
    this.root = root;
    this.signals = [];
    this.rects = new Map();
    this.running = false;
    this.observers = [];
    this.rafId = 0;
    this.onRecord = null;
  }

  start() {
    if (this.running || !this.root) return;
    this.running = true;
    this.watchInsertions();
    this.watchFonts();
    this.watchImages();
    this.watchLayoutShiftAPI();
    this.snapshotAll();
    this.scheduleScan();
  }

  stop() {
    this.running = false;
    if (this.rafId && typeof cancelAnimationFrame === 'function') {
      cancelAnimationFrame(this.rafId);
    }
    for (const observer of this.observers) {
      try {
        observer.disconnect();
      } catch {
        // observer may already be disconnected
      }
    }
    this.observers = [];
  }

  watchInsertions() {
    if (typeof MutationObserver === 'undefined') return;
    const observer = new MutationObserver((mutations) => {
      for (const mutation of mutations) {
        if (mutation.addedNodes.length > 0) {
          recordSignal(this.signals, CAUSES.INSERTION, this.now());
        }
      }
    });
    observer.observe(this.root, { childList: true, subtree: true });
    this.observers.push(observer);
  }

  watchFonts() {
    const fonts = this.root && this.root.fonts;
    if (!fonts || typeof fonts.addEventListener !== 'function') return;
    fonts.addEventListener('loadingdone', () => {
      recordSignal(this.signals, CAUSES.FONT, this.now());
    });
  }

  watchImages() {
    if (typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver((entries) => {
      if (entries.some((entry) => entry.target && entry.target.tagName === 'IMG')) {
        recordSignal(this.signals, CAUSES.IMAGE, this.now());
      }
    });
    const images = this.root.querySelectorAll ? this.root.querySelectorAll('img') : [];
    images.forEach((img) => observer.observe(img));
    this.observers.push(observer);
  }

  watchLayoutShiftAPI() {
    if (typeof PerformanceObserver === 'undefined') return;
    try {
      const observer = new PerformanceObserver((list) => {
        for (const entry of list.getEntries()) {
          if (!entry.hadRecentInput) this.handleNativeShift(entry);
        }
      });
      observer.observe({ type: 'layout-shift', buffered: true });
      this.observers.push(observer);
    } catch {
      // layout-shift type unsupported: rAF scan still covers movement.
    }
  }

  handleNativeShift(entry) {
    const sources = entry.sources || [];
    for (const source of sources) {
      if (source && source.node) {
        this.captureShift(source.node, entry.value, entry.startTime);
      }
    }
  }

  snapshotAll() {
    if (!this.root || !this.root.querySelectorAll) return;
    this.rects.clear();
    for (const element of this.root.querySelectorAll('body *')) {
      this.rects.set(element, this.readRect(element));
    }
  }

  readRect(element) {
    const rect = element.getBoundingClientRect();
    return { left: rect.left, top: rect.top, width: rect.width, height: rect.height };
  }

  scheduleScan() {
    if (!this.running) return;
    if (typeof requestAnimationFrame !== 'function') return;
    const scan = () => {
      this.scan();
      this.rafId = requestAnimationFrame(scan);
    };
    this.rafId = requestAnimationFrame(scan);
  }

  scan() {
    if (!this.root || !this.root.querySelectorAll) return;
    const seen = new Set();
    for (const element of this.root.querySelectorAll('body *')) {
      seen.add(element);
      const prev = this.rects.get(element);
      const next = this.readRect(element);
      if (!prev) {
        this.rects.set(element, next);
        continue;
      }
      const delta = rectDelta(prev, next);
      if (delta.moved) {
        const score = Math.abs(delta.deltaX) * 0.001 + Math.abs(delta.deltaY) * 0.002;
        this.captureShift(element, score, performance.now(), { prevRect: prev, nextRect: next });
      }
      this.rects.set(element, next);
    }
    for (const key of [...this.rects.keys()]) {
      if (!seen.has(key)) this.rects.delete(key);
    }
  }

  // captureShift is also used by the demo harness to inject deterministic
  // shifts without a real rendering pipeline.
  captureShift(element, score, timeOrigin = this.now(), override = {}) {
    const prevRect = override.prevRect || this.rects.get(element) || this.readRect(element);
    const nextRect = override.nextRect || this.readRect(element);
    const cause = classifyCause(timeOrigin, this.signals);
    const record = buildRecord({
      element,
      cause,
      prevRect,
      nextRect,
      score,
      sessionId: this.sessionId,
      version: this.version,
      now: new Date().toISOString(),
    });
    this.storage.appendRecord(record);
    if (this.onRecord) this.onRecord(record);
    return record;
  }

  // injectSignal lets tests and the demo page mark an upcoming cause.
  injectSignal(cause, at) {
    recordSignal(this.signals, cause, at ?? this.now());
  }

  now() {
    return typeof performance !== 'undefined' && performance.now ? performance.now() : Date.now();
  }
}
