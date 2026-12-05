const fontLoads = new Map();
let fontsPromise = null;

function cssFormat(format) {
  if (format === 'otf') return 'opentype';
  if (format === 'ttf') return 'truetype';
  if (format === 'ttc') return 'collection';
  return format || 'truetype';
}

export function loadLocalFontFaces(fonts) {
  if (fontsPromise) return fontsPromise;
  fontsPromise = Promise.all(fonts.map(async (font) => {
    const family = `ffc-${font.id}`;
    const url = `/api/v1/fonts/${encodeURIComponent(font.id)}/file`;
    try {
      const face = new FontFace(family, `url("${url}") format("${cssFormat(font.format)}")`, {
        display: 'swap',
      });
      await face.load();
      document.fonts.add(face);
      fontLoads.set(font.id, { ok: true, family });
      if (typeof window !== 'undefined') window.__FONT_LOADS__ = Object.fromEntries(fontLoads);
      return { id: font.id, ok: true };
    } catch (error) {
      fontLoads.set(font.id, { ok: false, error: String(error?.message || error) });
      if (typeof window !== 'undefined') window.__FONT_LOADS__ = Object.fromEntries(fontLoads);
      return { id: font.id, ok: false, error: String(error?.message || error) };
    }
  }));
  fontsPromise.finally(() => {
    if (typeof window !== 'undefined') window.__FONT_LOADS__ = Object.fromEntries(fontLoads);
  });
  return fontsPromise;
}

export function fontStack(chainIds) {
  const custom = (chainIds ?? []).map((id) => `"ffc-${id}"`);
  return [...custom, '"Noto Sans SC"', '"Noto Sans CJK SC"', '"DejaVu Sans"', 'system-ui', 'sans-serif'].join(', ');
}

export function nextAnimationFrame() {
  return new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
}

export async function measureElement(element) {
  if (!element) return null;
  try {
    await document.fonts.ready;
    await nextAnimationFrame();
    const rect = element.getBoundingClientRect();
    const style = getComputedStyle(element);
    const range = document.createRange();
    range.selectNodeContents(element);
    const lineRects = range.getClientRects();
    const fontSize = parseFloat(style.fontSize) || 18;
    const lineHeightPx = parseFloat(style.lineHeight) || fontSize * 1.5;
    const verticalChrome =
      parseFloat(style.paddingTop) + parseFloat(style.paddingBottom) +
      parseFloat(style.borderTopWidth) + parseFloat(style.borderBottomWidth);
    const contentHeight = Math.max(0, rect.height - verticalChrome);
    const lineCount = Math.max(1, Math.round(contentHeight / lineHeightPx));
    return {
      widthPx: Math.round(rect.width * 10) / 10,
      heightPx: Math.round(rect.height * 10) / 10,
      lineCount,
      rangeLineCount: lineRects.length,
      fontSizePx: fontSize,
      lineHeight: style.lineHeight,
    };
  } catch (error) {
    return { error: String(error?.message || error) };
  }
}

export async function measureLayoutSamples(card) {
  if (!card) return;
  await fontsPromise?.catch(() => null);
  for (const kind of ['baseline', 'current']) {
    const sample = card.querySelector(`[data-measure="${kind}"]`);
    const output = card.querySelector(`[data-dom-metric="${kind}"]`);
    if (!sample || !output) continue;
    const metric = await measureElement(sample);
    if (!metric) continue;
    if (metric.error) {
      output.textContent = `DOM 测量失败：${metric.error}`;
      output.className = 'dom-metric dom-error';
      continue;
    }
    output.className = 'dom-metric';
    output.textContent = `浏览器 DOM 实测：${metric.widthPx}×${metric.heightPx} px · ${metric.lineCount} 行 · 字号 ${metric.fontSizePx}px`;
  }
}
