package negotiate

import (
	"strings"
	"unicode"
)

// ParseTag splits a language tag into language / script / region parts.
// It is tolerant of case and ordering quirks found in hand-typed input.
func ParseTag(raw string) Tag {
	raw = strings.TrimSpace(raw)
	tag := Tag{Raw: raw}
	if raw == "" {
		return tag
	}
	parts := strings.Split(raw, "-")
	tag.Language = strings.ToLower(parts[0])
	for _, sub := range parts[1:] {
		switch {
		case len(sub) == 4 && isLetters(sub):
			tag.Script = titleCase(sub)
		case len(sub) == 2 && isLetters(sub):
			tag.Region = strings.ToUpper(sub)
		case len(sub) == 3 && isDigits(sub):
			tag.Region = strings.ToUpper(sub)
		default:
			// Variants and extension subtags are ignored by the fallback chain.
		}
	}
	return tag
}

// CanonicalKey returns the lower-cased canonical key used for matching and
// duplicate detection.
func CanonicalKey(tag string) string {
	return ParseTag(tag).String()
}

func isLetters(s string) bool {
	for _, r := range s {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

func isDigits(s string) bool {
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func titleCase(s string) string {
	if s == "" {
		return s
	}
	runes := []rune(strings.ToLower(s))
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

// SplitEntries splits raw preference text into individual entries.
// Commas and newlines are entry separators; semicolons belong to the
// parameter syntax inside an entry (tag;q=0.9).
func SplitEntries(text string) []string {
	rawParts := strings.FieldsFunc(text, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r'
	})
	entries := make([]string, 0, len(rawParts))
	for _, part := range rawParts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			entries = append(entries, trimmed)
		}
	}
	return entries
}
