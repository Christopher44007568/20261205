// Color parsing and WCAG 2.x contrast math. Pure functions only.

export function parseHexColor(value) {
  if (typeof value !== 'string') return null;
  const match = /^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$/.exec(value.trim());
  if (!match) return null;
  let digits = match[1];
  if (digits.length === 3) {
    digits = digits.split('').map((ch) => ch + ch).join('');
  }
  const num = parseInt(digits, 16);
  return { r: (num >> 16) & 255, g: (num >> 8) & 255, b: num & 255 };
}

export function isValidHexColor(value) {
  return parseHexColor(value) !== null;
}

function channelLuminance(channel) {
  const srgb = channel / 255;
  return srgb <= 0.03928 ? srgb / 12.92 : Math.pow((srgb + 0.055) / 1.055, 2.4);
}

export function relativeLuminance(color) {
  const parsed = typeof color === 'string' ? parseHexColor(color) : color;
  if (!parsed) return 0;
  return (
    0.2126 * channelLuminance(parsed.r) +
    0.7152 * channelLuminance(parsed.g) +
    0.0722 * channelLuminance(parsed.b)
  );
}

// WCAG contrast ratio between two colors, always in [1, 21].
export function contrastRatio(colorA, colorB) {
  const lumA = relativeLuminance(colorA);
  const lumB = relativeLuminance(colorB);
  const lighter = Math.max(lumA, lumB);
  const darker = Math.min(lumA, lumB);
  return (lighter + 0.05) / (darker + 0.05);
}

export function withOpacity(hexColor, opacityPercent) {
  const parsed = parseHexColor(hexColor);
  if (!parsed) return hexColor;
  const alpha = Math.max(0, Math.min(100, opacityPercent)) / 100;
  return `rgba(${parsed.r}, ${parsed.g}, ${parsed.b}, ${Number(alpha.toFixed(3))})`;
}
