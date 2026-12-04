package number

import "strings"

// Format renders an exact value using the locale's group and decimal rules.
// It uses no percent sign: the rendered number re-parses to the identical
// internal value, guaranteeing the round trip.
func Format(d Decimal, locale Locale) string {
	canonical := d.String()
	negative := strings.HasPrefix(canonical, "-")
	if negative {
		canonical = canonical[1:]
	}
	parts := strings.SplitN(canonical, ".", 2)
	intDigits := parts[0]
	fracDigits := ""
	if len(parts) == 2 {
		fracDigits = parts[1]
	}

	grouped := applyGroups(intDigits, locale)
	var body string
	if fracDigits != "" {
		body = grouped + locale.DecimalSep + fracDigits
	} else {
		body = grouped
	}
	if negative {
		return locale.MinusSigns[0] + body
	}
	return body
}

// applyGroups inserts group separators from the right per the locale pattern.
func applyGroups(digits string, locale Locale) string {
	if len(locale.GroupSeps) == 0 || len(digits) <= locale.Group.Primary {
		return digits
	}
	sep := locale.FormatGroupSep()
	var groups []string
	runes := []rune(digits)

	// Rightmost (primary) group.
	cut := len(runes) - locale.Group.Primary
	groups = append(groups, string(runes[cut:]))
	runes = runes[:cut]

	secondary := locale.Group.Secondary
	if secondary == 0 {
		secondary = locale.Group.Primary
	}
	for len(runes) > secondary {
		cut = len(runes) - secondary
		groups = append(groups, string(runes[cut:]))
		runes = runes[:cut]
	}
	if len(runes) > 0 {
		groups = append(groups, string(runes))
	}

	// Reverse so the leftmost group comes first.
	for left, right := 0, len(groups)-1; left < right; left, right = left+1, right-1 {
		groups[left], groups[right] = groups[right], groups[left]
	}
	return strings.Join(groups, sep)
}

// Candidate is the same raw input interpreted under another locale.
type Candidate struct {
	LocaleID  string      `json:"locale_id"`
	OK        bool        `json:"ok"`
	Value     Decimal     `json:"value"`
	Formatted string      `json:"formatted"`
	Error     *ParseError `json:"error,omitempty"`
}

// Evaluate keeps the user's raw input and re-interprets it for every registered
// locale, so switching locale surfaces new candidates without mutating input.
func Evaluate(raw, activeLocaleID string, localeIDs ...string) (active *Result, candidates []Candidate, err error) {
	if _, lookupErr := Lookup(activeLocaleID); lookupErr != nil {
		return nil, nil, parseError(ErrUnknownLocale, raw, lookupErr.Error())
	}
	ids := localeIDs
	if len(ids) == 0 {
		ids = LocaleIDs()
	}
	candidates = make([]Candidate, 0, len(ids))
	for _, id := range ids {
		result, _ := Parse(raw, id)
		if id == activeLocaleID {
			active = result
		}
		candidates = append(candidates, Candidate{
			LocaleID:  id,
			OK:        result.OK,
			Value:     result.Value,
			Formatted: result.Formatted,
			Error:     result.Error,
		})
	}
	if active == nil {
		active, _ = Parse(raw, activeLocaleID)
	}
	return active, candidates, nil
}

// RoundTrip parses and re-formats, then proves the re-formatted string maps to
// the same internal value. It returns both strings and the equality flag.
func RoundTrip(raw, localeID string) (result *Result, reParsed Decimal, stable bool, err error) {
	result, err = Parse(raw, localeID)
	if err != nil || !result.OK {
		return result, Decimal{}, false, err
	}
	again, perr := Parse(result.Formatted, localeID)
	if perr != nil {
		return result, Decimal{}, false, perr
	}
	return result, again.Value, result.Value.Equal(again.Value), nil
}
