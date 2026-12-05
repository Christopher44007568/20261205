package plural

import (
	"fmt"
	"sort"
)

// AllCategories is the complete set of CLDR cardinal plural categories.
var AllCategories = []string{"zero", "one", "two", "few", "many", "other"}

// CategoryRule is one explicit plural rule of a language. Order is the
// evaluation priority: the first matching rule wins, exactly as CLDR defines.
type CategoryRule struct {
	Category string
	Source   string
	rule     *Rule
}

// Language is a named set of ordered plural rules.
type Language struct {
	Tag      string
	Name     string
	Type     string // "cldr" or "custom"
	Rules    []CategoryRule
	ParseErr error
}

func buildLanguage(tag, name, typ string, raw map[string]string) *Language {
	lang := &Language{Tag: tag, Name: name, Type: typ}
	for _, cat := range AllCategories {
		src, ok := raw[cat]
		if !ok {
			continue
		}
		if src == "" {
			lang.Rules = append(lang.Rules, CategoryRule{Category: cat, Source: ""})
			continue
		}
		r, err := ParseRule(src)
		if err != nil {
			lang.ParseErr = fmt.Errorf("%s/%s: %w", tag, cat, err)
			return lang
		}
		lang.Rules = append(lang.Rules, CategoryRule{
			Category: cat,
			Source:   src,
			rule:     r,
		})
	}
	return lang
}

// rawRules holds cardinal plural rules taken from CLDR 45. The "other"
// category is implicit (it always matches as a fallback) but listing it
// explicitly keeps the rule chain self-describing.
var rawRules = map[string]map[string]string{
	"en": {
		"one":   "i = 1 and v = 0",
		"other": "",
	},
	"fr": {
		"one":   "i = 0 or i = 1",
		"other": "",
	},
	"ja": {
		"other": "",
	},
	"ru": {
		"one":   "v = 0 and i % 10 = 1 and i % 100 != 11",
		"few":   "v = 0 and i % 10 = 2..4 and i % 100 !% 12..14",
		"many":  "v = 0 and i % 10 = 0 or v = 0 and i % 10 = 5..9 or v = 0 and i % 100 = 11..14",
		"other": "",
	},
	"pl": {
		"one":   "i = 1 and v = 0",
		"few":   "v = 0 and i % 10 = 2..4 and i % 100 !% 12..14",
		"many":  "v = 0 and i != 1 and i % 10 = 0..1 or v = 0 and i % 10 = 5..9 or v = 0 and i % 100 = 12..14",
		"other": "",
	},
	"ar": {
		"zero":  "i = 0 and v = 0",
		"one":   "i = 1 and v = 0",
		"two":   "i = 2 and v = 0",
		"few":   "v = 0 and i % 100 = 3..10",
		"many":  "v = 0 and i % 100 = 11..99",
		"other": "",
	},
	"cy": {
		"zero":  "n = 0",
		"one":   "n = 1",
		"two":   "n = 2",
		"few":   "n = 3",
		"many":  "n = 6",
		"other": "",
	},
	"he": {
		"one":   "i = 1 and v = 0",
		"two":   "i = 2 and v = 0",
		"many":  "v = 0 and i != 0 and i % 10 = 0",
		"other": "",
	},
	"is": {
		"one":   "t = 0 and i % 10 = 1 and i % 100 != 11 or t != 0",
		"other": "",
	},
	"hi": {
		"one":   "i = 0 or n = 1",
		"other": "",
	},
}

var languageNames = map[string]string{
	"en": "English",
	"fr": "French",
	"ja": "Japanese",
	"ru": "Russian",
	"pl": "Polish",
	"ar": "Arabic",
	"cy": "Welsh",
	"he": "Hebrew",
	"is": "Icelandic",
	"hi": "Hindi",
}

// BuiltinLanguages returns the CLDR languages bundled with the tool, sorted
// by tag for stable output.
func BuiltinLanguages() []*Language {
	tags := make([]string, 0, len(rawRules))
	for tag := range rawRules {
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	out := make([]*Language, 0, len(tags))
	for _, tag := range tags {
		out = append(out, buildLanguage(tag, languageNames[tag], "cldr", rawRules[tag]))
	}
	return out
}

// LookupLanguage finds a builtin language by tag.
func LookupLanguage(tag string) (*Language, bool) {
	raw, ok := rawRules[tag]
	if !ok {
		return nil, false
	}
	return buildLanguage(tag, languageNames[tag], "cldr", raw), true
}

// CustomLanguage builds a language from caller-supplied rule sources. Rules
// are ordered by AllCategories when present, matching CLDR priority order.
func CustomLanguage(tag, name string, rules map[string]string) (*Language, error) {
	ordered := map[string]string{}
	for _, cat := range AllCategories {
		if src, ok := rules[cat]; ok {
			ordered[cat] = src
		}
	}
	lang := buildLanguage(tag, name, "custom", ordered)
	if lang.ParseErr != nil {
		return nil, lang.ParseErr
	}
	return lang, nil
}

// Categories returns the categories explicitly defined by the language.
func (l *Language) Categories() []string {
	out := make([]string, 0, len(l.Rules))
	for _, r := range l.Rules {
		out = append(out, r.Category)
	}
	return out
}

// RuleFor looks up the parsed rule for a category. An empty "other" fallback
// rule is represented by a nil rule.
func (l *Language) RuleFor(category string) (*Rule, bool) {
	for _, r := range l.Rules {
		if r.Category == category {
			return r.rule, true
		}
	}
	return nil, false
}
