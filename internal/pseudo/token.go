// Package pseudo implements the deterministic pseudo-localization engine.
//
// The Go implementation is the server-side twin of the browser engine in
// cmd/server/assets/js/engine.js. testdata/cases.json pins byte-identical
// output for both implementations.
package pseudo

import (
	"regexp"
	"strings"
)

// Token kinds.
const (
	TokenText     = "text"
	TokenVariable = "variable"
	TokenLink     = "link"
	TokenShortcut = "shortcut"
)

// Token is one ordered segment of a source string. Protected tokens carry the
// exact original substring in Value and are rendered verbatim.
type Token struct {
	Type  string `json:"type"`
	Value string `json:"value"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

var (
	htmlLinkRe      = regexp.MustCompile(`(?is)^<a\b[^>]*>.*?</a>`)
	markdownLinkRe  = regexp.MustCompile(`^!?\[[^\]\n]*\]\((?:[^)\s]+)(?:\s+["'][^"']*["'])?\)`)
	urlRe           = regexp.MustCompile(`^https?://[A-Za-z0-9\-._~:/?#\[\]@!$&'()*+,;=%]+`)
	wwwRe           = regexp.MustCompile(`^www\.[A-Za-z0-9\-._~:/?#\[\]@!$&'()*+,;=%]+`)
	printfRe        = regexp.MustCompile(`^%%|^%(?:\d+\$)?[-+ 0#]*\d*(?:\.\d+)?[sdifgoxXc]`)
	shortcutRe      = regexp.MustCompile(`(?i)^(?:` + modPart + `(?:\s*[+＋/／]\s*` + modPart + `)*\s*[+＋]\s*)?` + keyPart)
	glyphShortcutRe = regexp.MustCompile(`^[⌘⌥⇧⌃]+(?:[A-Za-z0-9]|F(?:[1-9]|1[0-2])|Esc|Enter|Tab|Space|Delete|Home|End|Arrow(?:Up|Down|Left|Right)|[↑↓←→])`)
	functionKeyRe   = regexp.MustCompile(`(?i)^F(?:[1-9]|1[0-2])$`)
	namedKeyRe      = regexp.MustCompile(`(?i)^(?:Esc(?:ape)?|Enter|Return|Tab|Space|Backspace|Delete|Del|Insert|Ins|Home|End|PageUp|PageDown|PgUp|PgDn|Arrow(?:Up|Down|Left|Right)|[↑↓←→])$`)
	hasModifierRe   = regexp.MustCompile(`(?i)(?:Ctrl|Control|Cmd|Command|Meta|Alt|Option|Shift|Win|⌘|⌥|⇧|⌃|\+|＋)`)
	asciiWordRe     = regexp.MustCompile(`[A-Za-z0-9_]`)
)

const modPart = `(?:Ctrl|Control|Cmd|Command|Meta|Alt|Option|Shift|Win(?:dows)?|[⌘⌥⇧⌃])`
const keyPart = `(?:F(?:[1-9]|1[0-2])|Esc(?:ape)?|Enter|Return|Tab|Space|Backspace|Delete|Del|Insert|Ins|Home|End|PageUp|PageDown|PgUp|PgDn|Arrow(?:Up|Down|Left|Right)|[↑↓←→]|[A-Za-z0-9]|[,.\/;='\[\]\-` + "`" + `])`

func asciiWordAt(s string, i int) bool {
	if i < 0 || i >= len(s) {
		return false
	}
	return asciiWordRe.MatchString(s[i : i+1])
}

type hit struct {
	end   int
	value string
	kind  string
}

func matchRegexAt(re *regexp.Regexp, s string, pos int, kind string) *hit {
	m := re.FindString(s[pos:])
	if m == "" {
		return nil
	}
	return &hit{end: pos + len(m), value: m, kind: kind}
}

func matchShortcut(s string, pos int) *hit {
	slice := s[pos:]
	var value string
	if m := shortcutRe.FindString(slice); m != "" {
		value = m
	}
	if g := glyphShortcutRe.FindString(slice); g != "" && len(g) > len(value) {
		value = g
	}
	if value == "" {
		return nil
	}
	end := pos + len(value)
	if asciiWordAt(s, pos-1) || asciiWordAt(s, end) {
		return nil
	}
	if !hasModifierRe.MatchString(value) && !functionKeyRe.MatchString(value) && !namedKeyRe.MatchString(value) {
		return nil
	}
	return &hit{end: end, value: value, kind: TokenShortcut}
}

// matchBraceVariable consumes a balanced brace span such as {name},
// {{count}} or a nested ICU message.
func matchBraceVariable(s string, pos int) *hit {
	if s[pos] != '{' {
		return nil
	}
	depth := 0
	for i := pos; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return &hit{end: i + 1, value: s[pos : i+1], kind: TokenVariable}
			}
		}
	}
	return nil
}

func matchDollarVariable(s string, pos int) *hit {
	if !strings.HasPrefix(s[pos:], "${") {
		return nil
	}
	for i := pos + 2; i < len(s); i++ {
		if s[i] == '}' {
			return &hit{end: i + 1, value: s[pos : i+1], kind: TokenVariable}
		}
	}
	return nil
}

// Tokenize splits source into ordered segments. Offsets are byte offsets.
func Tokenize(source string) []Token {
	s := source
	tokens := make([]Token, 0, 8)
	textStart := 0
	pos := 0
	for pos < len(s) {
		var best *hit
		consider := func(h *hit) {
			if h != nil && (best == nil || h.end > best.end) {
				best = h
			}
		}
		consider(matchRegexAt(htmlLinkRe, s, pos, TokenLink))
		consider(matchRegexAt(markdownLinkRe, s, pos, TokenLink))
		consider(matchRegexAt(urlRe, s, pos, TokenLink))
		consider(matchRegexAt(wwwRe, s, pos, TokenLink))
		consider(matchShortcut(s, pos))
		consider(matchBraceVariable(s, pos))
		consider(matchDollarVariable(s, pos))
		consider(matchRegexAt(printfRe, s, pos, TokenVariable))

		if best == nil || best.end <= pos {
			pos++
			continue
		}
		if pos > textStart {
			tokens = append(tokens, Token{Type: TokenText, Value: s[textStart:pos], Start: textStart, End: pos})
		}
		tokens = append(tokens, Token{Type: best.kind, Value: best.value, Start: pos, End: best.end})
		pos = best.end
		textStart = pos
	}
	if textStart < len(s) {
		tokens = append(tokens, Token{Type: TokenText, Value: s[textStart:], Start: textStart, End: len(s)})
	}
	return tokens
}

// ProtectedValues returns the exact protected substrings in order.
func ProtectedValues(tokens []Token) []string {
	out := make([]string, 0, len(tokens))
	for _, t := range tokens {
		if t.Type != TokenText {
			out = append(out, t.Value)
		}
	}
	return out
}
