// FontFlickerDetector orchestrates fallback -> final font measurement.
//
// Design rules enforced here:
//  - missing font / timeout / missing glyph map to distinct diagnostics,
//  - strategy switches only recompute unconfirmed triples,
//  - repeat detection of the same resource reuses one timer key,
//  - incremental updates touch only regions returned by affectedRegions().

import {
  DIAGNOSTIC,
  STRATEGIES,
  affectedRegions,
  classifyLoad,
  diffLayout,
  diffReadability,
  mergeMeasurement,
  pendingWork,
  summarizeRollup,
  uniqueRunKey,
} from './diagnostics.js';
import { MetricsCollector } from './metrics.js';
import { StepRunner, StepTimeoutError } from './step-runner.js';

export class FontFlickerDetector {
  constructor({ api, doc = document, fontFaceCtor = FontFace, setTimeoutFn = setTimeout } = {}) {
    if (!api) throw new Error('api client is required');
    this.api = api;
    this.doc = doc;
    this.fontFaceCtor = fontFaceCtor;
    this.setTimeoutFn = setTimeoutFn;
    this.metrics = new MetricsCollector({ doc });
    this.measurements = [];
    this.activeTimers = new Map();
    this.runIndex = 0;
  }

  detect(resource, {
    strategy = 'swap',
    regions = [],
    timeoutMs = 4000,
    dirtyRects = null,
    runId = null,
  } = {}) {
    if (!STRATEGIES.includes(strategy)) {
      return Promise.reject(new Error(`unsupported font strategy: ${strategy}`));
    }
    const timerKey = uniqueRunKey(resource.id, strategy);
    if (this.activeTimers.has(timerKey)) {
      // Repeated detection of the same resource must not stack another timer.
      return this.activeTimers.get(timerKey);
    }

    const currentRunId = runId || `run-${Date.now()}-${this.runIndex += 1}`;
    const runner = new StepRunner({
      runId: currentRunId,
      resourceId: resource.id,
      sink: (record) => this.api.postStep(record),
    });

    const job = this.#runDetection({
      resource, strategy, regions, timeoutMs, dirtyRects, runner, currentRunId,
    }).finally(() => this.activeTimers.delete(timerKey));
    this.activeTimers.set(timerKey, job);
    return job;
  }

  async #runDetection({ resource, strategy, regions, timeoutMs, dirtyRects, runner, currentRunId }) {
    const geometryRegions = regions.map((region) => ({
      id: region.id,
      box: region.box || this.metrics.regionBox(region.element),
    }));
    // When a dirty-area filter is supplied it is an explicit user intent:
    // only intersecting, unconfirmed regions are recomputed. Without a filter,
    // every region participates and newly added regions are measured at once.
    const regionIds = dirtyRects
      ? affectedRegions(geometryRegions, dirtyRects)
      : geometryRegions.map((region) => region.id);
    const loadResult = await this.#loadWithDiagnostic(runner, resource, timeoutMs);
    const allowed = new Set(regionIds);
    const targets = regions.filter((region) => {
      if (!allowed.has(region.id)) return false;
      const key = `${resource.id}|${strategy}|${region.id}`;
      const stored = this.measurements.find((m) => m.id === key);
      if (!stored) return true;
      return !stored.confirmed;
    });

    for (const region of targets) {
      await this.#measureRegion({
        resource, strategy, region, loadResult, runner, currentRunId,
      });
    }
    return { runId: currentRunId, regionIds: targets.map((region) => region.id), loadResult };
  }

  async #loadWithDiagnostic(runner, resource, timeoutMs) {
    try {
      const fontFace = await runner.run('load-font', async () => {
        const face = new this.fontFaceCtor(resource.family, `url(${resource.url})`);
        const timer = new Promise((_, reject) => {
          this.setTimeoutFn(() => {
            const err = new Error(`font load exceeded ${timeoutMs}ms`);
            err.name = 'TimeoutError';
            reject(err);
          }, timeoutMs);
        });
        await Promise.race([face.load(), timer]);
        this.doc.fonts.add(face);
        return face;
      }, { timeoutMs: timeoutMs + 250, retries: 0 });
      return { loaded: true, fontFace: fontFace.output, diagnostic: DIAGNOSTIC.OK };
    } catch (error) {
      const timedOut = error instanceof StepTimeoutError || error.name === 'TimeoutError';
      return {
        loaded: false,
        timedOut,
        errorName: error.name,
        diagnostic: classifyLoad({ loaded: false, errorName: error.name, timedOut }),
      };
    }
  }

  async #measureRegion({ resource, strategy, region, loadResult, runner, currentRunId }) {
    const element = region.element;
    const text = region.text || element.textContent.trim();
    const fallbackFontCss = this.#fontCss(region.fallbackFamily || 'serif', region);

    // Re-arm the fallback state before measuring so a strategy switch starts
    // from the same fallback -> final baseline every time.
    element.style.fontFamily = region.fallbackFamily || 'serif';

    const fallback = this.metrics.snapshot(element, {
      fontUsed: region.fallbackFamily || 'serif',
      fontCss: fallbackFontCss,
      text,
    });

    let diagnostic = loadResult.diagnostic;
    let finalSnapshot = null;
    let layout = emptyLayout();
    let readability = diffReadability({
      sampledRunes: [...text],
      missingRunes: [],
      inkBefore: fallback.inkRatio,
      inkAfter: fallback.inkRatio,
    });

    if (loadResult.loaded) {
      const finalFontCss = this.#fontCss(resource.family, region);
      await runner.run(`apply-${region.id}`, async () => {
        element.style.fontFamily = `'${resource.family}', ${region.fallbackFamily || 'serif'}`;
        await this.doc.fonts.ready;
      });
      finalSnapshot = this.metrics.snapshot(element, {
        fontUsed: resource.family,
        fontCss: finalFontCss,
        text,
      });
      layout = diffLayout(fallback.box, finalSnapshot.box, fallback.glyphWidths, finalSnapshot.glyphWidths);

      const missing = await runner.run(`coverage-${region.id}`, async () =>
        this.metrics.missingRunes(text, finalFontCss));
      readability = diffReadability({
        sampledRunes: [...text],
        missingRunes: missing.output || [],
        inkBefore: fallback.inkRatio,
        inkAfter: finalSnapshot.inkRatio,
      });
      if (diagnostic === DIAGNOSTIC.OK && readability.missingChars > 0) {
        diagnostic = DIAGNOSTIC.MISSING_GLYPH;
      }
    }

    const measurement = {
      id: `${resource.id}-${strategy}-${region.id}`,
      resourceId: resource.id,
      strategy,
      regionId: region.id,
      diagnostic,
      confirmed: false,
      fallback,
      final: finalSnapshot,
      layout,
      readability,
      runId: currentRunId,
      updatedAt: new Date().toISOString(),
    };
    this.measurements = mergeMeasurement(this.measurements, measurement);
    await this.api.putMeasurement(measurement);
    return measurement;
  }

  #fontCss(family, region) {
    const size = region.fontSize || 16;
    const weight = region.fontWeight || 400;
    return `${weight} ${size}px '${family}', serif`;
  }

  confirm(id) {
    this.measurements = this.measurements.map((m) =>
      (m.id === id ? { ...m, confirmed: true } : m));
    return this.api.confirm(id);
  }

  // hydrate loads server-persisted measurements so confirmed/unconfirmed
  // state survives page reloads and drives incremental recomputation.
  hydrate(measurements) {
    this.measurements = Array.isArray(measurements) ? measurements.slice() : [];
    return this.measurements.length;
  }

  // pendingTargets reports which resource/strategy/region triples still need
  // work under the current filter, applying the unconfirmed-only rule.
  pendingTargets({ strategy = '', regionIds = null } = {}) {
    return pendingWork(this.measurements, { strategy, regionIds });
  }

  getRollup() {
    return summarizeRollup(this.measurements);
  }
}

function emptyLayout() {
  return { deltaX: 0, deltaY: 0, deltaWidth: 0, deltaHeight: 0, maxShift: 0, shiftedGlyphs: 0 };
}
