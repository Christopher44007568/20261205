const COPY_TOKEN = /\{\{copy:([a-zA-Z0-9_.-]+)\}\}/g;

export function renderCopy(html, localeStrings = {}, locale = "") {
  return String(html).replace(COPY_TOKEN, (_match, key) => {
    const value = localeStrings[key];
    if (typeof value !== "string") {
      return `⟦${locale}:${key}⟧`;
    }
    return escapeHTML(value);
  });
}

export function escapeHTML(value) {
  return String(value).replace(/[&<>"']/g, (char) => {
    switch (char) {
      case "&": return "&amp;";
      case "<": return "&lt;";
      case ">": return "&gt;";
      case '"': return "&quot;";
      default: return "&#39;";
    }
  });
}

export function buildFixtureDocument({
  sample,
  localeStrings,
  locale,
  fontScale,
  height = 640,
}) {
  const scale = Number(fontScale) || 1;
  const body = renderCopy(sample.html, localeStrings, locale);
  return `<!doctype html>
<html lang="${escapeHTML(locale)}">
<head>
  <meta charset="utf-8">
  <style>
    html { font-size: ${16 * scale}px; }
    body { overflow-x: hidden; min-height: ${Math.max(1, height - 20)}px; }
    ${sample.style}
  </style>
</head>
<body data-locale="${escapeHTML(locale)}" data-font-scale="${scale}">
  ${body}
</body>
</html>`;
}

export function createMeasurementFrame({ width, height = 640, title = "" }) {
  const frame = document.createElement("iframe");
  frame.title = title || "隔离测量画布";
  frame.width = String(width);
  frame.height = String(height);
  frame.style.width = `${width}px`;
  frame.style.height = `${height}px`;
  frame.style.border = "0";
  frame.style.position = "fixed";
  frame.style.left = "-20000px";
  frame.style.top = "0";
  frame.style.opacity = "0";
  frame.setAttribute("aria-hidden", "true");
  return frame;
}

export function nextPaint(frame) {
  return new Promise((resolve) => {
    const win = frame.contentWindow;
    const done = () => requestAnimationFrame(() => requestAnimationFrame(resolve));
    if (!win) {
      resolve();
      return;
    }
    const fontsReady = win.document.fonts?.ready;
    if (fontsReady && typeof fontsReady.then === "function") {
      fontsReady.then(done, done);
    } else {
      done();
    }
  });
}
