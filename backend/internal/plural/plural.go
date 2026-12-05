// Package plural implements the CLDR plural-rule subset used by the
// localized accessibility announcer (English, Simplified Chinese, Polish).
package plural

import (
	"strconv"
	"strings"
)

// Category is a CLDR plural category.
type Category string

const (
	One   Category = "one"
	Two   Category = "two"
	Few   Category = "few"
	Many  Category = "many"
	Other Category = "other"
)

// operands holds the CLDR plural operands derived from a numeric literal.
type operands struct {
	n float64 // absolute value of the number
	i int64   // integer digits
	v int     // number of visible fraction digits (0 for integers)
}

func parseOperands(s string) operands {
	s = strings.TrimSpace(s)
	neg := false
	if strings.HasPrefix(s, "-") || strings.HasPrefix(s, "+") {
		neg = strings.HasPrefix(s, "-")
		s = s[1:]
	}
	parts := strings.SplitN(s, ".", 2)
	intPart := parts[0]
	if intPart == "" {
		intPart = "0"
	}
	i, _ := strconv.ParseInt(intPart, 10, 64)
	v := 0
	if len(parts) == 2 {
		v = len(parts[1])
	}
	n, _ := strconv.ParseFloat(s, 64)
	if neg {
		n = -n
	}
	if n < 0 {
		n = -n
	}
	return operands{n: n, i: i, v: v}
}

// Rule maps a locale to its CLDR plural-rule function.
type Rule func(o operands) Category

var rules = map[string]Rule{
	"en": english,
	"zh": chinese,
	"pl": polish,
}

// Supported reports whether the locale has a registered plural rule.
func Supported(locale string) bool {
	_, ok := rules[locale]
	return ok
}

// Select returns the CLDR plural category for value in locale.
func Select(locale, value string) Category {
	rule, ok := rules[locale]
	if !ok {
		rule = otherOnly
	}
	return rule(parseOperands(value))
}

func otherOnly(operands) Category { return Other }

// English: one — i = 1 and v = 0; otherwise other.
func english(o operands) Category {
	if o.v == 0 && o.i == 1 {
		return One
	}
	return Other
}

// Chinese has no plural distinctions: everything is "other".
func chinese(operands) Category { return Other }

// Polish:
//
//	one   — i = 1 and v = 0
//	few   — v = 0 and i % 10 in 2..4 and i % 100 not in 12..14
//	many  — v = 0 and (i % 10 in 0,1,5..9 or i % 100 in 12..14)
//	other — non-integer values.
func polish(o operands) Category {
	if o.v != 0 {
		return Other
	}
	if o.i == 1 {
		return One
	}
	mod10 := o.i % 10
	mod100 := o.i % 100
	if mod10 >= 2 && mod10 <= 4 && !(mod100 >= 12 && mod100 <= 14) {
		return Few
	}
	return Many
}
