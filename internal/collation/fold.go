// Package collation implements locale-aware case folding, accent folding,
// comparison, grouping and highlight mapping for the local directory.
//
// Everything is computed locally: no external service is involved.
package collation

import (
	"strings"
	"unicode"
)

// Fold maps a rune to its accent-insensitive lowercase representation.
// Multi-rune expansions (for example æ -> ae, œ -> oe) are handled directly
// in FoldIndex; this table only holds single-rune mappings.
var fold = map[rune]rune{
	'à': 'a', 'á': 'a', 'â': 'a', 'ã': 'a', 'ä': 'a', 'å': 'a', 'ā': 'a',
	'ă': 'a', 'ą': 'a', 'ǎ': 'a',
	'ç': 'c', 'ć': 'c', 'č': 'c', 'ĉ': 'c',
	'è': 'e', 'é': 'e', 'ê': 'e', 'ë': 'e', 'ē': 'e', 'ě': 'e', 'ę': 'e',
	'ğ': 'g',
	'ì': 'i', 'í': 'i', 'î': 'i', 'ï': 'i', 'ī': 'i',
	'ñ': 'n', 'ń': 'n',
	'ò': 'o', 'ó': 'o', 'ô': 'o', 'õ': 'o', 'ö': 'o', 'ø': 'o', 'ō': 'o',
	'ő': 'o',
	'ś': 's', 'ş': 's', 'š': 's',
	'ù': 'u', 'ú': 'u', 'û': 'u', 'ü': 'u', 'ū': 'u', 'ů': 'u',
	'ý': 'y', 'ÿ': 'y',
	'À': 'a', 'Á': 'a', 'Â': 'a', 'Ã': 'a', 'Ä': 'a', 'Å': 'a', 'Ā': 'a',
	'Ă': 'a', 'Ą': 'a',
	'Ç': 'c', 'Ć': 'c', 'Č': 'c',
	'È': 'e', 'É': 'e', 'Ê': 'e', 'Ë': 'e', 'Ē': 'e',
	'Ğ': 'g',
	'Ì': 'i', 'Í': 'i', 'Î': 'i', 'Ï': 'i', 'Ī': 'i',
	'Ñ': 'n',
	'Ò': 'o', 'Ó': 'o', 'Ô': 'o', 'Õ': 'o', 'Ö': 'o', 'Ø': 'o',
	'Ś': 's', 'Ş': 's', 'Š': 's',
	'Ù': 'u', 'Ú': 'u', 'Û': 'u', 'Ü': 'u', 'Ů': 'u',
	'Ý': 'y', 'Ÿ': 'y',
}

// multi maps a single rune to an expanded folded rune sequence.
var multi = map[rune][]rune{
	'æ': {'a', 'e'}, 'Æ': {'a', 'e'},
	'œ': {'o', 'e'}, 'Œ': {'o', 'e'},
	'đ': {'d'}, 'Đ': {'d'}, 'ð': {'d'},
	'þ': {'t', 'h'}, 'Þ': {'t', 'h'},
	'ł': {'l'}, 'Ł': {'l'},
}

// lowerRune lowercases one rune using Turkish (tr) rules when turkish is set.
func lowerRune(r rune, turkish bool) rune {
	if turkish {
		switch r {
		case 'I':
			return 'ı'
		case 'İ':
			return 'i'
		}
	}
	return unicode.ToLower(r)
}

// FoldIndex applies locale-aware case folding and accent folding to s and
// returns the folded string plus two index maps. For every folded rune
// position p, byteIdx[p] is its byte offset and runeIdx[p] its rune offset
// in s. Rune expansions emit the same original offsets, so highlight ranges
// can always be mapped back to the original string.
func FoldIndex(locale string, s string) (folded string, byteIdx, runeIdx []int) {
	turkish := locale == "tr"
	// Swedish keeps å/ä/ö as independent collation letters: shield them from
	// generic accent folding while still lowercasing.
	swedish := locale == "sv"

	var b strings.Builder
	byteIdx = make([]int, 0, len(s))
	runeIdx = make([]int, 0, len(s))
	sourceRune := 0

	emit := func(origByte, origRune int, folded ...rune) {
		for _, fr := range folded {
			byteIdx = append(byteIdx, origByte)
			runeIdx = append(runeIdx, origRune)
			b.WriteRune(fr)
		}
	}

	for offset, r := range s {
		switch {
		case r == 'ß' || r == 'ẞ':
			emit(offset, sourceRune, 's', 's')
			sourceRune++
			continue
		case expand(r, swedish) != nil:
			emit(offset, sourceRune, expand(r, swedish)...)
			sourceRune++
			continue
		}

		lr := lowerRune(r, turkish)
		if turkish && (r == 'I' || r == 'ı') {
			// Turkish dotless I/ı stay a distinct letter from dotted i.
			emit(offset, sourceRune, 'ı')
			sourceRune++
			continue
		}
		if turkish && (r == 'İ' || r == 'i') {
			emit(offset, sourceRune, 'i')
			sourceRune++
			continue
		}

		if unicode.Is(unicode.Mn, r) {
			// Combining mark (for example an umlaut after NFD-style input):
			// accents are ignored and must not occupy folded positions.
			sourceRune++
			continue
		}
		if swedish && (lr == 'å' || lr == 'ä' || lr == 'ö') {
			emit(offset, sourceRune, lr)
			sourceRune++
			continue
		}
		if mapped, ok := fold[r]; ok {
			emit(offset, sourceRune, mapped)
			sourceRune++
			continue
		}
		if mapped, ok := fold[lr]; ok {
			// Plain ASCII capitals whose lowercase form itself needs accent
			// folding reach this branch.
			emit(offset, sourceRune, mapped)
			sourceRune++
			continue
		}
		emit(offset, sourceRune, lr)
		sourceRune++
	}
	return b.String(), byteIdx, runeIdx
}

// expand returns the folded rune expansion for ligatures and special
// consonants. Swedish å/ä/ö are returned as-is so they keep independent
// collation weights.
func expand(r rune, swedish bool) []rune {
	if swedish && (r == 'å' || r == 'ä' || r == 'ö' ||
		r == 'Å' || r == 'Ä' || r == 'Ö') {
		return []rune{unicode.ToLower(r)}
	}
	if out, ok := multi[r]; ok {
		return []rune(out)
	}
	return nil
}

// Fold returns only the folded string.
func Fold(locale, s string) string {
	folded, _, _ := FoldIndex(locale, s)
	return folded
}
