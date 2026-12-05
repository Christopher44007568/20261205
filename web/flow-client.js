// flow-client.js — 与 Go「Grid 区域流程」请求代理通信的薄客户端。
// 所有失败都解析为结构化 FlowRequestError，保留服务端元数据，
// 绝不把失败伪装成成功数据。

import { FLOW_ID, SCHEMA } from "./layout-core.js";

export class FlowRequestError extends Error {
  constructor({ status, code, message, meta, details, envelope }) {
    super(message || `Grid 区域流程请求失败（HTTP ${status}）`);
    this.name = "FlowRequestError";
    this.status = status;
    this.code = code || "GRID_FLOW_UNKNOWN";
    this.meta = meta || null;
    this.details = details || null;
    this.envelope = envelope || null;
    this.retryable = Boolean(details?.retryable ?? envelope?.error?.retryable);
  }

  metadataLines() {
    const meta = this.meta || {};
    const lines = [];
    if (this.code) lines.push(`错误码：${this.code}`);
    if (meta.requestId) lines.push(`请求 ID：${meta.requestId}`);
    lines.push(`流程：${meta.flowId || FLOW_ID}`);
    if (meta.round) lines.push(`轮次：${meta.round}`);
    if (meta.mode) lines.push(`故障模式：${meta.mode}`);
    if (meta.generatedAt) lines.push(`服务端时间：${meta.generatedAt}`);
    lines.push(`HTTP 状态：${this.status}`);
    lines.push(`可重试：${this.retryable ? "是" : "否"}`);
    return lines;
  }
}

async function parseEnvelope(response) {
  let envelope = null;
  const text = await response.text();
  try {
    envelope = text ? JSON.parse(text) : null;
  } catch {
    envelope = null;
  }
  return { envelope, text };
}

async function requestJSON(path, options = {}) {
  let response;
  try {
    response = await fetch(path, {
      headers: { Accept: "application/json", ...(options.headers || {}) },
      ...options,
    });
  } catch (networkError) {
    throw new FlowRequestError({
      status: 0,
      code: "GRID_FLOW_NETWORK_ERROR",
      message: `无法连接 Go 代理（${networkError && networkError.message ? networkError.message : "网络错误"}）。请确认服务已启动。`,
      meta: { flowId: FLOW_ID, generatedAt: new Date().toISOString() },
      details: { retryable: true, cause: String(networkError) },
    });
  }

  const { envelope } = await parseEnvelope(response);
  if (!response.ok || !envelope || envelope.status === "error") {
    const errorBody = envelope?.error || {};
    throw new FlowRequestError({
      status: response.status,
      code: errorBody.code || `GRID_FLOW_HTTP_${response.status}`,
      message: errorBody.message || `Go 代理返回失败响应（HTTP ${response.status}）`,
      meta: envelope?.meta || null,
      details: errorBody.details || null,
      envelope,
    });
  }
  return envelope;
}

export class GridFlowClient {
  constructor(base = "") {
    this.base = base;
  }

  roundPath(round, { fail, delayMs } = {}) {
    const params = new URLSearchParams();
    params.set("round", String(round));
    if (fail) params.set("fail", fail);
    if (delayMs) params.set("delay_ms", String(delayMs));
    return `${this.base}/api/grid-flow/round?${params.toString()}`;
  }

  fetchRound(round, options = {}) {
    return requestJSON(this.roundPath(round, options));
  }

  fetchState() {
    return requestJSON(`${this.base}/api/grid-flow/state`);
  }

  setFailureMode(mode) {
    return requestJSON(`${this.base}/api/grid-flow/failure`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ mode }),
    });
  }

  health() {
    return requestJSON(`${this.base}/api/grid-flow/health`);
  }
}

export { SCHEMA };
