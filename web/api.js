/* 本地 Go API 客户端：每次调用携带请求身份（请求 id、归属 id、
 * 执行 id），服务端延迟响应后原样回显，客户端据此校验身份。 */
(function (global) {
  "use strict";

  function uuid() {
    if (global.crypto && crypto.randomUUID) return crypto.randomUUID();
    return "id-" + Date.now().toString(16) + "-" + Math.random().toString(16).slice(2);
  }

  function createClient({ ownerId, baseUrl = "" }) {
    let executionId = uuid(); // 每一轮同步执行使用独立身份

    async function call(method, path, body) {
      const requestId = uuid();
      const headers = {
        "X-Request-Id": requestId,
        "X-Owner-Id": ownerId,
        "X-Execution-Id": executionId,
      };
      if (body !== undefined) headers["Content-Type"] = "application/json";
      const res = await fetch(baseUrl + path, {
        method,
        headers,
        body: body === undefined ? undefined : JSON.stringify(body),
      });
      // 保留原请求身份：响应必须回显同一个 request id。
      if (res.headers.get("X-Request-Id") !== requestId) {
        throw new Error("identity mismatch: response does not belong to this request");
      }
      const payload = await res.json();
      if (!res.ok) {
        throw new Error(payload.data && payload.data.error ? payload.data.error : res.statusText);
      }
      return payload.data;
    }

    return {
      // 新一轮执行：建立独立身份，后续请求都挂在新执行 id 下。
      beginExecution() {
        executionId = uuid();
        return executionId;
      },
      currentExecutionId: () => executionId,
      getTheme: () => call("GET", "/api/theme"),
      putTheme: (theme) => call("PUT", "/api/theme", theme),
      getDraft: () => call("GET", "/api/draft"),
      putDraft: (theme) => call("PUT", "/api/draft", { theme }),
      deleteDraft: () => call("DELETE", "/api/draft"),
    };
  }

  const api = { createClient, uuid };
  if (typeof module !== "undefined" && module.exports) {
    module.exports = api;
  } else {
    global.HCApi = api;
  }
})(typeof window !== "undefined" ? window : globalThis);
