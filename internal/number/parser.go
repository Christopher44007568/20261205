package number

import (
	"strconv"
	"strings"
	"unicode"
)

// Parse interprets raw against the given locale's rules. It never "guesses":
// ambiguous or malformed punctuation yields a typed ParseError.
func Parse(raw string, localeID string) (*Result, error) {
	locale, err := Lookup(localeID)
	if err != nil {
		return &Result{
			OK:       false,
			LocaleID: localeID,
			RawInput: raw,
			Tokens:   []Token{},
			Steps:    []Step{},
			Error:    parseError(ErrUnknownLocale, raw, err.Error()),
		}, parseError(ErrUnknownLocale, raw, err.Error())
	}

	res := &Result{LocaleID: localeID, RawInput: raw, Tokens: []Token{}, Steps: []Step{}}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		res.OK = false
		res.Empty = true
		res.Error = parseError(ErrEmpty, raw, "input is empty; this is distinct from a real zero value")
		return res, res.Error
	}

	tokens, perr := tokenize(trimmed, locale)
	if perr != nil {
		perr.Input = raw
		res.Error = perr
		return res, perr
	}
	res.Tokens = tokens

	negative, percent, perr := validateSignsAndPercent(tokens, locale, raw)
	if perr != nil {
		res.Error = perr
		return res, perr
	}
	res.Negative = negative
	res.IsPercent = percent

	intDigits, fracDigits, perr := validateNumericBody(tokens, locale, raw)
	if perr != nil {
		res.Error = perr
		return res, perr
	}
	res.IntegerDigits = intDigits
	res.FractionDigits = fracDigits

	value, perr := buildValue(negative, percent, intDigits, fracDigits, raw)
	if perr != nil {
		res.Error = perr
		return res, perr
	}
	res.Value = value
	// A normalized zero is never negative even if the user typed "-0".
	res.Negative = negative && !value.IsZero()

	res.addSteps(locale, negative, percent, intDigits, fracDigits)
	res.Formatted = Format(value, locale)
	res.OK = true
	return res, nil
}

// tokenize converts the trimmed input into ordered, classified tokens.
func tokenize(s string, locale Locale) ([]Token, *ParseError) {
	runes := []rune(s)
	tokens := make([]Token, 0, len(runes))
	for i := 0; i < len(runes); {
		r := runes[i]
		if unicode.IsDigit(r) {
			start := i
			for i < len(runes) && unicode.IsDigit(runes[i]) {
				i++
			}
			tokens = append(tokens, Token{Kind: TokenDigit, Value: string(runes[start:i]), Start: start, End: i})
			continue
		}
		token, length, kind, ok := matchSymbol(runes, i, locale)
		if !ok {
			return nil, parseError(ErrInvalidChar, s,
				"unrecognized character "+strconv.QuoteRune(r)+" at position "+itoa(i))
		}
		tokens = append(tokens, Token{Kind: kind, Value: token, Start: i, End: i + length})
		i += length
	}
	return tokens, nil
}

// matchSymbol performs longest-match lookups for the multi-rune punctuation set.
func matchSymbol(runes []rune, pos int, locale Locale) (string, int, TokenKind, bool) {
	remaining := len(runes) - pos
	limit := maxTokenLen(append(append(append([]string{}, locale.GroupSeps...),
		append(locale.MinusSigns, locale.PlusSigns...)...), locale.PercentSigns...))
	if limit > remaining {
		limit = remaining
	}
	for n := limit; n >= 1; n-- {
		candidate := string(runes[pos : pos+n])
		switch {
		case candidate == locale.DecimalSep:
			return candidate, n, TokenDecimal, true
		case containsToken(locale.GroupSeps, candidate):
			return candidate, n, TokenGroup, true
		case containsToken(locale.MinusSigns, candidate) || containsToken(locale.PlusSigns, candidate):
			return candidate, n, TokenSign, true
		case containsToken(locale.PercentSigns, candidate):
			return candidate, n, TokenPercent, true
		}
	}
	return "", 0, "", false
}

// validateSignsAndPercent enforces leading sign and trailing percent placement.
func validateSignsAndPercent(tokens []Token, locale Locale, raw string) (negative bool, percent bool, err *ParseError) {
	signCount := 0
	percentCount := 0
	firstNumeric := -1
	lastNumeric := -1
	for i, token := range tokens {
		switch token.Kind {
		case TokenDigit, TokenDecimal:
			if firstNumeric == -1 {
				firstNumeric = i
			}
			lastNumeric = i
		case TokenSign:
			signCount++
			if containsToken(locale.MinusSigns, token.Value) {
				negative = true
			}
		case TokenPercent:
			percentCount++
		}
	}
	if signCount > 1 {
		return false, false, parseError(ErrDuplicateSign, raw, "more than one sign marker")
	}
	for i, token := range tokens {
		if token.Kind == TokenSign && i != 0 {
			return false, false, parseError(ErrSignPosition, raw,
				"sign is only allowed before the digits")
		}
	}
	if percentCount > 1 {
		return false, false, parseError(ErrMultiplePercent, raw, "more than one percent marker")
	}
	percent = percentCount == 1
	if percent {
		last := tokens[len(tokens)-1]
		if last.Kind != TokenPercent || lastNumeric != len(tokens)-2 {
			return false, false, parseError(ErrPercentPosition, raw,
				"percent marker must be the final symbol")
		}
	}
	return negative, percent, nil
}

// validateNumericBody enforces decimal-separator count, grouping placement and
// the locale's group-size pattern, returning the raw digit runs.
func validateNumericBody(tokens []Token, locale Locale, raw string) (integer, fraction string, err *ParseError) {
	decimalSeen := false
	groupVariant := ""
	groupCount := 0
	body := make([]Token, 0, len(tokens))

	for _, token := range tokens {
		if token.Kind == TokenSign || token.Kind == TokenPercent {
			continue
		}
		body = append(body, token)
	}
	if len(body) == 0 {
		return "", "", parseError(ErrMissingDigits, raw, "no digits present")
	}

	// Reject multiple decimal separators outright; nothing is inferred.
	decimalCount := 0
	for _, token := range body {
		if token.Kind == TokenDecimal {
			decimalCount++
		}
	}
	if decimalCount > 1 {
		return "", "", parseError(ErrMultipleDecimal, raw,
			"decimal separator "+strconv.Quote(locale.DecimalSep)+" appears "+itoa(decimalCount)+" times")
	}

	var integerRuns []string
	var fractionRuns []string
	inFraction := false

	for idx, token := range body {
		last := idx == len(body)-1
		switch token.Kind {
		case TokenDecimal:
			if idx == 0 || last {
				return "", "", parseError(ErrMissingDigits, raw,
					"decimal separator must have digits on both sides")
			}
			decimalSeen = true
			inFraction = true
		case TokenDigit:
			if inFraction {
				fractionRuns = append(fractionRuns, token.Value)
			} else {
				integerRuns = append(integerRuns, token.Value)
			}
		case TokenGroup:
			if inFraction {
				return "", "", parseError(ErrBadGrouping, raw,
					"group separator is not allowed in the fraction part")
			}
			if idx == 0 || last || body[idx-1].Kind != TokenDigit ||
				(idx+1 < len(body) && body[idx+1].Kind != TokenDigit) {
				return "", "", parseError(ErrBadGrouping, raw,
					"group separator must sit between digit groups")
			}
			if groupVariant == "" {
				groupVariant = token.Value
			} else if token.Value != groupVariant {
				return "", "", parseError(ErrMixedGrouping, raw,
					"mixed group separators "+strconv.Quote(groupVariant)+" and "+strconv.Quote(token.Value))
			}
			groupCount++
		}
	}

	integer = strings.Join(integerRuns, "")
	fraction = strings.Join(fractionRuns, "")
	if integer == "" {
		return "", "", parseError(ErrMissingDigits, raw, "no integer digits present")
	}

	if groupCount > 0 {
		if perr := checkGroupSizes(integerRuns, locale, raw); perr != nil {
			return "", "", perr
		}
	}
	_ = decimalSeen
	return integer, fraction, nil
}

// checkGroupSizes validates group widths against the locale pattern.
func checkGroupSizes(runs []string, locale Locale, raw string) *ParseError {
	groupCount := len(runs) // number of digit groups = separators + 1
	secondary := locale.Group.Secondary
	if secondary == 0 {
		secondary = locale.Group.Primary
	}

	// Walk groups right-to-left. j=0 is the rightmost (primary) group; every
	// group further to the left uses the secondary width.
	for j := 0; j < groupCount; j++ {
		run := runs[groupCount-1-j]
		want := locale.Group.Primary
		if j > 0 {
			want = secondary
		}
		if j == groupCount-1 {
			// Leftmost group may be shorter (1..want), never longer or empty.
			if len(run) == 0 || len(run) > want {
				return parseError(ErrBadGrouping, raw,
					"leftmost group has "+itoa(len(run))+" digits, expected 1.."+itoa(want))
			}
			continue
		}
		if len(run) != want {
			return parseError(ErrBadGrouping, raw,
				"group of "+itoa(len(run))+" digits does not match locale pattern")
		}
	}
	return nil
}

func buildValue(negative, percent bool, integer, fraction, raw string) (Decimal, *ParseError) {
	value, err := newDecimal(negative, integer, fraction)
	if err != nil {
		return Decimal{}, parseError(ErrMissingDigits, raw, err.Error())
	}
	if percent {
		value = value.divideBy100()
	}
	return value, nil
}

func (r *Result) addSteps(locale Locale, negative, percent bool, integer, fraction string) {
	order := 1
	add := func(action, detail string) {
		r.Steps = append(r.Steps, Step{Order: order, Action: action, Detail: detail})
		order++
	}
	add("trim", "surrounding whitespace removed")
	if negative {
		add("sign", "negative sign detected; result sign is negative")
	} else {
		add("sign", "no sign or explicit positive sign; result sign is positive")
	}
	add("punctuation",
		"group separator "+strconv.Quote(locale.FormatGroupSep())+
			" removed; decimal separator "+strconv.Quote(locale.DecimalSep)+" marks the fraction")
	add("digits", "integer digits "+integer+" and fraction digits "+fraction)
	if percent {
		add("percent", "percent marker detected; value divided by 100")
	}
	add("value", "canonical internal value is "+r.Value.String())
	add("round_trip", "re-formatted for this locale as "+r.Formatted)
}

func itoa(n int) string {
	return strconv.Itoa(n)
}
