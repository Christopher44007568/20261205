package icu

import "strings"

// RequiredPluralCategories returns the CLDR plural keyword branches that an
// integer-valued plural argument can reach in the given locale. "other" is
// always included. The locale may be a BCP-47 tag such as "zh-CN".
func RequiredPluralCategories(locale string) []string {
	lang := strings.ToLower(strings.SplitN(locale, "-", 2)[0])
	switch lang {
	case "zh", "ja", "ko", "th", "vi", "id", "ms":
		return []string{"other"}
	case "ar":
		return []string{"zero", "one", "two", "few", "many", "other"}
	case "ru", "uk":
		return []string{"one", "few", "many", "other"}
	case "pl":
		return []string{"one", "few", "many", "other"}
	default: // en, de, fr, es, it, pt, nl, ...
		return []string{"one", "other"}
	}
}

// PluralCategory picks the CLDR keyword for an integer in the locale.
func PluralCategory(locale string, n int) string {
	lang := strings.ToLower(strings.SplitN(locale, "-", 2)[0])
	abs := n
	if abs < 0 {
		abs = -abs
	}
	mod := func(m int) int { return abs % m }
	switch lang {
	case "zh", "ja", "ko", "th", "vi", "id", "ms":
		return "other"
	case "ar":
		switch {
		case n == 0:
			return "zero"
		case n == 1:
			return "one"
		case n == 2:
			return "two"
		case mod(100) >= 3 && mod(100) <= 10:
			return "few"
		case mod(100) >= 11 && mod(100) <= 99:
			return "many"
		default:
			return "other"
		}
	case "ru", "uk":
		switch {
		case mod(10) == 1 && mod(100) != 11:
			return "one"
		case mod(10) >= 2 && mod(10) <= 4 && (mod(100) < 12 || mod(100) > 14):
			return "few"
		case mod(10) == 0 || (mod(10) >= 5 && mod(10) <= 9) ||
			(mod(100) >= 11 && mod(100) <= 14):
			return "many"
		default:
			return "other"
		}
	case "pl":
		switch {
		case n == 1:
			return "one"
		case mod(10) >= 2 && mod(10) <= 4 && (mod(100) < 12 || mod(100) > 14):
			return "few"
		default:
			return "many"
		}
	default:
		if n == 1 {
			return "one"
		}
		return "other"
	}
}
