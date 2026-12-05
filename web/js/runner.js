/*
 * Audit runner: owns the sandbox iframe, schedules page/viewport/zoom combos
 * and guarantees that every temporary handle (iframe, timers, listeners,
 * pending frames) is released when a run finishes or is cancelled.
 */
(function (root, factory) {
  if (typeof module === 'object' && module.exports) {
    module.exports = factory(require('./engine.js'));
  } else {
    root.ZoomAuditRunner = factory(root.ZoomAuditEngine);
  }
})(typeof self !== 'undefined' ? self : globalThis, function (engine) {
  'use strict';

  const { KIND } = engine;

  function createToken() {
    let cancelled = false;
    return {
      get cancelled() {
        return cancelled;
      },
      cancel() {
        cancelled = true;
      },
    };
  }

  function nextFrame(win, token) {
    return new Promise((resolve, reject) => {
      let settled = false;
      const timer = win.setTimeout(() => {
        cleanup();
        reject(new Error('frame-timeout'));
      }, 4000);
      function onFrame() {
        cleanup();
        resolve();
      }
      function cleanup() {
        if (settled) return;
        settled = true;
        win.clearTimeout(timer);
        win.cancelAnimationFrame(raf);
      }
      const raf = win.requestAnimationFrame(onFrame);
      token._cleanups.push(cleanup);
    });
  }

  function waitForLoad(frame, token) {
    return new Promise((resolve, reject) => {
      let settled = false;
      const timer = frame.ownerDocument.defaultView.setTimeout(() => {
        cleanup();
        reject(new Error('iframe-load-timeout'));
      }, 15000);
      function onLoad() {
        cleanup();
        resolve();
      }
      function cleanup() {
        if (settled) return;
        settled = true;
        frame.ownerDocument.defaultView.clearTimeout(timer);
        frame.removeEventListener('load', onLoad);
      }
      frame.addEventListener('load', onLoad);
      token._cleanups.push(cleanup);
    });
  }

  class AuditRunner {
    constructor(options) {
      this.host = options.host; // element the sandbox iframe is attached to
      this.fetchImpl = options.fetchImpl || fetch.bind(globalThis);
      this.apiBase = options.apiBase || '/api/v1';
      this.frame = null;
      this.activeToken = null;
    }

    // cancel stops the running schedule. dispose additionally tears down the
    // iframe, so no detached-document listeners survive a cancelled audit.
    cancel() {
      if (this.activeToken) this.activeToken.cancel();
    }

    dispose() {
      this.cancel();
      this.teardownFrame();
    }

    teardownFrame() {
      if (!this.frame) return;
      const frame = this.frame;
      this.frame = null;
      frame.src = 'about:blank';
      if (frame.parentElement) frame.parentElement.removeChild(frame);
    }

    ensureFrame() {
      if (this.frame) return this.frame;
      const doc = this.host.ownerDocument;
      const frame = doc.createElement('iframe');
      frame.setAttribute('aria-hidden', 'true');
      frame.dataset.role = 'zoom-audit-sandbox';
      frame.style.position = 'fixed';
      frame.style.left = '-10000px';
      frame.style.top = '0';
      frame.style.border = '0';
      frame.style.background = '#fff';
      this.host.appendChild(frame);
      this.frame = frame;
      return frame;
    }

    async run(spec, handlers) {
      const token = createTokenWithAbort();
      token._cleanups = [];
      this.activeToken = token;
      const onProgress = (handlers && handlers.onProgress) || function () {};
      const combos = buildCombos(spec);
      const results = [];
      try {
        for (const combo of combos) {
          if (token.cancelled) {
            results.push({ combo, canceled: true });
            onProgress({ type: 'canceled', combo });
            continue;
          }
          try {
            const result = await this.runCombo(combo, token, onProgress);
            results.push(result);
          } catch (err) {
            if (token.cancelled || err.name === 'AbortError') {
              results.push({ combo, canceled: true });
              onProgress({ type: 'canceled', combo });
            } else {
              throw err;
            }
          }
        }
        return { canceled: token.cancelled, results };
      } finally {
        token._cleanups.forEach((fn) => {
          try {
            fn();
          } catch (_e) {
            /* cleanup must never throw */
          }
        });
        token._cleanups = [];
        if (this.activeToken === token) this.activeToken = null;
      }
    }

    async runCombo(combo, token, onProgress) {
      const cached = await this.fetchCached(combo, token);
      if (cached && cached.hit) {
        onProgress({ type: 'cache', combo });
        return { combo, cache: true, findings: cached.findings, comboResult: cached.combo };
      }
      const frame = this.ensureFrame();
      frame.style.width = combo.viewport.width + 'px';
      frame.style.height = combo.viewport.height + 'px';
      frame.src = combo.page.path;
      await waitForLoad(frame, token);
      if (token.cancelled) return { combo, canceled: true };

      const win = frame.contentWindow;
      const doc = frame.contentDocument;
      applyZoom(doc, combo.zoom);
      await nextFrame(win, token);
      if (token.cancelled) return { combo, canceled: true };

      const measured = measureDocument(engine, doc, combo, token);
      const comboResult = {
        pageId: combo.page.id,
        pageVersion: combo.page.version,
        viewportId: combo.viewport.id,
        viewport: combo.viewport,
        zoom: combo.zoom,
        engineVersion: engine.ENGINE_VERSION,
        scrollOk: measured.scrollProfile.scrollOk,
        scrollNote: measured.scrollProfile.scrollNote,
        canceled: false,
      };
      const saved = await this.postCombo(comboResult, measured.findings, token);
      onProgress({ type: 'audited', combo, findingCount: saved.length });
      return { combo, cache: false, findings: saved, comboResult };
    }

    async fetchCached(combo, token) {
      const params = new URLSearchParams({
        pageId: combo.page.id,
        pageVersion: combo.page.version,
        viewportId: combo.viewport.id,
        zoom: String(combo.zoom),
        engineVersion: engine.ENGINE_VERSION,
      });
      const res = await this.fetchImpl(this.apiBase + '/audits?' + params, { signal: token.signal });
      if (res.status === 409) return null;
      if (!res.ok) throw new Error('audit lookup failed: ' + res.status);
      const body = await res.json();
      return { hit: true, combo: body.combo, findings: body.findings };
    }

    async postCombo(comboResult, findings, token) {
      const res = await this.fetchImpl(this.apiBase + '/audits', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ combo: comboResult, findings }),
        signal: token.signal,
      });
      if (!res.ok) throw new Error('audit save failed: ' + res.status);
      const body = await res.json();
      return body.findings;
    }
  }

  // A real AbortController backs the token so in-flight fetch requests are
  // aborted too, not just the scheduling loop.
  function createTokenWithAbort() {
    const controller = new AbortController();
    const token = createToken();
    token.signal = controller.signal;
    const originalCancel = token.cancel.bind(token);
    token.cancel = () => {
      originalCancel();
      if (!controller.signal.aborted) controller.abort();
    };
    return token;
  }

  function buildCombos(spec) {
    const combos = [];
    for (const page of spec.pages) {
      for (const viewport of spec.viewports) {
        for (const zoom of spec.zooms) {
          combos.push({ page, viewport, zoom });
        }
      }
    }
    return combos;
  }

  function applyZoom(doc, zoom) {
    // CSS zoom on the root element reproduces browser page zoom inside the
    // same-origin iframe while keeping viewport dimensions fixed.
    doc.documentElement.style.zoom = String(zoom);
  }

  function measureDocument(eng, doc, combo, token) {
    const findings = [];
    const seen = new Set();
    const viewport = { width: combo.viewport.width, height: combo.viewport.height };

    const elements = Array.from(doc.querySelectorAll('body *'));
    for (const el of elements) {
      if (token && token.cancelled) break;
      const ref = eng.elementRef(el);
      const candidates = [
        eng.detectTextClipped(el),
        eng.detectFixedOverflow(el, viewport),
        eng.detectTinyTarget(el),
      ].filter(Boolean);
      for (const issue of candidates) {
        const dedupeKey = issue.kind + '|' + ref.selector;
        if (seen.has(dedupeKey)) continue;
        seen.add(dedupeKey);
        findings.push({
          pageId: combo.page.id,
          pageVersion: combo.page.version,
          viewportId: combo.viewport.id,
          zoom: combo.zoom,
          kind: issue.kind,
          severity: issue.severity,
          element: ref,
          message: issue.message,
          evidence: issue.evidence,
          status: 'open',
        });
      }
    }

    if (!token || !token.cancelled) {
      for (const focusIssue of eng.evaluateFocusOrder(doc, viewport)) {
        const key = focusIssue.kind + '|' + focusIssue.element.selector;
        if (seen.has(key)) continue;
        seen.add(key);
        findings.push(Object.assign({
          pageId: combo.page.id,
          pageVersion: combo.page.version,
          viewportId: combo.viewport.id,
          zoom: combo.zoom,
          status: 'open',
        }, focusIssue));
      }
    }

    return { findings, scrollProfile: eng.documentScrollProfile(doc, viewport) };
  }

  return {
    AuditRunner,
    createToken: createTokenWithAbort,
    buildCombos,
    applyZoom,
    measureDocument,
    KIND,
  };
});
