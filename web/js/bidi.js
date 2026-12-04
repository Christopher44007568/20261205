// Pure Unicode Bidirectional Algorithm helpers (UAX #9, simplified).
// Nothing in this module mutates input strings or caller objects.

export const L = 'L';
export const R = 'R';
export const AL = 'AL';
export const AN = 'AN';
export const EN = 'EN';
export const CS = 'CS';
export const ES = 'ES';
export const ET = 'ET';
export const ON = 'ON';
export const BN = 'BN';
export const WS = 'WS';
export const B = 'B';

// Explicit directional formatting / isolate controls (U+200E..U+200F,
// U+202A..U+202E, U+2066..U+2069). The editor never inserts these into
// model text; pasted copies get them normalized away.
const BIDI_CONTROLS = new Set([
  0x200e, 0x200f, 0x202a, 0x202b, 0x202c, 0x202d, 0x202e,
  0x2066, 0x2067, 0x2068, 0x2069,
]);

function codePointType(cp) {
  if (BIDI_CONTROLS.has(cp)) return BN;
  // Latin, European digits and common punctuation are handled by ranges.
  if (cp >= 0x30 && cp <= 0x39) return EN;
  if (cp === 0x2c || cp === 0x2e || cp === 0x2f || cp === 0xff0c || cp === 0xff0e) return CS;
  if (cp === 0x2b || cp === 0x2d) return ES;
  if (cp >= 0x2000 && cp <= 0x200a) return WS;
  if (cp === 0x20 || cp === 0x09 || cp === 0x0a || cp === 0x0d) return WS;
  if (
    (cp >= 0x0041 && cp <= 0x005a) ||
    (cp >= 0x0061 && cp <= 0x007a) ||
    (cp >= 0x00c0 && cp <= 0x024f) ||
    (cp >= 0x0370 && cp <= 0x03ff) || // Greek
    (cp >= 0x0400 && cp <= 0x04ff) || // Cyrillic
    (cp >= 0x1e00 && cp <= 0x1eff) ||
    (cp >= 0x2070 && cp <= 0x209f) ||
    (cp >= 0x212a && cp <= 0x212b) ||
    (cp >= 0xff21 && cp <= 0xff3a) ||
    (cp >= 0xff41 && cp <= 0xff5a)
  ) {
    return L;
  }
  if (
    (cp >= 0x0590 && cp <= 0x05ff) || // Hebrew
    cp === 0xfb1d || (cp >= 0xfb1f && cp <= 0xfb4f)
  ) {
    return R;
  }
  if (
    (cp >= 0x0600 && cp <= 0x0604) ||
    (cp >= 0x0606 && cp <= 0x060b) ||
    (cp >= 0x060d && cp <= 0x061a) ||
    (cp >= 0x061c && cp <= 0x061d) ||
    (cp >= 0x0620 && cp <= 0x064a) ||
    (cp >= 0x066d && cp <= 0x066f) ||
    (cp >= 0x0671 && cp <= 0x06dc) ||
    (cp >= 0x06de && cp <= 0x06e8) ||
    (cp >= 0x06ea && cp <= 0x06ef) ||
    (cp >= 0x06f0 && cp <= 0x06f9) || // Arabic-Indic digits -> AN
    (cp >= 0x06fa && cp <= 0x06ff) ||
    (cp >= 0x0750 && cp <= 0x077f) ||
    (cp >= 0x08a0 && cp <= 0x08ff) ||
    (cp >= 0xfb50 && cp <= 0xfdff) ||
    (cp >= 0xfe70 && cp <= 0xfefc)
  ) {
    // Arabic-Indic digit block renders as Arabic numeric (AN), letters as AL.
    if (cp >= 0x06f0 && cp <= 0x06f9) return AN;
    return AL;
  }
  if (
    (cp >= 0x0660 && cp <= 0x0669) || // Arabic-Indic
    (cp >= 0x07c0 && cp <= 0x07c9) ||
    (cp >= 0x07f0 && cp <= 0x07f9)
  ) {
    return AN;
  }
  if (cp >= 0x066a && cp <= 0x066c) return CS;
  return ON;
}

// Resolve strong direction of one code point to 'rtl' | 'ltr' | null.
export function charDirection(ch) {
  const type = codePointType(ch.codePointAt(0));
  if (type === AL || type === R) return 'rtl';
  if (type === L) return 'ltr';
  return null;
}

// Paragraph base direction from first strong character (P2/P3 rule).
export function baseDirection(text, fallback = 'ltr') {
  for (const ch of text) {
    const dir = charDirection(ch);
    if (dir) return dir;
  }
  return fallback;
}

// Resolve the X-rules: weak/neutral types become concrete direction flags.
// Returns an array of { ch, strong: 'L'|'R' } per code point. BN characters
// are dropped from the returned sequence (they still exist in model text).
export function resolveTypes(text, paragraphDir) {
  const raw = [];
  for (const ch of text) {
    const type = codePointType(ch.codePointAt(0));
    if (type !== BN) raw.push({ ch, type });
  }
  const n = raw.length;
  const base = paragraphDir === 'rtl' ? R : L;

  // Rule W1: AL -> R; AL following numbers handled via W2 (AN stays numeric).
  for (const item of raw) {
    if (item.type === AL) item.type = R;
  }
  // Rules W2/W3: EN adjacent to R stays EN (European digits stay L-like),
  // AN stays AN. ES/CS between two numbers collapse to the number type.
  for (let i = 0; i < n; i += 1) {
    const item = raw[i];
    if (item.type !== ES && item.type !== CS) continue;
    const prev = raw[i - 1]?.type;
    const next = raw[i + 1]?.type;
    if (prev === EN && next === EN) item.type = EN;
    else if (prev === AN && next === AN) item.type = AN;
    else item.type = ON;
  }
  // W4: ET next to EN -> EN. W5: leftover ET -> ON. W6/W7: separators and
  // remaining ES -> ON; EN/AN keep their numeric roles.
  for (let i = 0; i < n; i += 1) {
    if (raw[i].type === ET) {
      const nearEN = raw[i - 1]?.type === EN || raw[i + 1]?.type === EN;
      raw[i].type = nearEN ? EN : ON;
    }
    if (raw[i].type === ES) raw[i].type = ON;
  }
  // N-rules (simplified): neutrals between matching strong types take that
  // type; otherwise they take the paragraph base direction.
  const resolved = new Array(n);
  for (let i = 0; i < n; i += 1) {
    const type = raw[i].type;
    if (type === L || type === R) resolved[i] = type;
    else if (type === EN) resolved[i] = L; // European numerals are L-shaped runs
    else if (type === AN) resolved[i] = R; // Arabic numerals attach to RTL
    else resolved[i] = null;
  }
  for (let i = 0; i < n; i += 1) {
    if (resolved[i] !== null) continue;
    let left = null;
    for (let j = i - 1; j >= 0; j -= 1) {
      if (resolved[j] !== null && raw[j].type !== ON && raw[j].type !== WS) {
        left = resolved[j];
        break;
      }
    }
    let right = null;
    for (let j = i + 1; j < n; j += 1) {
      if (resolved[j] !== null && raw[j].type !== ON && raw[j].type !== WS) {
        right = resolved[j];
        break;
      }
    }
    resolved[i] = left !== null && left === right ? left : base;
  }
  return raw.map((item, i) => ({ ch: item.ch, strong: resolved[i] }));
}

// Group resolved characters into maximal same-direction runs.
export function bidiRuns(text, paragraphDir = baseDirection(text)) {
  const items = resolveTypes(text, paragraphDir);
  const runs = [];
  for (const item of items) {
    const dir = item.strong === R ? 'rtl' : 'ltr';
    const last = runs[runs.length - 1];
    if (last && last.dir === dir) last.text += item.ch;
    else runs.push({ dir, text: item.ch });
  }
  return runs;
}

// L2 reorder: reverse the run order for RTL paragraphs; characters inside
// an RTL run are also reversed visually (mirrored glyph shaping is done by
// the browser; we only need logical->visual order of code points).
export function visualOrder(text, paragraphDir = baseDirection(text)) {
  const runs = bidiRuns(text, paragraphDir);
  const ordered = paragraphDir === 'rtl' ? runs.slice().reverse() : runs;
  return ordered.map((run) => ({
    dir: run.dir,
    text: run.dir === 'rtl' ? [...run.text].reverse().join('') : run.text,
  }));
}

// Build the mapping between logical caret offsets and visual slots for a
// single line. Each entry maps visual slot index -> logical offset. Because
// two logical offsets can share one visual slot at direction boundaries,
// boundary slots carry both candidate offsets.
export function caretMap(text, paragraphDir = baseDirection(text)) {
  const runs = bidiRuns(text, paragraphDir);
  const rawSlots = [];
  let logicalOffset = 0;
  const orderedRuns = paragraphDir === 'rtl' ? runs.slice().reverse() : runs;
  for (const run of orderedRuns) {
    const len = [...run.text].length;
    const logicalIndices = [...Array(len + 1).keys()].map((k) => logicalOffset + k);
    const slots = run.dir === 'rtl' ? logicalIndices.reverse() : logicalIndices;
    rawSlots.push(...slots);
    logicalOffset += len;
  }
  // A direction boundary yields the same logical offset in two neighboring
  // visual positions. The second occurrence shares the preceding visual
  // position, so merge it into that slot; both offsets then describe the two
  // logical caret placements available at one visual position.
  const merged = [];
  for (const offset of rawSlots) {
    const previous = merged[merged.length - 1];
    const seenAt = merged.findIndex((slot) => slot.candidates.includes(offset));
    if (seenAt === -1) {
      merged.push({ candidates: [offset] });
    } else if (seenAt === merged.length - 1) {
      // Duplicate inside the same slot (single-direction run): ignore.
      continue;
    } else {
      // Boundary offset reappearing in the very next visual slot: merge it
      // with its adjacent slot, keeping both candidate logical offsets.
      previous.candidates.push(offset);
    }
  }
  return merged;
}

// One visual caret step. `arrow` is 'left' or 'right'; the returned offset is
// the logical position that matches the next visual slot.
export function moveCaret(text, offset, arrow, paragraphDir = baseDirection(text)) {
  const slots = caretMap(text, paragraphDir);
  let slotIndex = slots.findIndex((slot) => slot.candidates.includes(offset));
  if (slotIndex === -1) {
    slotIndex = arrow === 'right' ? -1 : slots.length;
  }
  const nextIndex = arrow === 'right' ? slotIndex + 1 : slotIndex - 1;
  const clamped = Math.max(0, Math.min(slots.length - 1, nextIndex));
  const candidates = slots[clamped].candidates;
  // When a slot has two logical offsets, prefer the one reachable from the
  // current offset by one character step in either direction.
  if (candidates.length === 1) return candidates[0];
  const reachable = candidates.filter((value) => Math.abs(value - offset) === 1);
  if (reachable.length === 1) return reachable[0];
  return arrow === 'right' ? Math.max(...candidates) : Math.min(...candidates);
}

// Strip every explicit bidi control / isolate character. Display direction is
// re-derived from character runs, so removing them never changes content
// semantics, while guaranteeing pasted isolates cannot accumulate.
// The input string is never mutated (strings are immutable anyway); callers
// receive a brand new string.
export function stripBidiControls(text) {
  let out = '';
  for (const ch of text) {
    if (!BIDI_CONTROLS.has(ch.codePointAt(0))) out += ch;
  }
  return out;
}

// Normalize content arriving from the clipboard: remove bidi controls while
// keeping every other character, including whitespace, digits and
// punctuation, byte-for-byte identical.
export function normalizePastedText(text) {
  if (typeof text !== 'string') return '';
  return stripBidiControls(text);
}

// Count explicit bidi controls; used by tests and the editor to prove the
// marker count stays bounded (zero) across repeated paste/parse round trips.
export function countBidiControls(text) {
  let count = 0;
  for (const ch of text) {
    if (BIDI_CONTROLS.has(ch.codePointAt(0))) count += 1;
  }
  return count;
}

// Parse a clipboard payload produced by this editor. Accepts either the
// structured JSON form or plain text, and always returns a normalized
// { text, dir } object. Never throws and never mutates its argument.
export function parseClipboardPayload(payload, fallbackDir = null) {
  if (payload && typeof payload === 'object') {
    const text = normalizePastedText(String(payload.text ?? ''));
    const dir = payload.dir === 'rtl' || payload.dir === 'ltr' ? payload.dir : null;
    return { text, dir: dir ?? fallbackDir ?? baseDirection(text) };
  }
  const text = normalizePastedText(String(payload ?? ''));
  return { text, dir: fallbackDir ?? baseDirection(text) };
}
