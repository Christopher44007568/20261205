package compare

import (
	"regexp"
	"sort"
	"strings"
)

var (
	reMustache = regexp.MustCompile(`\{\{\s*[A-Za-z0-9_.]+\s*\}\}`)
	reDollar   = regexp.MustCompile(`\$\{\s*[A-Za-z0-9_.]+\s*\}`)
	reBrace    = regexp.MustCompile(`\{\s*[A-Za-z0-9_.]+\s*\}`)
	rePrintf   = regexp.MustCompile(`%[0-9]+\$?[sd@]|%[sd@]`)
)

// normalizeVariable maps every supported placeholder syntax to a canonical
// token so that {name}, ${name} and {{name}} compare equal, and printf
// positional indices (%1$s vs %2$s) collapse to the format family.
func normalizeVariable(raw string) string {
	token := strings.TrimSpace(raw)
	switch {
	case strings.HasPrefix(token, "{{"):
		return strings.TrimSpace(token[2 : len(token)-2])
	case strings.HasPrefix(token, "${"):
		return strings.TrimSpace(token[2 : len(token)-1])
	case strings.HasPrefix(token, "{"):
		return strings.TrimSpace(token[1 : len(token)-1])
	case strings.HasPrefix(token, "%"):
		// %1$s -> %s, %2$d -> %d, %@ stays %@
		if i := strings.Index(token, "$"); i >= 0 {
			return "%" + token[i+1:]
		}
		return token
	default:
		return token
	}
}

// VariableCounts returns a multiset of canonical variable names in value.
func VariableCounts(value string) map[string]int {
	counts := map[string]int{}
	for _, match := range allVariableMatches(value) {
		counts[normalizeVariable(match.token)]++
	}
	return counts
}

type varMatch struct {
	start int
	end   int
	token string
}

// allVariableMatches collects placeholders without overlap. Mustache and
// dollar forms are matched before the generic brace form.
func allVariableMatches(value string) []varMatch {
	matches := []varMatch{}
	occupied := map[int]bool{}
	add := func(re *regexp.Regexp) {
		for _, loc := range re.FindAllStringIndex(value, -1) {
			if occupied[loc[0]] || occupied[loc[1]-1] {
				continue
			}
			for i := loc[0]; i < loc[1]; i++ {
				occupied[i] = true
			}
			matches = append(matches, varMatch{loc[0], loc[1], value[loc[0]:loc[1]]})
		}
	}
	add(reMustache)
	add(reDollar)
	add(reBrace)
	add(rePrintf)
	sort.Slice(matches, func(i, j int) bool { return matches[i].start < matches[j].start })
	return matches
}

// variableSpans returns highlight spans for every placeholder in value.
func variableSpans(value string) []Span {
	spans := []Span{}
	for _, match := range allVariableMatches(value) {
		spans = append(spans, Span{
			Start: match.start,
			End:   match.end,
			Kind:  "variable",
			Token: normalizeVariable(match.token),
		})
	}
	return spans
}

// termSpans highlights glossary terms that appear in value.
func termSpans(value string, terms []Term, locale string) []Span {
	spans := []Span{}
	occupied := map[int]bool{}
	for _, term := range terms {
		needle := term.Source
		if locale != "" {
			if translated, ok := term.Translations[locale]; ok && translated != "" {
				needle = translated
			}
		}
		if needle == "" {
			continue
		}
		for _, loc := range indexAll(value, needle, term.CaseSensitive) {
			if occupied[loc[0]] || occupied[loc[1]-1] {
				continue
			}
			for i := loc[0]; i < loc[1]; i++ {
				occupied[i] = true
			}
			spans = append(spans, Span{Start: loc[0], End: loc[1], Kind: "term", Token: needle})
		}
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].Start < spans[j].Start })
	return spans
}

func indexAll(value, needle string, caseSensitive bool) [][2]int {
	if needle == "" {
		return nil
	}
	haystack := value
	if !caseSensitive {
		haystack = strings.ToLower(value)
		needle = strings.ToLower(needle)
	}
	out := [][2]int{}
	from := 0
	for {
		idx := strings.Index(haystack[from:], needle)
		if idx < 0 {
			return out
		}
		start := from + idx
		out = append(out, [2]int{start, start + len(needle)})
		from = start + len(needle)
	}
}

// containsFold reports whether value contains needle honoring case flag.
func containsFold(value, needle string, caseSensitive bool) bool {
	if caseSensitive {
		return strings.Contains(value, needle)
	}
	return strings.Contains(strings.ToLower(value), strings.ToLower(needle))
}
