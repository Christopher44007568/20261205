package mapping

import (
	"testing"

	"linkedscroll/internal/data"
	"linkedscroll/internal/model"
)

func docs() (*model.Document, *model.Document) {
	catalog := data.Catalog()
	return catalog["alpha"], catalog["beta"]
}

func TestBuildChapterPairs(t *testing.T) {
	left, right := docs()
	table := Build(left, right, model.StrategyChapter, map[string]bool{}, map[string]bool{})

	if len(table.Pairs) != len(table.LeftAnchors) {
		t.Fatalf("expected one pair per left anchor, got %d pairs for %d anchors",
			len(table.Pairs), len(table.LeftAnchors))
	}
	for _, pair := range table.Pairs {
		if pair.TargetID == "" {
			t.Fatalf("pair for %s has no target anchor", pair.SourceID)
		}
	}

	first := table.Pairs[0]
	if first.SourceID != "alpha-c1" || first.TargetID != "beta-c1" {
		t.Fatalf("chapter heading mismatch: %+v", first)
	}
}

func TestChapterFallbackForExtraChapter(t *testing.T) {
	catalog := data.Catalog()
	// beta has a fourth chapter with no counterpart on alpha, so beta as the
	// source side must emit a nearest-common-chapter fallback pair.
	table := Build(catalog["beta"], catalog["alpha"], model.StrategyChapter,
		map[string]bool{}, map[string]bool{})

	fallbacks := 0
	for _, pair := range table.Pairs {
		if pair.Fallback {
			fallbacks++
			if pair.Reason == "" {
				t.Fatalf("fallback pair %s has no reason", pair.SourceID)
			}
		}
	}
	if fallbacks == 0 {
		t.Fatal("expected at least one nearest-chapter fallback for shorter document")
	}
}

func TestParagraphPairsStayInsideChapter(t *testing.T) {
	left, right := docs()
	table := Build(left, right, model.StrategyParagraph, map[string]bool{}, map[string]bool{})

	for _, pair := range table.Pairs {
		if pair.SourceID == "alpha-c1-p1" {
			if pair.TargetChapter != "beta-c1" {
				t.Fatalf("paragraph crossed chapter boundary: %+v", pair)
			}
		}
	}
}

func TestOffsetStrategyUsesRatios(t *testing.T) {
	left, right := docs()
	table := Build(left, right, model.StrategyOffset, map[string]bool{}, map[string]bool{})

	last := table.Pairs[len(table.Pairs)-1]
	if last.SourceRatio < 0.9 || last.TargetRatio < 0.9 {
		t.Fatalf("last anchor should sit near the bottom, got %+v", last)
	}
}

func TestCollapseRemovesAnchorsAndRebuilds(t *testing.T) {
	left, right := docs()
	full := Build(left, right, model.StrategyParagraph, map[string]bool{}, map[string]bool{})
	collapsed := Build(left, right, model.StrategyParagraph,
		map[string]bool{"alpha-c1": true}, map[string]bool{})

	if len(collapsed.LeftAnchors) >= len(full.LeftAnchors) {
		t.Fatalf("collapsed table should have fewer left anchors: %d >= %d",
			len(collapsed.LeftAnchors), len(full.LeftAnchors))
	}
	for _, anchor := range collapsed.LeftAnchors {
		if anchor.Chapter == "alpha-c1" && anchor.BlockID != "alpha-c1" {
			t.Fatalf("descendant %s survived chapter collapse", anchor.BlockID)
		}
	}
}

func TestMapOffsetNeverLandsOutsideContent(t *testing.T) {
	left, right := docs()
	table := Build(left, right, model.StrategyChapter, map[string]bool{}, map[string]bool{})

	for _, offset := range []float64{-50, 0, table.LeftHeight / 2, table.LeftHeight + 999} {
		position := MapOffset(table, model.Left, offset)
		if position.BlockID == "" {
			t.Fatalf("offset %.0f resolved to no block", offset)
		}
		if _, ok := anchorByID(table.RightAnchors, position.BlockID); !ok {
			t.Fatalf("offset %.0f resolved to invisible block %s", offset, position.BlockID)
		}
	}
}

func TestResolveBlockFallsBackWhenCollapsed(t *testing.T) {
	left, right := docs()
	table := Build(left, right, model.StrategyChapter,
		map[string]bool{}, map[string]bool{"beta-c1": true})

	position := ResolveBlock(table, model.Left, "alpha-c1-p1")
	if !position.Fallback {
		t.Fatal("expected fallback when target chapter is collapsed")
	}
	if _, ok := anchorByID(table.RightAnchors, position.BlockID); !ok {
		t.Fatalf("fallback target %s is not visible", position.BlockID)
	}
}

func TestNearestCommonNodeIsVisible(t *testing.T) {
	left, right := docs()
	table := Build(left, right, model.StrategyParagraph, map[string]bool{}, map[string]bool{})

	common := NearestCommonNode(table.LeftAnchors[1], table.LeftAnchors, table.RightAnchors)
	if _, ok := anchorByID(table.RightAnchors, common.BlockID); !ok {
		t.Fatalf("nearest common node %s is not visible", common.BlockID)
	}
}
