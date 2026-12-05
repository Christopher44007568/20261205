package fallback

import (
	"fmt"
	"unicode"
)

func ScriptName(r rune) string {
	switch {
	case r == '\n' || r == '\r' || r == '\t':
		return "whitespace"
	case unicode.Is(unicode.Han, r):
		return "Han"
	case unicode.Is(unicode.Hiragana, r):
		return "Hiragana"
	case unicode.Is(unicode.Katakana, r):
		return "Katakana"
	case unicode.Is(unicode.Hangul, r):
		return "Hangul"
	case unicode.Is(unicode.Arabic, r):
		return "Arabic"
	case unicode.Is(unicode.Devanagari, r):
		return "Devanagari"
	case unicode.Is(unicode.Cyrillic, r):
		return "Cyrillic"
	case unicode.Is(unicode.Greek, r):
		return "Greek"
	case unicode.Is(unicode.Latin, r):
		return "Latin"
	case unicode.Is(unicode.Mark, r):
		return "Combining Mark"
	case r >= 0x1F000 && r <= 0x1FAFF:
		return "Emoji/Pictographic"
	case unicode.Is(unicode.Symbol, r):
		return "Symbol"
	case unicode.Is(unicode.Punct, r):
		return "Punctuation"
	case unicode.Is(unicode.Digit, r):
		return "Digit"
	default:
		return "Other"
	}
}

func CodepointLabel(r rune) string {
	return fmt.Sprintf("U+%04X", r)
}
