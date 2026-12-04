// Package search wires locale-aware folding, matching, stable sorting and
// grouping into one local service used by the HTTP simulator.
package search

import (
	"sort"
	"unicode/utf8"

	"linguasort/internal/collation"
	"linguasort/internal/data"
)

// Highlight is one match range expressed against the ORIGINAL string, both in
// byte offsets and rune offsets, so any UI layer can slice it correctly.
type Highlight struct {
	StartByte int    `json:"startByte"`
	EndByte   int    `json:"endByte"`
	StartRune int    `json:"startRune"`
	EndRune   int    `json:"endRune"`
	Text      string `json:"text"`
}

// Item is a matched directory entry with its derived match metadata.
type Item struct {
	data.Entry
	FoldedName string      `json:"foldedName"`
	Highlights []Highlight `json:"highlights"`
	OrigOrder  int         `json:"origOrder"`
}

// Group is a contiguous run of items sharing a first-letter group key.
type Group struct {
	Key            string `json:"key"`
	Label          string `json:"label"`
	BoundaryReason string `json:"boundaryReason"`
	Items          []Item `json:"items"`
}

// Response is the full simulator payload.
type Response struct {
	RequestedLocale string  `json:"requestedLocale"`
	ResolvedLocale  string  `json:"resolvedLocale"`
	FallbackRule    string  `json:"fallbackRule"`
	Query           string  `json:"query"`
	BoundaryRule    string  `json:"boundaryRule"`
	TotalEntries    int     `json:"totalEntries"`
	MatchedEntries  int     `json:"matchedEntries"`
	Groups          []Group `json:"groups"`
}

// runeIndexAll returns every starting rune index where needle occurs in hay.
func runeIndexAll(haystack, needle []rune) []int {
	var out []int
	if len(needle) == 0 {
		return out
	}
	for start := 0; start+len(needle) <= len(haystack); start++ {
		match := true
		for k := range needle {
			if haystack[start+k] != needle[k] {
				match = false
				break
			}
		}
		if match {
			out = append(out, start)
		}
	}
	return out
}

// Run performs a fully local locale-aware search/sort/group operation.
func Run(requestedLocale, query string) Response {
	resolved, fallbackRule := collation.Fallback(requestedLocale)
	foldedQuery := collation.Fold(resolved, query)

	type matched struct {
		item   Item
		folded string
		order  int
	}
	var rows []matched

	for i, entry := range data.Entries {
		folded, byteIdx, runeIdx := collation.FoldIndex(resolved, entry.Name)
		foldedRunes := []rune(folded)
		queryRunes := []rune(foldedQuery)
		if foldedQuery != "" && len(runeIndexAll(foldedRunes, queryRunes)) == 0 {
			continue
		}
		item := Item{
			Entry:      entry,
			FoldedName: folded,
			OrigOrder:  i,
		}
		for _, start := range runeIndexAll(foldedRunes, queryRunes) {
			end := start + len(queryRunes)
			origStartByte := byteIdx[start]
			origStartRune := runeIdx[start]
			origEndRune := utf8.RuneCountInString(entry.Name)
			if end < len(runeIdx) {
				origEndRune = runeIdx[end]
			}
			var origEndByte int
			if end < len(byteIdx) {
				origEndByte = byteIdx[end]
			} else {
				origEndByte = len(entry.Name)
			}
			item.Highlights = append(item.Highlights, Highlight{
				StartByte: origStartByte,
				EndByte:   origEndByte,
				StartRune: origStartRune,
				EndRune:   origEndRune,
				Text:      entry.Name[origStartByte:origEndByte],
			})
		}
		rows = append(rows, matched{item: item, folded: folded, order: i})
	}

	// Stable sort: collation-equal names (same accents/case variants) keep
	// their original directory order.
	sort.SliceStable(rows, func(a, b int) bool {
		c := collation.Compare(resolved, rows[a].folded, rows[b].folded)
		if c != 0 {
			return c < 0
		}
		return rows[a].order < rows[b].order
	})

	groups := make([]Group, 0)
	prevKey := ""
	for _, row := range rows {
		key := collation.GroupKey(resolved, row.folded)
		if len(groups) == 0 || key != prevKey {
			reason := "首个分组：从排序后列表的起始位置开始，键为 " +
				collation.GroupLabel(resolved, key) + "。"
			if prevKey != "" {
				reason = "分组边界：首字母由 " +
					collation.GroupLabel(resolved, prevKey) + " 变为 " +
					collation.GroupLabel(resolved, key) + "，此处开启新分组。"
			}
			groups = append(groups, Group{
				Key:            key,
				Label:          collation.GroupLabel(resolved, key),
				BoundaryReason: reason,
			})
			prevKey = key
		}
		groups[len(groups)-1].Items = append(groups[len(groups)-1].Items, row.item)
	}

	matchedCount := 0
	for _, g := range groups {
		matchedCount += len(g.Items)
	}
	return Response{
		RequestedLocale: requestedLocale,
		ResolvedLocale:  resolved,
		FallbackRule:    fallbackRule,
		Query:           query,
		BoundaryRule:    collation.BoundaryRule(resolved),
		TotalEntries:    len(data.Entries),
		MatchedEntries:  matchedCount,
		Groups:          groups,
	}
}
