import { GenerationGate, deepFreeze } from "./layout-core.js";

export class CardRecordRepository {
  constructor({ fetchImpl = globalThis.fetch?.bind(globalThis), baseURL = "" } = {}) {
    this.fetchImpl = fetchImpl;
    this.baseURL = baseURL;
    this.cache = new Map();
    this.gate = new GenerationGate();
    this.activeTarget = null;
  }

  getCached(target) {
    return this.cache.get(target)?.response ?? null;
  }

  isCurrent(token) {
    return this.gate.isCurrent(token);
  }

  async load(target, options = {}) {
    const { density = "comfortable", containerWidth = 0, delayMS = 0, force = false, signal } = options;
    const token = this.gate.next();
    this.activeTarget = target;

    if (!force) {
      const cached = this.cache.get(target);
      if (cached?.locked) {
        return { response: cached.response, token, cached: true, current: this.gate.isCurrent(token) };
      }
    }

    const params = new URLSearchParams({ target });
    if (density) params.set("density", density);
    if (containerWidth > 0) params.set("containerWidth", String(Math.round(containerWidth)));
    if (delayMS > 0) params.set("delay_ms", String(delayMS));

    const response = await this.fetchImpl(`${this.baseURL}/api/container-cards?${params.toString()}`, { signal });
    if (!response.ok) throw new Error(`卡片请求失败：${response.status}`);
    const data = await response.json();
    deepFreeze(data);

    this.cache.set(target, {
      response: data,
      locked: true,
      revision: data.recordLock?.revision ?? 1,
      loadedAt: Date.now(),
    });

    return {
      response: data,
      token,
      cached: false,
      current: this.gate.isCurrent(token) && this.activeTarget === target,
      stale: this.gate.stale(token),
    };
  }

  async refresh(target) {
    const response = await this.fetchImpl("/api/container-cards/refresh", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ target }),
    });
    if (!response.ok) throw new Error(`刷新目标失败：${response.status}`);
    return response.json();
  }
}
