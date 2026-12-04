/* 颜色计算：解析、透明叠加合成、相对亮度与对比度。
 * 透明叠加一律按“最终颜色”计算：先把半透明前景合成到
 * 实际背景上，再用合成后的不透明色做对比度校验。 */
(function (global) {
  "use strict";

  function clamp01(v) {
    return Math.min(1, Math.max(0, v));
  }

  // parseColor 支持 #rgb/#rrggbb/#rrggbbaa 与 rgb()/rgba()。
  // 返回 {r,g,b,a}，分量 0-255，a 为 0-1；非法输入返回 null。
  function parseColor(input) {
    if (typeof input !== "string") return null;
    const s = input.trim().toLowerCase();
    let m = /^#([0-9a-f]{3}|[0-9a-f]{6}|[0-9a-f]{8})$/.exec(s);
    if (m) {
      let hex = m[1];
      if (hex.length === 3) {
        hex = hex.split("").map((c) => c + c).join("") + "ff";
      } else if (hex.length === 6) {
        hex += "ff";
      }
      return {
        r: parseInt(hex.slice(0, 2), 16),
        g: parseInt(hex.slice(2, 4), 16),
        b: parseInt(hex.slice(4, 6), 16),
        a: parseInt(hex.slice(6, 8), 16) / 255,
      };
    }
    m = /^rgba?\(\s*(\d{1,3})\s*,\s*(\d{1,3})\s*,\s*(\d{1,3})\s*(?:,\s*([\d.]+)\s*)?\)$/.exec(s);
    if (m) {
      const r = +m[1], g = +m[2], b = +m[3];
      if (r > 255 || g > 255 || b > 255) return null;
      const a = m[4] === undefined ? 1 : clamp01(+m[4]);
      return { r, g, b, a };
    }
    return null;
  }

  // composite 把半透明 fg 叠加到 bg 上，返回合成后的不透明色。
  // 多层叠加时按顺序自底向上依次合成。
  function composite(fg, bg) {
    const a = clamp01(fg.a);
    const outA = a + bg.a * (1 - a);
    if (outA === 0) return { r: 0, g: 0, b: 0, a: 0 };
    const mix = (fc, bc) => Math.round((fc * a + bc * bg.a * (1 - a)) / outA);
    return { r: mix(fg.r, bg.r), g: mix(fg.g, bg.g), b: mix(fg.b, bg.b), a: outA };
  }

  // flatten 把一串层（自底向上）合成一个最终不透明色，
  // 底层透明时以页面底色（默认黑）兜底。
  function flatten(layers, pageBase) {
    let acc = pageBase || { r: 0, g: 0, b: 0, a: 1 };
    for (const layer of layers) {
      acc = composite(layer, acc);
    }
    return acc;
  }

  function channelLuminance(c) {
    const v = c / 255;
    return v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
  }

  // relativeLuminance 遵循 WCAG 2.x 定义。
  function relativeLuminance(color) {
    return (
      0.2126 * channelLuminance(color.r) +
      0.7152 * channelLuminance(color.g) +
      0.0722 * channelLuminance(color.b)
    );
  }

  // contrastRatio 接受透明色：先各自合成到底色上再算比值。
  function contrastRatio(fgColor, bgColor, pageBase) {
    const fg = fgColor.a >= 1 ? fgColor : composite(fgColor, flatten([bgColor], pageBase));
    const bg = flatten([bgColor], pageBase);
    const l1 = relativeLuminance(fg);
    const l2 = relativeLuminance(bg);
    const hi = Math.max(l1, l2);
    const lo = Math.min(l1, l2);
    return (hi + 0.05) / (lo + 0.05);
  }

  function toHex(c) {
    const p = (v) => Math.round(v).toString(16).padStart(2, "0");
    return "#" + p(c.r) + p(c.g) + p(c.b);
  }

  const api = { parseColor, composite, flatten, relativeLuminance, contrastRatio, toHex };
  if (typeof module !== "undefined" && module.exports) {
    module.exports = api;
  } else {
    global.HCColor = api;
  }
})(typeof window !== "undefined" ? window : globalThis);
