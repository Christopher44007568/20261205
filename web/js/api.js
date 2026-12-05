export class ApiError extends Error {
  constructor(message, options = {}) {
    super(message);
    this.name = "ApiError";
    this.code = options.code || "request_failed";
    this.status = options.status || 0;
    this.retryable = Boolean(options.retryable);
    this.candidate = options.candidate || null;
    this.requestId = options.requestId || "";
    this.payload = options.payload || null;
  }
}

async function request(path, options = {}) {
  const controller = new AbortController();
  const timeout = window.setTimeout(() => controller.abort("timeout"), 12000);
  const externalSignal = options.signal;
  const forwardAbort = () => controller.abort(externalSignal.reason || "aborted");
  if (externalSignal) {
    if (externalSignal.aborted) {
      forwardAbort();
    } else {
      externalSignal.addEventListener("abort", forwardAbort, { once: true });
    }
  }
  try {
    const response = await fetch(path, {
      method: options.method || "GET",
      headers: {
        Accept: "application/json",
        ...(options.body ? { "Content-Type": "application/json" } : {}),
      },
      body: options.body ? JSON.stringify(options.body) : undefined,
      signal: controller.signal,
      cache: "no-store",
    });
    let envelope;
    try {
      envelope = await response.json();
    } catch {
      throw new ApiError("服务返回了无法解析的响应", {
        code: "invalid_response",
        status: response.status,
        retryable: response.status >= 500,
      });
    }
    if (!envelope.ok) {
      const apiError = envelope.error || {};
      throw new ApiError(apiError.message || "请求失败", {
        code: apiError.code,
        status: response.status,
        retryable: apiError.retryable,
        candidate: apiError.candidate,
        requestId: apiError.requestId,
        payload: envelope,
      });
    }
    return envelope.data;
  } catch (error) {
    if (error instanceof ApiError) {
      throw error;
    }
    if (error?.name === "AbortError" || controller.signal.aborted) {
      if (externalSignal?.aborted) {
        throw error;
      }
      throw new ApiError("本地服务响应超时，可在本地重试", {
        code: "local_timeout",
        retryable: true,
      });
    }
    throw new ApiError("无法连接本地 Go 服务，可在启动服务后重试", {
      code: "network_error",
      retryable: true,
      payload: { cause: String(error) },
    });
  } finally {
    window.clearTimeout(timeout);
    externalSignal?.removeEventListener("abort", forwardAbort);
  }
}

export function getBootstrap(options = {}) {
  return request("/api/bootstrap", options);
}

export function search(payload, options = {}) {
  return request("/api/search", { ...options, method: "POST", body: payload });
}

export function triggerStubError(payload, options = {}) {
  return search({ ...payload, simulateError: true }, options);
}

export function runMerge(recordId, locale, kind, options = {}) {
  return request("/api/merge", {
    ...options,
    method: "POST",
    body: { recordId, locale, kind },
  });
}

export function getRecords(locale, options = {}) {
  return request(`/api/records?locale=${encodeURIComponent(locale)}`, options);
}
