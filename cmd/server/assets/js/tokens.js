// Protected-span tokenizer for the pseudo-localization engine.
//
// The scanner splits a UI string into ordered segments. Protected segments
// (variables/placeholders, links, keyboard shortcuts) are emitted verbatim by
// the renderer; only plain text segments are expanded. This guarantees that
// protected tokens are never duplicated, dropped or rewritten.

export const TOKEN_TEXT = 'text';
export const TOKEN_VARIABLE = 'variable';
export const TOKEN_LINK = 'link';
export const TOKEN_SHORTCUT = 'shortcut';

const ASCII_WORD = /[A-Za-z0-9_]/;

// Keyboard combo grammar. Word modifiers are joined with '+' (or '/' for
// cross-platform forms like Ctrl/Cmd) and require an explicit '+' before the
// final key. Glyph modifiers (⌘⌥⇧⌃) may be concatenated with the key.
const MOD_PART = '(?:Ctrl|Control|Cmd|Command|Meta|Alt|Option|Shift|Win(?:dows)?|[⌘⌥⇧⌃])';
const KEY_PART =
  '(?:F(?:[1-9]|1[0-2])|Esc(?:ape)?|Enter|Return|Tab|Space|Backspace|Delete|Del|Insert|Ins|' +
  'Home|End|PageUp|PageDown|PgUp|PgDn|Arrow(?:Up|Down|Left|Right)|[↑↓←→]|[A-Za-z0-9]|' +
  '[,.\\/;=\'\\[\\]\\-`])';
const SHORTCUT_RE = new RegExp(
  '^(?:' + MOD_PART + '(?:\\s*[+＋/／]\\s*' + MOD_PART + ')*\\s*[+＋]\\s*' + ')?' + KEY_PART,
  'i',
);
const GLYPH_SHORTCUT_RE = /^[⌘⌥⇧⌃]+(?:[A-Za-z0-9]|F(?:[1-9]|1[0-2])|Esc|Enter|Tab|Space|Delete|Home|End|Arrow(?:Up|Down|Left|Right)|[↑↓←→])/;
const HTML_LINK_RE = /^<a\b[^>]*>[\s\S]*?<\/a>/i;
const MARKDOWN_LINK_RE = /^!?\[[^\]\n]*\]\((?:[^)\s]+)(?:\s+["'][^"']*["'])?\)/;
const URL_RE = /^https?:\/\/[A-Za-z0-9\-._~:\/?#\[\]@!$&'()*+,;=%]+/;
const WWW_RE = /^www\.[A-Za-z0-9\-._~:\/?#\[\]@!$&'()*+,;=%]+/;
const PRINTF_RE = /^%%|^%(?:\d+\$)?[-+ 0#]*\d*(?:\.\d+)?[sdifgoxXc]/;

function asciiWordAt(s, i) {
  return i >= 0 && i < s.length && ASCII_WORD.test(s[i]);
}

function matchShortcut(s, pos) {
  const slice = s.slice(pos);
  let value = null;
  const m = SHORTCUT_RE.exec(slice);
  if (m && m[0]) value = m[0];
  // Glyph clusters such as ⌘S / ⌘⇧P are concatenated without '+'.
  const g = GLYPH_SHORTCUT_RE.exec(slice);
  if (g && g[0] && (!value || g[0].length > value.length)) value = g[0];
  if (!value) return null;
  const end = pos + value.length;
  // Reject matches that are actually part of a longer ASCII word/number.
  if (asciiWordAt(s, pos - 1) || asciiWordAt(s, end)) return null;
  // Bare single letters without a modifier are never shortcuts.
  const hasModifier = /(?:Ctrl|Control|Cmd|Command|Meta|Alt|Option|Shift|Win|⌘|⌥|⇧|⌃|\+|＋)/i.test(value);
  const isFunctionKey = /^F(?:[1-9]|1[0-2])$/i.test(value);
  const isNamedKey = /^(?:Esc(?:ape)?|Enter|Return|Tab|Space|Backspace|Delete|Del|Insert|Ins|Home|End|PageUp|PageDown|PgUp|PgDn|Arrow(?:Up|Down|Left|Right)|[↑↓←→])$/i.test(value);
  if (!hasModifier && !isFunctionKey && !isNamedKey) return null;
  return { end, value, type: TOKEN_SHORTCUT };
}

// Match a balanced brace span, e.g. {name}, {{count}} or an ICU message
// {n, plural, one {# item} other {# items}}.
function matchBraceVariable(s, pos) {
  if (s[pos] !== '{') return null;
  let depth = 0;
  for (let i = pos; i < s.length; i += 1) {
    if (s[i] === '{') depth += 1;
    else if (s[i] === '}') {
      depth -= 1;
      if (depth === 0) return { end: i + 1, value: s.slice(pos, i + 1), type: TOKEN_VARIABLE };
    }
  }
  return null;
}

function matchDollarVariable(s, pos) {
  if (s.slice(pos, pos + 2) !== '${') return null;
  for (let i = pos + 2; i < s.length; i += 1) {
    if (s[i] === '}') return { end: i + 1, value: s.slice(pos, i + 1), type: TOKEN_VARIABLE };
  }
  return null;
}

function matchRegex(re, s, pos, type) {
  const m = re.exec(s.slice(pos));
  if (!m || m[0].length === 0) return null;
  return { end: pos + m[0].length, value: m[0], type };
}

// Tokenize source into ordered segments. Every protected segment keeps its
// exact original substring; offsets are provided for UI highlighting.
export function tokenize(source) {
  const s = String(source ?? '');
  const tokens = [];
  let textStart = 0;
  let pos = 0;
  while (pos < s.length) {
    let hit = null;
    const candidates = [
      matchRegex(HTML_LINK_RE, s, pos, TOKEN_LINK),
      matchRegex(MARKDOWN_LINK_RE, s, pos, TOKEN_LINK),
      matchRegex(URL_RE, s, pos, TOKEN_LINK),
      matchRegex(WWW_RE, s, pos, TOKEN_LINK),
      matchShortcut(s, pos),
      matchBraceVariable(s, pos),
      matchDollarVariable(s, pos),
      matchRegex(PRINTF_RE, s, pos, TOKEN_VARIABLE),
    ];
    for (const c of candidates) {
      if (c && (!hit || c.end > hit.end)) hit = c;
    }
    if (!hit) {
      pos += 1;
      continue;
    }
    if (hit.end <= pos) {
      pos += 1;
      continue;
    }
    if (hit.start === undefined) hit.start = pos;
    if (hit.start > textStart) {
      tokens.push({ type: TOKEN_TEXT, value: s.slice(textStart, hit.start), start: textStart, end: hit.start });
    }
    tokens.push({ ...hit });
    pos = hit.end;
    textStart = pos;
  }
  if (textStart < s.length) {
    tokens.push({ type: TOKEN_TEXT, value: s.slice(textStart), start: textStart, end: s.length });
  }
  return tokens;
}

export function protectedTokens(tokens) {
  return tokens.filter((t) => t.type !== TOKEN_TEXT);
}
