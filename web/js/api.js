// 访问 Go 接口桩的客户端。所有错误都被归一化，
// 但保留响应中的 metadata（mode、requestId、serverTime 等）。

const DEFAULT_TIMEOUT_MS = 4000;

export class ApiError extends Error {
  constructor(code, message, metadata = null, cause = null) {
    super(message);
    this.name = 'ApiError';
    this.code = code;
    this.metadata = metadata;
    this.cause = cause;
  }
}

export function createApiClient(baseUrl = '', timeoutMs = DEFAULT_TIMEOUT_MS) {
  async function request(path, options = {}) {
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), timeoutMs);
    const requestId = `web-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
    try {
      const response = await fetch(`${baseUrl}${path}`, {
        ...options,
        headers: {
          'Content-Type': 'application/json',
          'X-Request-ID': requestId,
          ...(options.headers || {}),
        },
        signal: controller.signal,
      });
      const payload = await response.json().catch(() => null);
      if (!response.ok || !payload || payload.ok === false) {
        const errorCode = payload?.error?.code || `HTTP_${response.status}`;
        const message = payload?.error?.message || `请求失败：${response.status}`;
        throw new ApiError(errorCode, message, payload?.metadata || null);
      }
      return payload;
    } catch (error) {
      if (error instanceof ApiError) throw error;
      if (error.name === 'AbortError') {
        throw new ApiError('CLIENT_TIMEOUT', '客户端等待超时', null, error);
      }
      // fetch 网络层失败（断网、DNS、连接拒绝等）
      throw new ApiError('NETWORK_OFFLINE', '网络不可用或接口离线', null, error);
    } finally {
      clearTimeout(timer);
    }
  }

  return {
    getMode() {
      return request('/api/stub/mode');
    },
    setMode(mode) {
      return request('/api/stub/mode', {
        method: 'PUT',
        body: JSON.stringify({ mode }),
      });
    },
    getSession() {
      return request('/api/session');
    },
    saveSession(session) {
      return request('/api/session', {
        method: 'PUT',
        body: JSON.stringify(session),
      });
    },
    health() {
      return request('/api/health');
    },
  };
}
