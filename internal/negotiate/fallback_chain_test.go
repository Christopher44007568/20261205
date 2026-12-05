package negotiate

import (
	"reflect"
	"testing"
)

func TestChainLeveledScriptAndRegion(t *testing.T) {
	chain := ChainLeveled(ParseTag("zh-Hant-TW"))
	got := make([]string, 0, len(chain))
	levels := make([]string, 0, len(chain))
	for _, c := range chain {
		got = append(got, c.Tag)
		levels = append(levels, c.Level)
	}
	want := []string{"zh-Hant-TW", "zh-Hant", "zh"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("chain tags = %v, want %v", got, want)
	}
	wantLevels := []string{"exact", "region", "script", "primary"}
	// "zh" is emitted by the script step and de-duplicated at primary.
	if !reflect.DeepEqual(levels[:3], wantLevels[:3]) {
		t.Fatalf("levels = %v, want prefix %v", levels, wantLevels)
	}
}

func TestChainLeveledRegionOnly(t *testing.T) {
	chain := ChainLeveled(ParseTag("fr-CA"))
	got := []string{chain[0].Tag, chain[1].Tag}
	if !reflect.DeepEqual(got, []string{"fr-CA", "fr"}) {
		t.Fatalf("region chain = %v", got)
	}
	if chain[1].Level != "region" {
		t.Fatalf("second level = %q, want region", chain[1].Level)
	}
}

func TestLeveledChainHitsScriptBeforePrimary(t *testing.T) {
	// Simulate the region-profile pipeline directly through the chain:
	// zh-Hant is available but plain zh is not.
	available, _ := AvailableIndex([]string{"zh-Hant", "en"})
	selected := ""
	for _, cand := range ChainLeveled(ParseTag("zh-Hant-TW")) {
		if _, ok := available[cand.Tag]; ok {
			selected = cand.Tag
			break
		}
	}
	if selected != "zh-Hant" {
		t.Fatalf("leveled chain should land on zh-Hant, got %q", selected)
	}

	// Baseline simple chain would skip zh-Hant and miss entirely.
	simpleSelected := ""
	for _, cand := range SimpleChain(ParseTag("zh-Hant-TW")) {
		if _, ok := available[cand.Tag]; ok {
			simpleSelected = cand.Tag
			break
		}
	}
	if simpleSelected != "" {
		t.Fatalf("simple chain should miss zh-Hant, got %q", simpleSelected)
	}
}
