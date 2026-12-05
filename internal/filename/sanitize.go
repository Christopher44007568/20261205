// Package filename builds cross-platform-safe download file names from
// multilingual document metadata and reports every transformation it applies.
package filename

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Platform selects the target file-system rule set.
type Platform string

const (
	// PlatformWindows applies Windows rules (reserved names, 255-char limit).
	PlatformWindows Platform = "windows"
	// PlatformMac applies macOS rules (NUL and slash only, 255-char limit).
	PlatformMac Platform = "macos"
	// PlatformLinux applies Linux rules (NUL and slash, 255-byte limit).
	PlatformLinux Platform = "linux"
	// PlatformPortable is the intersection of every supported rule set, so a
	// name produced for portable storage is valid everywhere.
	PlatformPortable Platform = "portable"
)

// Rule describes one constraint of the active platform profile.
type Rule struct {
	Platform Platform `json:"platform"`
	// IllegalRunes are single code points that may not appear in a name.
	IllegalRunes []rune `json:"illegalRunes"`
	// ReservedNames (compared case-insensitively, extension ignored) are
	// forbidden base names such as Windows device names.
	ReservedNames []string `json:"reservedNames"`
	// MaxRunes limits the name length in code points; 0 means no rune limit.
	MaxRunes int `json:"maxRunes"`
	// MaxBytes limits the name length in UTF-8 bytes; 0 means no byte limit.
	MaxBytes int `json:"maxBytes"`
	// TrimTrailingDots requires trailing dots and spaces to be removed
	// (Windows trims them, so portable names must avoid them).
	TrimTrailingDots bool `json:"trimTrailingDots"`
}

var windowsIllegal = []rune{'<', '>', ':', '"', '/', '\\', '|', '?', '*', 0}

var windowsReserved = []string{
	"CON", "PRN", "AUX", "NUL",
	"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
	"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9",
}

// Rules returns the constraint profile for a platform. An unknown platform
// falls back to the portable intersection so callers always get a safe name.
func Rules(p Platform) Rule {
	switch p {
	case PlatformWindows:
		return Rule{
			Platform: PlatformWindows, IllegalRunes: windowsIllegal,
			ReservedNames: windowsReserved, MaxRunes: 255, TrimTrailingDots: true,
		}
	case PlatformMac:
		return Rule{Platform: PlatformMac, IllegalRunes: []rune{0, '/'}, MaxRunes: 255}
	case PlatformLinux:
		return Rule{Platform: PlatformLinux, IllegalRunes: []rune{0, '/'}, MaxBytes: 255}
	default:
		return Rule{
			Platform: PlatformPortable, IllegalRunes: windowsIllegal,
			ReservedNames: windowsReserved, MaxRunes: 255, MaxBytes: 255,
			TrimTrailingDots: true,
		}
	}
}

// isBidiControl reports code points that change text direction or are
// invisible formatting marks (RLM, LRM, RLE, LRE, PDF, RLO, LRO, LRI, RLI,
// FSI, PDI plus zero-width and soft-hyphen marks). They are stripped from
// names because they are invisible, spoofing-prone, and legal on no platform
// in user-facing download names.
func isBidiControl(r rune) bool {
	switch {
	case r >= 0x200E && r <= 0x200F: // LRM, RLM
		return true
	case r >= 0x202A && r <= 0x202E: // LRE, RLE, PDF, LRO, RLO
		return true
	case r >= 0x2066 && r <= 0x2069: // LRI, RLI, FSI, PDI
		return true
	case r == 0x200B || r == 0x200C || r == 0x200D: // ZWSP, ZWNJ, ZWJ
		return true
	case r == 0x00AD || r == 0xFEFF: // soft hyphen, BOM/zero-width no-break
		return true
	default:
		return false
	}
}

func containsRune(list []rune, r rune) bool {
	for _, item := range list {
		if item == r {
			return true
		}
	}
	return false
}

func containsName(list []string, name string) bool {
	for _, item := range list {
		if strings.EqualFold(item, name) {
			return true
		}
	}
	return false
}

// SanitizeResult is the output of cleaning one name component.
type SanitizeResult struct {
	// Name is the cleaned, safe component (without extension).
	Name string `json:"name"`
	// Warnings explain every transformation, in application order.
	Warnings []string `json:"warnings"`
}

// SanitizeComponent cleans a single path component according to the rule.
// Direction control characters are removed, illegal runes are replaced with
// "_", runs and edge underscores are collapsed, reserved names get a
// "file_" prefix and over-long names are truncated without cutting a rune.
func SanitizeComponent(raw string, rule Rule) SanitizeResult {
	var warnings []string
	var builder strings.Builder
	bidiRemoved, illegalReplaced := 0, 0
	pendingUnderscore := false

	flush := func() {
		if pendingUnderscore {
			builder.WriteRune('_')
			pendingUnderscore = false
		}
	}

	for _, r := range raw {
		switch {
		case r == utf8.RuneError:
			illegalReplaced++
			pendingUnderscore = true
		case isBidiControl(r):
			bidiRemoved++
		case containsRune(rule.IllegalRunes, r) || unicode.IsControl(r):
			illegalReplaced++
			pendingUnderscore = true
		default:
			flush()
			builder.WriteRune(r)
		}
	}
	flush()
	if bidiRemoved > 0 {
		warnings = append(warnings, "removed_direction_control_chars")
	}
	if illegalReplaced > 0 {
		warnings = append(warnings, "replaced_illegal_characters")
	}

	cleaned := strings.Trim(builder.String(), "_-. ")
	if cleaned != builder.String() {
		warnings = append(warnings, "trimmed_edge_separators")
	}
	if rule.TrimTrailingDots {
		trimmed := strings.TrimRight(cleaned, ". ")
		if trimmed != cleaned {
			cleaned = trimmed
			warnings = append(warnings, "trimmed_trailing_dots_or_spaces")
		}
	}

	base := cleaned
	if dot := strings.IndexByte(cleaned, '.'); dot >= 0 {
		base = cleaned[:dot]
	}
	if base != "" && containsName(rule.ReservedNames, base) {
		cleaned = "file_" + cleaned
		warnings = append(warnings, "prefixed_reserved_name")
	}

	if cleaned == "" {
		cleaned = "untitled"
		warnings = append(warnings, "empty_name_fallback")
	}
	cleaned = truncateToLimits(cleaned, rule, &warnings)
	return SanitizeResult{Name: cleaned, Warnings: warnings}
}

func truncateToLimits(name string, rule Rule, warnings *[]string) string {
	if rule.MaxRunes > 0 && utf8.RuneCountInString(name) > rule.MaxRunes {
		name = string([]rune(name)[:rule.MaxRunes])
		*warnings = append(*warnings, "truncated_to_rune_limit")
	}
	if rule.MaxBytes > 0 && len(name) > rule.MaxBytes {
		for len(name) > rule.MaxBytes {
			_, size := utf8.DecodeLastRuneInString(name)
			name = name[:len(name)-size]
		}
		*warnings = append(*warnings, "truncated_to_byte_limit")
	}
	return strings.TrimRight(name, "_-. ")
}
