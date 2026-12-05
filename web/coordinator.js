(function attachStickyCoordinator(global) {
  "use strict";

  const DEFAULT_POLICY = {
    budgetRatio: 0.46,
    minBudget: 104,
    maxBudget: 340,
    contentGap: 12
  };

  function number(value, fallback) {
    return Number.isFinite(Number(value)) ? Number(value) : fallback;
  }

  function clamp(value, min, max) {
    return Math.max(min, Math.min(max, value));
  }

  function canonical(value) {
    if (Array.isArray(value)) return `[${value.map(canonical).join(",")}]`;
    if (value && typeof value === "object") {
      return `{${Object.keys(value).sort().map((key) => `${JSON.stringify(key)}:${canonical(value[key])}`).join(",")}}`;
    }
    return JSON.stringify(value);
  }

  function makeLayer(input, index) {
    const fallback = input.fallback || "collapse";
    return {
      id: String(input.id || `layer-${index}`),
      priority: number(input.priority, 0),
      baseHeight: Math.max(0, number(input.baseHeight, 0)),
      replacementHeight: Math.max(0, number(input.replacementHeight, number(input.baseHeight, 0))),
      compactHeight: Math.max(0, number(input.compactHeight, number(input.baseHeight, 0))),
      minWidth: Math.max(0, number(input.minWidth, 0)),
      fallback: ["never", "replace", "compact", "collapse"].includes(fallback) ? fallback : "collapse",
      visible: input.visible !== false
    };
  }

  function reduceForWidth(layers, width) {
    return layers.map((layer) => {
      const next = { ...layer };
      next.mode = next.visible ? "expanded" : "hidden";
      if (width < next.minWidth && next.visible) {
        if (next.fallback === "collapse") {
          next.visible = false;
          next.mode = "collapsed";
          next.height = 0;
          next.collapsedBy = "width";
        } else if (next.fallback === "replace") {
          next.height = next.replacementHeight;
          next.mode = "replaced";
        } else if (next.fallback === "compact") {
          next.height = next.compactHeight;
          next.mode = "compact";
        }
      }
      if (!next.visible) next.height = 0;
      else if (!Number.isFinite(next.height)) next.height = next.baseHeight;
      return next;
    });
  }

  function totalHeight(layers) {
    return layers.reduce((sum, layer) => sum + (layer.visible === false ? 0 : layer.height), 0);
  }

  function buildStickyPlan(input, policyInput) {
    const policy = { ...DEFAULT_POLICY, ...(policyInput || {}) };
    const viewport = input.viewport || {};
    const width = Math.max(0, number(input.width, number(viewport.width, 0)));
    const height = Math.max(0, number(input.height, number(viewport.height, 0)));
    const budget = Math.round(clamp(
      height * policy.budgetRatio,
      policy.minBudget,
      policy.maxBudget
    ));
    const boundary = Boolean(input.boundary);
    const source = String(input.source || "anonymous");
    let layers = (input.layers || []).map(makeLayer);

    // Reset raw expanded geometry first. Every calculation starts from source
    // truth so a previous narrow viewport can never permanently replace a layer.
    layers = layers.map((layer) => ({
      ...layer,
      mode: layer.visible ? "expanded" : "hidden",
      height: layer.visible ? layer.baseHeight : 0
    }));
    layers = reduceForWidth(layers, width);
    let used = totalHeight(layers);

    if (!boundary) {
      const candidates = layers
        .filter((layer) => layer.fallback !== "never" && layer.visible)
        .sort((a, b) => a.priority - b.priority || b.id.localeCompare(a.id));

      for (const candidate of candidates) {
        if (used <= budget) break;
        const layer = layers.find((item) => item.id === candidate.id);
        if (layer.fallback === "collapse") {
          layer.visible = false;
          layer.height = 0;
          layer.mode = "collapsed";
          layer.collapsedBy = "height";
        } else if (layer.fallback === "replace") {
          layer.height = layer.replacementHeight;
          layer.mode = "replaced";
        } else if (layer.fallback === "compact") {
          layer.height = layer.compactHeight;
          layer.mode = "compact";
        }
        used = totalHeight(layers);
      }
    } else {
      // At a scroll edge, vertical pressure is released. Width constraints
      // still apply because two full toolbars cannot fit in a narrow viewport.
      layers = layers.map((layer) => ({
        ...layer,
        visible: layer.collapsedBy !== "width",
        height: layer.mode === "replaced"
          ? layer.replacementHeight
          : layer.mode === "compact"
            ? layer.compactHeight
            : layer.baseHeight,
        mode: layer.collapsedBy === "width"
          ? "collapsed"
          : layer.mode === "collapsed" || layer.mode === "hidden"
            ? "expanded"
            : layer.mode
      }));
      layers = layers.map((layer) => {
        if (!layer.visible) return { ...layer, height: 0 };
        return layer;
      });
      used = totalHeight(layers);
    }

    let top = 0;
    const ordered = [];
    for (const layer of layers) {
      if (layer.visible) {
        ordered.push({
          id: layer.id,
          priority: layer.priority,
          fallback: layer.fallback,
          mode: layer.mode,
          height: layer.height,
          top
        });
        top += layer.height;
      } else {
        ordered.push({
          id: layer.id,
          priority: layer.priority,
          fallback: layer.fallback,
          mode: "collapsed",
          height: 0,
          top
        });
      }
    }

    return {
      source,
      width,
      height,
      budget,
      stackHeight: top,
      contentOffset: top + policy.contentGap,
      boundary,
      boundaryRestored: boundary,
      pressure: used > budget,
      layers: ordered,
      fingerprint: canonical({
        source,
        width,
        height,
        boundary: boundary ? 1 : 0,
        layers: input.layers || []
      })
    };
  }

  class CollisionCoordinator {
    constructor(options) {
      this.policy = { ...DEFAULT_POLICY, ...(options || {}) };
      this.results = new Map();
      this.history = [];
      this.sequence = 0;
    }

    resolve(input) {
      const source = String((input && input.source) || "anonymous");
      const plan = buildStickyPlan({ ...input, source }, this.policy);
      const existing = this.results.get(source);

      if (existing && existing.fingerprint === plan.fingerprint) {
        existing.dedupeHits += 1;
        existing.lastHitAt = ++this.sequence;
        return existing;
      }

      plan.dedupeHits = 0;
      plan.lastHitAt = ++this.sequence;
      plan.createdAt = this.sequence;
      this.results.set(source, plan);
      this.history.unshift({
        source,
        sequence: plan.createdAt,
        stackHeight: plan.stackHeight,
        collapsed: plan.layers.filter((layer) => layer.mode === "collapsed").length,
        boundary: plan.boundary
      });
      this.history = this.history.slice(0, 24);
      return plan;
    }

    resultFor(source) {
      return this.results.get(String(source)) || null;
    }

    reset() {
      this.results.clear();
      this.history = [];
      this.sequence = 0;
    }

    snapshot() {
      return {
        sequence: this.sequence,
        sources: [...this.results.values()].map((plan) => ({
          source: plan.source,
          stackHeight: plan.stackHeight,
          budget: plan.budget,
          boundary: plan.boundary,
          dedupeHits: plan.dedupeHits
        })),
        history: [...this.history]
      };
    }
  }

  const api = {
    DEFAULT_POLICY,
    CollisionCoordinator,
    buildStickyPlan,
    canonical,
    clamp
  };

  global.StickyCoordinator = api;
  if (typeof module !== "undefined" && module.exports) module.exports = api;
})(typeof globalThis !== "undefined" ? globalThis : window);
