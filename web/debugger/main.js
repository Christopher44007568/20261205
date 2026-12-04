// Entry point: wires DOM collection, pure analyzer, overlay, panel and drafts.

import { collectDescriptors } from './collector.js';
import { LayerAnalyzer } from './analyzer.js';
import { DraftStore } from './draft-store.js';
import { DebuggerPanel } from './panel.js';
import { HighlightOverlay } from './highlight.js';

async function fetchServerVersion() {
  try {
    const res = await fetch('/__layerdebug/version', { headers: { Accept: 'application/json' } });
    const header = res.headers.get('X-LayerDebug-Server-Version');
    const data = await res.json().catch(() => ({}));
    return header || data.server || 'unknown';
  } catch {
    return 'file-mode (no local server)';
  }
}

class LayerDebugger {
  constructor() {
    this.drafts = new DraftStore();
    this.overlay = new HighlightOverlay();
    this.applyingEdit = false;
    this.collect(true);
    this._bindReactions();
    this._bindPageEvents();
  }

  async mount() {
    this.serverVersion = await fetchServerVersion();
    this.panel = new DebuggerPanel({
      analyzer: this.analyzer,
      drafts: this.drafts,
      serverVersion: this.serverVersion,
    });
    this._wirePanel();
    this._updateOverlay();
  }

  collect(initial = false) {
    this.descriptors = collectDescriptors(document.body);
    if (initial) {
      this.analyzer = new LayerAnalyzer(this.descriptors);
    } else {
      this.analyzer.setDescriptors(this.descriptors);
      this.panel && this.panel.render();
    }
  }

  _bindReactions() {
    this._pickHandler = (event) => {
      if (!this.panel || !this.panel.pickMode) return;
      event.preventDefault();
      event.stopPropagation();
      const target = document.elementFromPoint(event.clientX, event.clientY);
      const hit = this.descriptors.find((d) => d.elementRef === target);
      if (hit) this.panel.select(hit.id);
    };
    document.addEventListener('click', this._pickHandler, true);
  }

  _bindPageEvents() {
    let frame = 0;
    const scheduleRemeasure = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => this.remeasureGeometry());
    };
    window.addEventListener('resize', scheduleRemeasure);
    window.visualViewport?.addEventListener('resize', scheduleRemeasure);
    if (window.visualViewport) {
      window.visualViewport.addEventListener('scroll', scheduleRemeasure);
    }
    this._observer = new MutationObserver(() => {
      if (this.applyingEdit) return;
      this.collect(false);
      this._updateOverlay();
    });
    this._observer.observe(document.body, {
      attributes: true,
      childList: true,
      subtree: true,
      attributeFilter: ['class', 'style', 'hidden'],
    });
  }

  remeasureGeometry() {
    const fresh = collectDescriptors(document.body);
    this.analyzer.setDescriptors(fresh);
    this.descriptors = fresh;
    this.analyzer.geometryChanged();
    this.panel?.render();
    this._updateOverlay();
  }

  _wirePanel() {
    this.panel.addEventListener('select', () => this._updateOverlay());
    this.panel.addEventListener('close', () => this.destroy());
    this.panel.addEventListener('remeasure', () => this.remeasureGeometry());
    this.panel.addEventListener('zindex', ({ detail }) => this.applyZIndex(detail));
    this.panel.addEventListener('canceltask', ({ detail }) => {
      this.drafts.addDraft(detail);
      this.panel.renderDrafts();
    });
  }

  applyZIndex({ id, value }) {
    const descriptor = this.analyzer.get(id);
    if (!descriptor) return;
    const element = descriptor.elementRef;
    this.applyingEdit = true;
    if (element) element.style.zIndex = value === null ? '' : String(value);
    const computed = window.getComputedStyle(element);
    descriptor.zIndex = computed.zIndex === 'auto' ? null : Number(computed.zIndex);
    const affected = this.analyzer.applyZIndexChange(id, descriptor.zIndex);
    this.applyingEdit = false;
    this.panel.render();
    this._updateOverlay();
    console.info('[layerdebug] z-index change scoped to contexts:', affected);
  }

  _updateOverlay() {
    if (!this.panel) return;
    const selected = this.panel.selectedId;
    const occluders = selected
      ? this.analyzer.occlusionFor(selected).coveredBy.map((pair) => pair.upperId)
      : [];
    const clipped = selected
      ? this.analyzer.ancestorChain(selected)
        .filter((item) => item.clips)
        .map((item) => this.analyzer.effectiveRect(item.id))
      : [];
    this.overlay.render({ selected, occluders, clipped, analyzer: this.analyzer });
  }

  destroy() {
    document.removeEventListener('click', this._pickHandler, true);
    this._observer?.disconnect();
    this.overlay.destroy();
    this.panel?.destroy();
  }
}

const debuggerInstance = new LayerDebugger();
debuggerInstance.mount();
window.__layerdebug = debuggerInstance;
