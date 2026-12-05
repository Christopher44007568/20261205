package fallback

import (
	"strings"
	"testing"

	"fontfallback/internal/manifest"
)

func testBundle(t *testing.T) *manifest.Bundle {
	t.Helper()
	bundle, err := manifest.Load("../../data")
	if err != nil {
		t.Fatalf("load test bundle: %v", err)
	}
	return bundle
}

func findLanguage(t *testing.T, data *Data, id string) LanguageResult {
	t.Helper()
	for _, language := range data.Languages {
		if language.LanguageID == id {
			return language
		}
	}
	t.Fatalf("language %q not found in %d results", id, data.LanguageCount)
	return LanguageResult{}
}

func TestAnalyzeUsesObservableCmapEvidence(t *testing.T) {
	analyzer := NewAnalyzer(testBundle(t))
	data, err := analyzer.Analyze(AnalyzeRequest{ClientRequestID: "test-all"})
	if err != nil {
		t.Fatalf("analyze all: %v", err)
	}
	if data.LanguageCount != len(data.Languages) || len(data.Languages) != 9 {
		t.Fatalf("LanguageCount=%d languages=%d want 9", data.LanguageCount, len(data.Languages))
	}

	english := findLanguage(t, data, "en")
	if english.Summary.RiskLevel != RiskCovered || english.Summary.PrimaryCoveredRunes != english.Summary.TotalRunes {
		t.Fatalf("english should be primary-covered: %+v", english.Summary)
	}
	if english.Glyphs[0].Resolved.FontID != "dejavu-sans" || english.Glyphs[0].Resolved.GlyphID == 0 {
		t.Fatalf("unexpected English resolution: %+v", english.Glyphs[0].Resolved)
	}

	korean := findLanguage(t, data, "ko")
	if korean.Summary.RiskLevel != RiskMissing || korean.Summary.DistinctMissing == 0 {
		t.Fatalf("Korean should report verified missing evidence: %+v", korean.Summary)
	}
	for _, group := range korean.MissingEvidence {
		if group.Status != StatusMissing || len(group.Checks) != len(korean.EffectiveIDs) {
			t.Fatalf("missing group must include every chain check: %+v", group)
		}
		for _, check := range group.Checks {
			if !check.Readable || check.Evidence.Covered {
				t.Fatalf("Korean missing group has unexpected covered/unreadable check: %+v", check)
			}
		}
	}

	symbols := findLanguage(t, data, "symbols")
	var keyGroup *EvidenceGroup
	for i := range symbols.MissingEvidence {
		if symbols.MissingEvidence[i].Codepoint == "U+1F524" {
			keyGroup = &symbols.MissingEvidence[i]
		}
	}
	if keyGroup == nil {
		t.Fatalf("U+1F524 missing group not found: %+v", symbols.MissingEvidence)
	}
	if keyGroup.Char != "🔤" {
		t.Fatalf("unexpected char for U+1F524: %q", keyGroup.Char)
	}

	failure := findLanguage(t, data, "load-failure")
	if failure.Summary.RiskLevel != RiskUnverified {
		t.Fatalf("broken-only chain must be unverified, not guessed missing: %+v", failure.Summary)
	}
	if len(failure.UnverifiedEvidence) == 0 {
		t.Fatal("expected unverified evidence groups for broken font")
	}
	if len(failure.Candidates) != 1 || failure.Candidates[0].Loaded || !strings.Contains(failure.Candidates[0].Name, "缺失示例字体") {
		t.Fatalf("original broken font context must be retained: %+v", failure.Candidates)
	}
	if failure.TextUsed == "" || !strings.Contains(failure.TextUsed, "Font fallback context") {
		t.Fatalf("test string context must be retained: %q", failure.TextUsed)
	}
}

func TestReplacementRecomputesOnlyRequestedLanguageAndLayoutDiff(t *testing.T) {
	analyzer := NewAnalyzer(testBundle(t))
	req := AnalyzeRequest{
		LanguageIDs:   []string{"en"},
		Assignments:   map[string]string{"en": "dejavu-mono"},
		TextOverrides: map[string]string{"en": "The quick brown fox jumps over the lazy dog. 0123456789 — café résumé · layout width."},
		Options:       Options{FontSizePx: 18, ContainerWidthPx: 520, LineHeight: 1.5},
	}
	data, err := analyzer.Analyze(req)
	if err != nil {
		t.Fatalf("targeted analyze: %v", err)
	}
	if len(data.Languages) != 1 || data.Languages[0].LanguageID != "en" {
		t.Fatalf("only en should be recomputed: %+v", data.Languages)
	}
	result := data.Languages[0]
	if result.EffectiveIDs[0] != "dejavu-mono" {
		t.Fatalf("effective chain should start with replacement: %v", result.EffectiveIDs)
	}
	if result.CurrentLayout.AdvanceWidthPx <= result.BaselineLayout.AdvanceWidthPx {
		t.Fatalf("mono replacement should change advance width: base=%f current=%f diff=%+v",
			result.BaselineLayout.AdvanceWidthPx, result.CurrentLayout.AdvanceWidthPx, result.LayoutDiff)
	}
	if !result.LayoutDiff.WidthChanged || result.LayoutDiff.WidthDeltaPercent < 10 {
		t.Fatalf("expected measurable width delta >10%%: %+v", result.LayoutDiff)
	}
	if !strings.Contains(result.TextUsed, "The quick brown fox") || result.TextSource != "user-override" {
		t.Fatalf("edited text must be used and reported: %q source=%s", result.TextUsed, result.TextSource)
	}
}

func TestAnalyzeRejectsUnknownScope(t *testing.T) {
	analyzer := NewAnalyzer(testBundle(t))
	if _, err := analyzer.Analyze(AnalyzeRequest{LanguageIDs: []string{"nope"}}); err == nil {
		t.Fatal("expected unknown language error")
	}
	if _, err := analyzer.Analyze(AnalyzeRequest{Assignments: map[string]string{"en": "nope"}}); err == nil {
		t.Fatal("expected unknown replacement font error")
	}
}

func TestEffectiveChainMovesOverrideToFrontWithoutDuplicates(t *testing.T) {
	chain := EffectiveChain([]string{"a", "b", "c"}, "b")
	want := []string{"b", "a", "c"}
	if len(chain) != len(want) {
		t.Fatalf("chain=%v want %v", chain, want)
	}
	for i := range want {
		if chain[i] != want[i] {
			t.Fatalf("chain=%v want %v", chain, want)
		}
	}
}
