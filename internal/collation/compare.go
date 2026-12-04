package collation

import "unicode"

// weight returns the collation weight of a folded rune for the locale.
// Higher letters sort after lower ones. Only folded (lowercase,
// accent-stripped) runes reach this function.
func weight(locale string, r rune) int {
	switch locale {
	case "tr":
		// Turkish alphabet order: ... h, ı, i, j ... — dotless ı and dotted i
		// are distinct letters and do not compare equal.
		if r == 'ı' {
			return int('h')*10 + 5
		}
		return int(r) * 10
	case "sv":
		// Swedish alphabet ends ... x, y, z, å, ä, ö.
		switch r {
		case 'å':
			return int('z')*10 + 10
		case 'ä':
			return int('z')*10 + 20
		case 'ö':
			return int('z')*10 + 30
		}
		return int(r) * 10
	default: // en, de and fallback locales
		return int(r) * 10
	}
}

// Compare compares two folded strings under locale collation rules.
// It returns -1, 0 or 1 like strings.Compare.
func Compare(locale, foldedA, foldedB string) int {
	ar := []rune(foldedA)
	br := []rune(foldedB)
	n := len(ar)
	if len(br) < n {
		n = len(br)
	}
	for i := 0; i < n; i++ {
		wa, wb := weight(locale, ar[i]), weight(locale, br[i])
		if wa < wb {
			return -1
		}
		if wa > wb {
			return 1
		}
	}
	switch {
	case len(ar) < len(br):
		return -1
	case len(ar) > len(br):
		return 1
	default:
		return 0
	}
}

// GroupKey derives the grouping key (first effective collation letter) from a
// folded string. Non-letter folded prefixes collapse into the "#" bucket.
func GroupKey(locale, folded string) string {
	for _, r := range folded {
		if unicode.IsLetter(r) {
			return string(r)
		}
	}
	return "#"
}

// GroupLabel renders a display label for a group key.
func GroupLabel(locale, key string) string {
	if key == "#" {
		return "#"
	}
	r := []rune(key)[0]
	if locale == "tr" {
		switch r {
		case 'i':
			return "İ"
		case 'ı':
			return "I"
		}
	}
	return string(unicode.ToUpper(r))
}

// BoundaryRule explains, in Chinese, why groups split for the locale.
func BoundaryRule(locale string) string {
	switch locale {
	case "tr":
		return "土耳其语中 ı 与 i 是不同字母，重音折叠后按土耳其字母表逐字母比较；首字母变化处即为分组边界，ı 组与 i 组分开。"
	case "sv":
		return "瑞典语保留 å、ä、ö 作为独立字母，排序位于 z 之后；分组按首字母变化切分，å、ä、ö 各自成组。"
	case "de":
		return "德语 ß 折叠为 ss，变音符号折叠为基础元音后按拉丁字母表排序；首字母变化处即为分组边界。"
	default:
		return "大小写与重音折叠为基础拉丁字母后按字母表排序；相邻条目首字母不同时产生分组边界。"
	}
}
