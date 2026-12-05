package mapping

import (
	"math"

	"linkedscroll/internal/model"
)

// Position is a resolved scroll destination on one pane.
type Position struct {
	Side     model.Side `json:"side"`
	BlockID  string     `json:"blockId"`
	Offset   float64    `json:"offset"`
	Ratio    float64    `json:"ratio"`
	Fallback bool       `json:"fallback"`
	Reason   string     `json:"reason,omitempty"`
}

// MapOffset translates a scroll offset on the source pane into a position on
// the other pane. It always returns a visible node, clamping at both edges.
func MapOffset(table *model.Table, source model.Side, offset float64) Position {
	sourceAnchors := table.LeftAnchors
	targetAnchors := table.RightAnchors
	targetHeight := table.RightHeight
	if source == model.Right {
		sourceAnchors = table.RightAnchors
		targetAnchors = table.LeftAnchors
		targetHeight = table.LeftHeight
	}

	anchor, ok := locateAnchor(sourceAnchors, offset)
	if !ok {
		return clampEdge(source.Other(), targetAnchors, targetHeight, offset)
	}

	pair := pairFor(table, source, anchor.BlockID)
	targetOffset := interpolatePair(pair, anchor, offset, sourceAnchors, targetHeight)
	target, found := locateAnchor(targetAnchors, targetOffset)
	if !found {
		edge := clampEdge(source.Other(), targetAnchors, targetHeight, targetOffset)
		edge.Fallback = edge.Fallback || pair.Fallback
		if pair.Reason != "" && edge.Reason == "" {
			edge.Reason = pair.Reason
		}
		return edge
	}
	return Position{
		Side:     source.Other(),
		BlockID:  target.BlockID,
		Offset:   target.Start,
		Ratio:    ratio(target.Start, targetHeight),
		Fallback: pair.Fallback,
		Reason:   pair.Reason,
	}
}

// ResolveBlock maps a specific block (jump target, search hit, footnote) to a
// visible node on the other pane. Hidden blocks trigger nearest-common-node
// fallback so the destination can never land inside collapsed content.
func ResolveBlock(table *model.Table, source model.Side, blockID string) Position {
	sourceAnchors := table.LeftAnchors
	targetAnchors := table.RightAnchors
	targetHeight := table.RightHeight
	if source == model.Right {
		sourceAnchors = table.RightAnchors
		targetAnchors = table.LeftAnchors
		targetHeight = table.LeftHeight
	}

	anchor, ok := anchorByID(sourceAnchors, blockID)
	if !ok {
		fallback := NearestCommonNode(model.Anchor{BlockID: blockID}, sourceAnchors, targetAnchors)
		return Position{Side: source.Other(), BlockID: fallback.BlockID, Offset: fallback.Start,
			Ratio: ratio(fallback.Start, targetHeight), Fallback: true, Reason: "source-block-collapsed"}
	}

	pair := pairFor(table, source, anchor.BlockID)
	if pair.TargetID == "" {
		common := NearestCommonNode(anchor, sourceAnchors, targetAnchors)
		return Position{Side: source.Other(), BlockID: common.BlockID, Offset: common.Start,
			Ratio: ratio(common.Start, targetHeight), Fallback: true, Reason: "no-counterpart-nearest-common"}
	}
	target, ok := anchorByID(targetAnchors, pair.TargetID)
	if !ok {
		common := NearestCommonNode(anchor, sourceAnchors, targetAnchors)
		return Position{Side: source.Other(), BlockID: common.BlockID, Offset: common.Start,
			Ratio: ratio(common.Start, targetHeight), Fallback: true, Reason: "target-block-collapsed"}
	}
	return Position{
		Side:     source.Other(),
		BlockID:  target.BlockID,
		Offset:   target.Start,
		Ratio:    ratio(target.Start, targetHeight),
		Fallback: pair.Fallback,
		Reason:   pair.Reason,
	}
}

func locateAnchor(anchors []model.Anchor, offset float64) (model.Anchor, bool) {
	if len(anchors) == 0 {
		return model.Anchor{}, false
	}
	for _, anchor := range anchors {
		if offset >= anchor.Start && offset < anchor.End() {
			return anchor, true
		}
	}
	last := anchors[len(anchors)-1]
	if offset >= last.Start {
		return last, true
	}
	return anchors[0], true
}

func pairFor(table *model.Table, source model.Side, blockID string) model.Pair {
	for _, pair := range table.Pairs {
		if pair.SourceID == blockID {
			return pair
		}
	}
	empty := model.Pair{Fallback: true, Reason: "pair-missing"}
	if source == model.Right {
		empty.SourceRatio, empty.TargetRatio = 1, 1
	}
	return empty
}

func interpolatePair(pair model.Pair, anchor model.Anchor, offset float64,
	sourceAnchors []model.Anchor, targetHeight float64) float64 {
	if len(sourceAnchors) == 0 {
		return 0
	}
	sourceHeight := sourceAnchors[len(sourceAnchors)-1].End()
	if sourceHeight <= 0 {
		return 0
	}
	fraction := offset / sourceHeight
	return math.Round(fraction*targetHeight*100) / 100
}

func clampEdge(side model.Side, anchors []model.Anchor, height, offset float64) Position {
	if len(anchors) == 0 {
		return Position{Side: side, Offset: 0, Ratio: 0, Fallback: true, Reason: "empty-document"}
	}
	if offset <= 0 {
		first := anchors[0]
		return Position{Side: side, BlockID: first.BlockID, Offset: first.Start,
			Ratio: 0, Fallback: true, Reason: "clamp-to-top"}
	}
	last := anchors[len(anchors)-1]
	return Position{Side: side, BlockID: last.BlockID, Offset: last.Start,
		Ratio: ratio(last.Start, height), Fallback: true, Reason: "clamp-to-bottom"}
}
