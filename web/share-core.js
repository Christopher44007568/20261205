// 前端分享核心逻辑，保持纯函数，便于 Node 直接测试。

// 与后端 ComposePlainText 相同的分段规则：
// 复制摘要和下载纯文本都走这一个函数，结果必然一致。
export function composePlainText({ title, summary, link }) {
  let text = `标题：${title}\n\n摘要：${summary}`;
  if (link) {
    text += `\n\n链接：${link}`;
  }
  return text;
}

// 只有同时存在 navigator.share 与 navigator.canShare 才视为支持。
export function isWebShareSupported(nav = typeof navigator === "undefined" ? {} : navigator) {
  return typeof nav.share === "function" && typeof nav.canShare === "function";
}

// 用户主动取消系统分享时浏览器抛 AbortError（旧版 Safari 用 AbortError 名称）。
export function isShareAbortError(error) {
  if (!error) return false;
  return error.name === "AbortError" || error.code === 20;
}

// 幂等键基于卡片与草稿内容生成，重复点击得到同一个键，
// 后端据此复用任务，不会创建第二个分享任务。
export async function makeIdempotencyKey(cardId, draft) {
  const raw = JSON.stringify({
	cardId,
	title: draft.title,
	summary: draft.summary,
	link: draft.link ?? "",
  });
  if (globalThis.crypto?.subtle) {
    const bytes = new TextEncoder().encode(raw);
    const digest = await globalThis.crypto.subtle.digest("SHA-256", bytes);
    return Array.from(new Uint8Array(digest))
      .map((b) => b.toString(16).padStart(2, "0"))
      .join("")
      .slice(0, 32);
  }
  // 降级环境（非安全上下文）使用稳定字符串哈希。
  let hash = 0;
  for (const ch of raw) {
    hash = (hash * 31 + ch.charCodeAt(0)) | 0;
  }
    return `f${Math.abs(hash).toString(16)}`;
}

// 触发浏览器下载，文件内容与复制的纯文本完全相同。
export function downloadPlainText(filename, text) {
  const blob = new Blob([text], { type: "text/plain;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = filename;
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  URL.revokeObjectURL(url);
}
