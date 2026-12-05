// Deterministic pseudo-localization engine (browser side).
//
// The same algorithm is ported to Go in internal/pseudo so the Go data service
// and the browser preview produce byte-identical pseudo text. The golden
// fixtures in testdata/cases.json pin both implementations.

import { tokenize, TOKEN_TEXT } from './tokens.js';

export const ENGINE_VERSION = 'pseudo-engine-js/1.0.0';
export const ALGORITHM_VERSION = 'pseudoloc-v1';

export const RATIOS = [1, 1.25, 1.5, 2, 3, 4, 8];
export const DEFAULT_RATIO = 1.5;
export const MAX_RATIO = 16;

// Common, render-safe CJK filler characters. They are inserted between the
// preserved original runes to reach the requested expansion length.
export const FILLER_POOL =
  '的一是不了人我在有他这中大来上国个到说们为子和你地出道也时年得就那要下以生会自着去之过家学对可她里后背小么心多天而能好都然没日于起还发成只事作当想看文无开手十用主行方又如前所本见经头面公同三已老从动两长知民样现分将外但身些与高意进法此度';

// FNV-1a 32-bit over UTF-8 bytes, matching the Go implementation.
export function fnv1a32(text) {
  const bytes = new TextEncoder().encode(String(text ?? ''));
  let hash = 0x811c9dc5;
  for (let i = 0; i < bytes.length; i += 1) {
    hash = Math.imul(hash ^ bytes[i], 0x01000193) >>> 0;
  }
  return hash >>> 0;
}

export function fingerprint(source) {
  return fnv1a32(`${ALGORITHM_VERSION}:${source}`).toString(16).padStart(8, '0');
}

// mulberry32 with uint32 bit semantics identical to the Go port.
export function mulberry32(seed) {
  let a = seed >>> 0;
  return function next() {
    a = (a + 0x6d2b79f5) >>> 0;
    const t1 = Math.imul(a ^ (a >>> 15), a | 1) >>> 0;
    const m2 = Math.imul(t1 ^ (t1 >>> 7), 61 | t1) >>> 0;
    const t = ((t1 + m2) >>> 0) ^ t1;
    const out = (t ^ (t >>> 14)) >>> 0;
    return out / 4294967296;
  };
}

export function clampRatio(ratio) {
  const r = Number(ratio);
  if (!Number.isFinite(r) || r < 1) return 1;
  if (r > MAX_RATIO) return MAX_RATIO;
  return r;
}

// Expand one plain-text segment to ceil(runeCount * ratio) runes while keeping
// every original rune in its original order.
export function expandTextSegment(text, ratio, rng) {
  const runes = Array.from(text);
  const n = runes.length;
  if (n === 0) return '';
  const target = Math.ceil(n * ratio);
  const add = target - n;
  if (add <= 0) return text;
  const base = Math.floor(add / n);
  const rem = add % n;
  const poolLen = FILLER_POOL.length;
  let out = '';
  for (let i = 0; i < n; i += 1) {
    out += runes[i];
    let count = base + (i < rem ? 1 : 0);
    while (count > 0) {
      const idx = Math.floor(rng() * poolLen);
      out += FILLER_POOL[idx];
      count -= 1;
    }
  }
  return out;
}

export function countRunes(text) {
  return Array.from(String(text ?? '')).length;
}

// Render one source string at the given expansion ratio.
// The result is deterministic: the seed is derived from the source text only,
// so repeated generation (or reload/import replay) yields identical output.
export function render(source, options = {}) {
  const ratio = clampRatio(options.ratio ?? DEFAULT_RATIO);
  const src = String(source ?? '');
  const tokens = tokenize(src);
  const rng = mulberry32(fnv1a32(`${ALGORITHM_VERSION}:${src}`));
  const parts = [];
  const segments = [];
  for (const tok of tokens) {
    if (tok.type === TOKEN_TEXT) {
      const piece = expandTextSegment(tok.value, ratio, rng);
      parts.push(piece);
      segments.push({ type: TOKEN_TEXT, text: piece });
    } else {
      parts.push(tok.value);
      segments.push({ type: tok.type, text: tok.value, token: tok });
    }
  }
  const text = parts.join('');
  const protectedValues = tokens.filter((t) => t.type !== TOKEN_TEXT).map((t) => t.value);
  return {
    source: src,
    ratio,
    text,
    fingerprint: fingerprint(src),
    engineVersion: ENGINE_VERSION,
    originalRunes: countRunes(src),
    pseudoRunes: countRunes(text),
    tokens,
    segments,
    protectedValues,
  };
}

// Ordered-subsequence preservation check used by tests and the stability panel.
export function protectedTokensPreserved(result) {
  let from = 0;
  for (const value of result.protectedValues) {
    const at = result.text.indexOf(value, from);
    if (at < 0) return false;
    from = at + value.length;
  }
  return true;
}

export function countOccurrences(haystack, needle) {
  if (!needle) return 0;
  let count = 0;
  let at = haystack.indexOf(needle);
  while (at >= 0) {
    count += 1;
    at = haystack.indexOf(needle, at + needle.length);
  }
  return count;
}
