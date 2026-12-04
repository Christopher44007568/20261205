package compare

import (
	"fmt"
	"sort"
)

// SchemaVersion is bumped only on breaking response-shape changes.
const SchemaVersion = 1

const defaultLengthWarnPct = 30

// Run executes a full comparison. entryID identifies the compare request so
// every produced diff carries a traceable Source. Bundle ordering never
// affects alignment: resource keys are joined via maps.
func Run(req Request, entryID string) (Response, error) {
	if len(req.Locales) < 3 || len(req.Locales) > 5 {
		return Response{}, fmt.Errorf("compare: require 3 to 5 locales, got %d", len(req.Locales))
	}
	baseIdx := -1
	localeNames := make([]string, len(req.Locales))
	for i, bundle := range req.Locales {
		if bundle.Locale == "" {
			return Response{}, fmt.Errorf("compare: locale at index %d has empty locale code", i)
		}
		localeNames[i] = bundle.Locale
		if bundle.Locale == req.BaseLocale {
			baseIdx = i
		}
	}
	if baseIdx < 0 {
		return Response{}, fmt.Errorf("compare: base locale %q not found among locales", req.BaseLocale)
	}

	warnPct := req.LengthWarnPct
	if warnPct <= 0 {
		warnPct = defaultLengthWarnPct
	}
	hidden := map[string]bool{}
	for _, code := range req.HiddenLocales {
		hidden[code] = true
	}

	keys := sortedUnionKeys(req.Locales)
	base := req.Locales[baseIdx]

	rows := make([]Row, 0, len(keys))
	stats := make([]LocaleStat, len(req.Locales))
	for i, bundle := range req.Locales {
		stats[i] = LocaleStat{Locale: bundle.Locale, Name: bundle.Name, RTL: bundle.RTL,
			Hidden: hidden[bundle.Locale], Complete: true}
	}
	totalDiffs := 0

	for _, key := range keys {
		baseValue, basePresent := base.Items[key]
		row := Row{Key: key, Entries: make([]EntryView, len(req.Locales))}
		baseVars := VariableCounts(baseValue)

		for i, bundle := range req.Locales {
			value, present := bundle.Items[key]
			view := EntryView{
				Key:     key,
				Locale:  bundle.Locale,
				Value:   value,
				Present: present,
				IsBase:  i == baseIdx,
				RTL:     bundle.RTL,
				Length:  len([]rune(value)),
			}
			if basePresent {
				view.BaseLength = len([]rune(baseValue))
				if view.Length > 0 {
					view.DeltaPct = pctDelta(view.Length, view.BaseLength)
				}
			}

			if i != baseIdx {
				src := Source{Entry: entryID, ResourceKey: key, Locale: bundle.Locale, Origin: "compare"}
				if !present {
					view.Diffs = append(view.Diffs, Diff{
						Type: "missing-key", Locale: bundle.Locale,
						Message: fmt.Sprintf("locale %q has no resource key %q", bundle.Locale, key),
					})
					view.DiffSources = append(view.DiffSources, src)
					stats[i].MissingKeys++
					stats[i].Complete = false
				} else if value == "" {
					view.Diffs = append(view.Diffs, Diff{
						Type: "missing-translation", Locale: bundle.Locale,
						Message: fmt.Sprintf("locale %q leaves key %q untranslated", bundle.Locale, key),
					})
					view.DiffSources = append(view.DiffSources, src)
					stats[i].MissingKeys++
					stats[i].Complete = false
				} else {
					view.Spans = append(view.Spans, variableSpans(value)...)
					view.Spans = append(view.Spans, termSpans(value, req.Terms, bundle.Locale)...)
					view.Spans = appendDiffsForValue(&view, baseValue, baseVars, basePresent,
						req.Terms, warnPct, src, &stats[i])
				}
			} else {
				view.Spans = append(view.Spans, variableSpans(baseValue)...)
				view.Spans = append(view.Spans, termSpans(baseValue, req.Terms, bundle.Locale)...)
			}

			sort.Slice(view.Spans, func(a, b int) bool { return view.Spans[a].Start < view.Spans[b].Start })
			stats[i].DiffCount += len(view.Diffs)
			totalDiffs += len(view.Diffs)
			row.Entries[i] = view
		}
		rows = append(rows, row)
	}

	return Response{
		SchemaVersion: SchemaVersion,
		BaseLocale:    req.BaseLocale,
		Locales:       localeNames,
		HiddenLocales: req.HiddenLocales,
		Rows:          rows,
		Stats:         stats,
		TotalDiffs:    totalDiffs,
	}, nil
}

func appendDiffsForValue(view *EntryView, baseValue string, baseVars map[string]int,
	basePresent bool, terms []Term, warnPct int, src Source, stat *LocaleStat) []Span {
	targetVars := VariableCounts(view.Value)

	if basePresent {
		for token, baseCount := range baseVars {
			if targetVars[token] < baseCount {
				view.Diffs = append(view.Diffs, Diff{
					Type: "variable", Locale: view.Locale, Token: token, BaseToken: token,
					Message: fmt.Sprintf("missing variable %s (base has %d, locale has %d)",
						token, baseCount, targetVars[token]),
				})
				view.DiffSources = append(view.DiffSources, src)
				stat.VariableDiffs++
			}
		}
		for token, count := range targetVars {
			if baseVars[token] < count {
				view.Diffs = append(view.Diffs, Diff{
					Type: "extra-variable", Locale: view.Locale, Token: token, BaseToken: token,
					Message: fmt.Sprintf("extra variable %s (base has %d, locale has %d)",
						token, baseVars[token], count),
				})
				view.DiffSources = append(view.DiffSources, src)
				stat.VariableDiffs++
			}
		}
	}

	for _, term := range terms {
		expected, ok := term.Translations[view.Locale]
		if !ok || expected == "" {
			continue
		}
		if !containsFold(view.Value, expected, term.CaseSensitive) {
			view.Diffs = append(view.Diffs, Diff{
				Type: "term", Locale: view.Locale, Token: expected, BaseToken: term.Source,
				Message: fmt.Sprintf("glossary term %q should render as %q", term.Source, expected),
			})
			view.DiffSources = append(view.DiffSources, src)
			stat.TermDiffs++
			view.Spans = append(view.Spans, Span{Kind: "term-missing", Token: term.Source})
		}
	}

	if basePresent && view.BaseLength > 0 && absDelta(view.DeltaPct) > warnPct {
		view.Diffs = append(view.Diffs, Diff{
			Type: "length", Locale: view.Locale, Length: view.Length,
			BaseLength: view.BaseLength, DeltaPct: view.DeltaPct,
			Message: fmt.Sprintf("length %d vs base %d (%+d%%)",
				view.Length, view.BaseLength, view.DeltaPct),
		})
		view.DiffSources = append(view.DiffSources, src)
		stat.LengthDiffs++
	}
	return view.Spans
}

func sortedUnionKeys(bundles []Bundle) []string {
	seen := map[string]struct{}{}
	for _, bundle := range bundles {
		for key := range bundle.Items {
			seen[key] = struct{}{}
		}
	}
	keys := make([]string, 0, len(seen))
	for key := range seen {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func pctDelta(length, baseLength int) int {
	return (length - baseLength) * 100 / baseLength
}

func absDelta(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
