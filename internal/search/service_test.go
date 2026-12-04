package search

import "testing"

func ids(resp Response) []int {
	var out []int
	for _, g := range resp.Groups {
		for _, it := range g.Items {
			out = append(out, it.ID)
		}
	}
	return out
}

func groupLabels(resp Response) []string {
	var out []string
	for _, g := range resp.Groups {
		out = append(out, g.Label)
	}
	return out
}

func TestFullLocaleOrders(t *testing.T) {
	want := map[string][]int{
		"en": {11, 17, 16, 2, 4, 8, 10, 12, 3, 7, 18, 1, 13, 14, 6, 15, 9, 5},
		"de": {11, 17, 16, 2, 4, 8, 10, 12, 3, 7, 18, 1, 13, 14, 6, 15, 9, 5},
		"tr": {11, 17, 16, 2, 4, 8, 10, 12, 7, 3, 18, 1, 13, 14, 6, 15, 9, 5},
		"sv": {11, 16, 8, 10, 12, 3, 7, 18, 1, 13, 14, 9, 5, 17, 4, 2, 6, 15},
	}
	for locale, expected := range want {
		got := ids(Run(locale, ""))
		if len(got) != len(expected) {
			t.Fatalf("%s: got %d rows, want %d", locale, len(got), len(expected))
		}
		for i := range got {
			if got[i] != expected[i] {
				t.Fatalf("%s order = %v, want %v", locale, got, expected)
			}
		}
	}
}

func TestStableOrderForCaseAccentDuplicates(t *testing.T) {
	got := ids(Run("en", ""))
	pos := map[int]int{}
	for i, id := range got {
		pos[id] = i
	}
	// Directory order 1, 13, 14 must be preserved because their folded names
	// compare equal.
	if !(pos[1] < pos[13] && pos[13] < pos[14]) {
		t.Fatalf("duplicate stable order violated: %v", got)
	}
}

func TestTurkishGroupsSeparateDotlessAndDottedI(t *testing.T) {
	labels := groupLabels(Run("tr", ""))
	seen := map[string]bool{}
	for _, l := range labels {
		if seen[l] {
			t.Fatalf("group label %s appears twice: %v", l, labels)
		}
		seen[l] = true
	}
	if !seen["I"] || !seen["İ"] {
		t.Fatalf("tr must contain separate I and İ groups: %v", labels)
	}
}

func TestSwedishGroupsAtTail(t *testing.T) {
	labels := groupLabels(Run("sv", ""))
	tail := labels[len(labels)-3:]
	want := []string{"Å", "Ä", "Ö"}
	for i := range tail {
		if tail[i] != want[i] {
			t.Fatalf("sv tail groups = %v, want %v (all=%v)", tail, want, labels)
		}
	}
}

func TestHighlightMapsToOriginal(t *testing.T) {
	resp := Run("en", "muller")
	var hit *Item
	for _, g := range resp.Groups {
		for i := range g.Items {
			it := &g.Items[i]
			if it.ID == 1 {
				hit = it
			}
		}
	}
	if hit == nil || len(hit.Highlights) != 1 {
		t.Fatalf("expected one highlight on id 1, got %+v", hit)
	}
	h := hit.Highlights[0]
	if h.Text != "Müller" {
		t.Fatalf("highlight text = %q, want Müller", h.Text)
	}
	if hit.Name[h.StartByte:h.EndByte] != "Müller" {
		t.Fatalf("byte range does not slice original correctly")
	}
	if h.StartRune != 0 || h.EndRune != 6 {
		t.Fatalf("rune range = [%d,%d), want [0,6)", h.StartRune, h.EndRune)
	}
	// The folded match "muller" is 6 runes but only 6 original bytes up to
	// the r because ü occupies two bytes.
	if h.StartByte != 0 || h.EndByte != 7 {
		t.Fatalf("byte range = [%d,%d), want [0,7)", h.StartByte, h.EndByte)
	}
}

func TestLigatureHighlight(t *testing.T) {
	resp := Run("en", "ae")
	for _, g := range resp.Groups {
		for _, it := range g.Items {
			if it.ID == 11 && it.Highlights[0].Text != "Æ" {
				t.Fatalf("ligature highlight = %q, want Æ", it.Highlights[0].Text)
			}
		}
	}
}

func TestEszettHighlight(t *testing.T) {
	resp := Run("en", "ss")
	found := false
	for _, g := range resp.Groups {
		for _, it := range g.Items {
			if it.ID == 12 {
				found = true
				if it.Highlights[0].Text != "ß" {
					t.Fatalf("ß highlight = %q, want ß", it.Highlights[0].Text)
				}
			}
		}
	}
	if !found {
		t.Fatal("Größe & Co should match ss query")
	}
}

func TestTurkishSearchDistinguishesI(t *testing.T) {
	// Unambiguous word-prefix queries prove ı and i never compare equal:
	// "ıs" only matches the dotless-ı word Işık, "is" only matches İstanbul.
	dotless := Run("tr", "ıs")
	if dotless.MatchedEntries != 1 || dotless.Groups[0].Items[0].ID != 7 {
		t.Fatalf("tr 'ıs' must match only Işık (id 7), got %d", dotless.MatchedEntries)
	}
	dotted := Run("tr", "is")
	if dotted.MatchedEntries != 1 || dotted.Groups[0].Items[0].ID != 3 {
		t.Fatalf("tr 'is' must match only İstanbul Cafe (id 3), got %d", dotted.MatchedEntries)
	}
}

func TestEmptyQueryReturnsAllWithoutHighlights(t *testing.T) {
	resp := Run("sv", "")
	if resp.MatchedEntries != resp.TotalEntries {
		t.Fatal("empty query must return all entries")
	}
	for _, g := range resp.Groups {
		for _, it := range g.Items {
			if len(it.Highlights) != 0 {
				t.Fatal("empty query must produce no highlights")
			}
		}
	}
}

func TestFallbackReportedInResponse(t *testing.T) {
	resp := Run("ja-JP", "")
	if resp.ResolvedLocale != "en" {
		t.Fatalf("ja-JP must resolve to en, got %s", resp.ResolvedLocale)
	}
	if resp.FallbackRule == "" || resp.BoundaryRule == "" {
		t.Fatal("fallback and boundary explanations must be present")
	}
	resp2 := Run("de-AT", "")
	if resp2.ResolvedLocale != "de" {
		t.Fatalf("de-AT must resolve to de, got %s", resp2.ResolvedLocale)
	}
}
