package number

import (
	"errors"
	"fmt"
)

// GroupPattern describes how integer digits are grouped from the right.
type GroupPattern struct {
	// Primary is the size of the rightmost group, e.g. 3.
	Primary int
	// Secondary is the size of every group to its left. A value of 0 means the
	// primary size is repeated (e.g. the common 3,3,3 pattern).
	Secondary int
}

// Locale captures the punctuation and grouping rules of one region.
type Locale struct {
	ID string
	// GroupSeps lists accepted group separators. The first entry is used for
	// formatting; the rest are accepted aliases (e.g. narrow no-break space).
	GroupSeps    []string
	DecimalSep   string
	MinusSigns   []string
	PlusSigns    []string
	PercentSigns []string
	Group        GroupPattern
}

// FormatGroupSep returns the separator used when formatting output.
func (l Locale) FormatGroupSep() string {
	if len(l.GroupSeps) == 0 {
		return ""
	}
	return l.GroupSeps[0]
}

var registry = map[string]Locale{}

// Register adds or replaces a locale definition.
func Register(l Locale) error {
	if l.ID == "" {
		return errors.New("number: locale id is empty")
	}
	if l.DecimalSep == "" {
		return fmt.Errorf("number: locale %q has no decimal separator", l.ID)
	}
	for _, sep := range l.GroupSeps {
		if sep == l.DecimalSep {
			return fmt.Errorf("number: locale %q reuses %q as group and decimal separator", l.ID, sep)
		}
	}
	registry[l.ID] = l
	return nil
}

// Lookup returns a registered locale.
func Lookup(id string) (Locale, error) {
	l, ok := registry[id]
	if !ok {
		return Locale{}, fmt.Errorf("number: unknown locale %q", id)
	}
	return l, nil
}

// LocaleIDs returns all registered locale identifiers, sorted for stability.
func LocaleIDs() []string {
	ids := make([]string, 0, len(registry))
	for id := range registry {
		ids = append(ids, id)
	}
	// Simple insertion sort keeps the output deterministic without sort import
	// churn; the registry is tiny.
	for i := 1; i < len(ids); i++ {
		for j := i; j > 0 && ids[j-1] > ids[j]; j-- {
			ids[j-1], ids[j] = ids[j], ids[j-1]
		}
	}
	return ids
}

const (
	narrowNoBreakSpace = "\u202f"
	noBreakSpace       = "\u00a0"
	unicodeMinus       = "\u2212"
)

func init() {
	mustRegister := func(l Locale) {
		if err := Register(l); err != nil {
			panic(err)
		}
	}

	// 1,234,567.89
	mustRegister(Locale{
		ID:           "en-US",
		GroupSeps:    []string{","},
		DecimalSep:   ".",
		MinusSigns:   []string{"-", unicodeMinus},
		PlusSigns:    []string{"+"},
		PercentSigns: []string{"%"},
		Group:        GroupPattern{Primary: 3},
	})

	// 1.234.567,89
	mustRegister(Locale{
		ID:           "de-DE",
		GroupSeps:    []string{"."},
		DecimalSep:   ",",
		MinusSigns:   []string{"-", unicodeMinus},
		PlusSigns:    []string{"+"},
		PercentSigns: []string{"%"},
		Group:        GroupPattern{Primary: 3},
	})

	// 1 234 567,89 (narrow no-break space is the standard; spaces accepted)
	mustRegister(Locale{
		ID:           "fr-FR",
		GroupSeps:    []string{narrowNoBreakSpace, noBreakSpace, " "},
		DecimalSep:   ",",
		MinusSigns:   []string{"-", unicodeMinus},
		PlusSigns:    []string{"+"},
		PercentSigns: []string{"%"},
		Group:        GroupPattern{Primary: 3},
	})

	// 12,34,567.89 (Indian 3-2-2 grouping)
	mustRegister(Locale{
		ID:           "en-IN",
		GroupSeps:    []string{","},
		DecimalSep:   ".",
		MinusSigns:   []string{"-", unicodeMinus},
		PlusSigns:    []string{"+"},
		PercentSigns: []string{"%"},
		Group:        GroupPattern{Primary: 3, Secondary: 2},
	})

	// 1'234'567.89 (apostrophe grouping)
	mustRegister(Locale{
		ID:           "de-CH",
		GroupSeps:    []string{"'"},
		DecimalSep:   ".",
		MinusSigns:   []string{"-", unicodeMinus},
		PlusSigns:    []string{"+"},
		PercentSigns: []string{"%"},
		Group:        GroupPattern{Primary: 3},
	})
}

// containsToken reports whether s matches one of the multi-rune tokens.
func containsToken(tokens []string, s string) bool {
	for _, token := range tokens {
		if token == s {
			return true
		}
	}
	return false
}

// maxTokenLen returns the longest token size in bytes/runes.
func maxTokenLen(tokens []string) int {
	longest := 0
	for _, token := range tokens {
		if n := len([]rune(token)); n > longest {
			longest = n
		}
	}
	return longest
}
