package search

import (
	"reflect"
	"testing"
)

func newTestEngine() *Engine {
	return NewEngine(BaseRecords(), 100)
}

func findResult(t *testing.T, response SearchResponse, id string) Result {
	t.Helper()
	for _, result := range response.Results {
		if result.ID == id {
			return result
		}
	}
	t.Fatalf("result %q not found in %#v", id, response.Results)
	return Result{}
}

func factor(result Result, key FactorKey) Contribution {
	for _, contribution := range result.Factors {
		if contribution.Key == key {
			return contribution
		}
	}
	return Contribution{}
}

func TestSearchExplainsAccentFold(t *testing.T) {
	engine := newTestEngine()
	response := engine.Search("Cafe", "fr-FR", AllFilters(true))
	if response.Total == 0 {
		t.Fatal("expected accent-folded hits")
	}
	result := findResult(t, response, "cafe-mont-royal")
	if factor(result, FactorAccent).Active != true {
		t.Fatalf("accent should be active: %#v", result.Factors)
	}
	if factor(result, FactorCase).Active {
		t.Fatalf("Cafe should preserve matching case: %#v", result.Factors)
	}
	if result.PrimaryFactor == nil || result.PrimaryFactor.Key != FactorAccent {
		t.Fatalf("accent should be primary: %#v", result.PrimaryFactor)
	}
}

func TestCaseAndAccentCanBothExplainAHit(t *testing.T) {
	engine := newTestEngine()
	response := engine.Search("CAFE", "fr-FR", AllFilters(true))
	result := findResult(t, response, "cafe-mont-royal")
	if !factor(result, FactorAccent).Active || !factor(result, FactorCase).Active {
		t.Fatalf("expected accent and case contributions: %#v", result.Factors)
	}
	if result.PrimaryFactor == nil || result.PrimaryFactor.Key != FactorAccent {
		t.Fatalf("priority should put accent first: %#v", result.PrimaryFactor)
	}
	if len(result.Secondary) != 1 || result.Secondary[0].Key != FactorCase {
		t.Fatalf("case should be secondary: %#v", result.Secondary)
	}
}

func TestWordOrderAndPrefixExplanations(t *testing.T) {
	engine := newTestEngine()
	wordOrder := engine.Search("York New", "en-US", AllFilters(true))
	result := findResult(t, wordOrder, "city-new-york")
	if !factor(result, FactorWordOrder).Active {
		t.Fatalf("expected word-order contribution: %#v", result.Factors)
	}
	if result.PrimaryFactor == nil || result.PrimaryFactor.Key != FactorWordOrder {
		t.Fatalf("word order should be primary: %#v", result.PrimaryFactor)
	}
	prefix := engine.Search("Zur", "de-DE", AllFilters(true))
	result = findResult(t, prefix, "city-zurich")
	if !factor(result, FactorPrefix).Active {
		t.Fatalf("expected prefix contribution: %#v", result.Factors)
	}
}

func TestWordOrderRequiresActualReorder(t *testing.T) {
	if wordOrderMatches([]string{"new", "city"}, []string{"new", "york", "city"}) {
		t.Fatal("same-order non-contiguous tokens are not a word-order match")
	}
	if !wordOrderMatches([]string{"york", "new"}, []string{"new", "york"}) {
		t.Fatal("reversed tokens should be a word-order match")
	}
}

func TestAliasExplanationAndToggle(t *testing.T) {
	engine := newTestEngine()
	response := engine.Search("NYC", "en-US", AllFilters(true))
	result := findResult(t, response, "city-new-york")
	if !factor(result, FactorAlias).Active {
		t.Fatalf("expected alias contribution: %#v", result.Factors)
	}
	if result.MatchedValue != "NYC" || result.MatchedField != "alias" {
		t.Fatalf("expected alias field, got %q / %q", result.MatchedField, result.MatchedValue)
	}
	withoutAlias := engine.Search("NYC", "en-US", AllFilters(true).With(FactorAlias, false))
	if withoutAlias.Total != 0 {
		t.Fatalf("alias-disabled search should lose NYC hit: %#v", withoutAlias.Results)
	}
}

func TestDisabledFactorsRecomputeAndImpact(t *testing.T) {
	engine := newTestEngine()
	withoutAccent := engine.Search("Cafe", "fr-FR", AllFilters(true).With(FactorAccent, false))
	full := engine.Search("Cafe", "fr-FR", AllFilters(true))
	if full.Total <= withoutAccent.Total {
		t.Fatalf("accent folding should widen results: full=%d without=%d", full.Total, withoutAccent.Total)
	}
	impact := full.FactorImpact[string(FactorAccent)]
	if impact.With <= impact.Without || impact.Delta >= 0 {
		t.Fatalf("unexpected accent impact: %#v", impact)
	}
}

func TestSortingAndStableIDsAreDeterministic(t *testing.T) {
	engine := newTestEngine()
	first := engine.Search("a", "en-US", AllFilters(true))
	second := engine.Search("a", "en-US", AllFilters(true))
	if !reflect.DeepEqual(first.Results, second.Results) {
		t.Fatal("same search must produce identical results and ordering")
	}
	for index, result := range first.Results {
		if result.Rank != index+1 {
			t.Fatalf("rank mismatch: %#v", result)
		}
		if result.StableKey != result.ID {
			t.Fatalf("stable key must remain record ID: %#v", result)
		}
	}
}

func TestSearchNeverMutatesSourceRecords(t *testing.T) {
	records := BaseRecords()
	before := cloneRecords(records)
	engine := NewEngine(records, 5)
	_ = engine.Search("Cafe", "fr-FR", AllFilters(true))
	_ = engine.Search("NYC", "en-US", AllFilters(true).With(FactorAlias, false))
	snapshot, _ := engine.Snapshot()
	if !reflect.DeepEqual(before, snapshot) {
		t.Fatal("search and filter toggles must not modify source records")
	}
}
