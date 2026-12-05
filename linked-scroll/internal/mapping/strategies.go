package mapping

import (
	"math"

	"linkedscroll/internal/model"
)

// Build constructs the full mapping table for the given strategy.
func Build(left, right *model.Document, strategy model.Strategy,
	collapsedLeft, collapsedRight map[string]bool) *model.Table {
	leftAnchors, leftHeight := BuildAnchors(left, collapsedLeft)
	rightAnchors, rightHeight := BuildAnchors(right, collapsedRight)

	table := &model.Table{
		Strategy:       strategy,
		LeftAnchors:    leftAnchors,
		RightAnchors:   rightAnchors,
		LeftHeight:     leftHeight,
		RightHeight:    rightHeight,
		CollapsedLeft:  sortedCollapsed(collapsedLeft),
		CollapsedRight: sortedCollapsed(collapsedRight),
	}

	switch strategy {
	case model.StrategyChapter:
		table.Pairs = chapterPairs(leftAnchors, rightAnchors)
	case model.StrategyParagraph:
		table.Pairs = paragraphPairs(leftAnchors, rightAnchors)
	default:
		table.Pairs = offsetPairs(leftAnchors, rightAnchors, leftHeight, rightHeight)
	}
	return table
}

func ratio(offset, height float64) float64 {
	if height <= 0 {
		return 0
	}
	return math.Round((offset/height)*1000) / 1000
}

// chapterPairs pairs chapter headings by chapter index; non-heading blocks are
// interpolated inside their chapter. Chapters without a counterpart use the
// nearest common chapter as a fallback.
func chapterPairs(left, right []model.Anchor) []model.Pair {
	rightChapters := chapterAnchors(right)
	rightByIndex := make(map[int]model.Anchor, len(rightChapters))
	for _, anchor := range rightChapters {
		rightByIndex[anchor.Index] = anchor
	}

	pairs := make([]model.Pair, 0, len(left))
	for _, source := range left {
		pair := model.Pair{SourceID: source.BlockID, SourceChapter: source.Chapter,
			SourceOffset: source.Start, SourceRatio: ratio(source.Start, totalHeight(left))}
		if source.Kind == model.KindChapter {
			if target, ok := rightByIndex[source.Index]; ok {
				pair.TargetID = target.BlockID
				pair.TargetChapter = target.BlockID
				pair.TargetOffset = target.Start
			} else {
				target := nearestChapter(source.Index, rightChapters)
				pair.TargetID = target.BlockID
				pair.TargetChapter = target.BlockID
				pair.TargetOffset = target.Start
				pair.Fallback = true
				pair.Reason = "no-counterpart-chapter"
			}
		} else if target, ok := rightByIndex[chapterIndex(left, source.Chapter)]; ok {
			pair = interpolateInChapter(pair, source, anchorsInChapter(left, source.Chapter),
				anchorsInChapter(right, target.BlockID))
			pair.TargetChapter = target.BlockID
		} else {
			target := nearestChapter(chapterIndex(left, source.Chapter), rightChapters)
			pair.TargetID = target.BlockID
			pair.TargetChapter = target.BlockID
			pair.TargetOffset = target.Start
			pair.Fallback = true
			pair.Reason = "chapter-missing-nearest-common"
		}
		pair.TargetRatio = ratio(pair.TargetOffset, totalHeight(right))
		pairs = append(pairs, pair)
	}
	return pairs
}

func chapterIndex(anchors []model.Anchor, chapterID string) int {
	for _, anchor := range anchors {
		if anchor.BlockID == chapterID {
			return anchor.Index
		}
	}
	if len(chapterAnchors(anchors)) == 0 {
		return 0
	}
	return chapterAnchors(anchors)[len(chapterAnchors(anchors))-1].Index
}

func nearestChapter(index int, chapters []model.Anchor) model.Anchor {
	best := chapters[0]
	bestDistance := math.MaxInt
	for _, chapter := range chapters {
		distance := absInt(chapter.Index - index)
		if distance < bestDistance {
			bestDistance = distance
			best = chapter
		}
	}
	return best
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func interpolateInChapter(pair model.Pair, source model.Anchor, sourceRange, targetRange []model.Anchor) model.Pair {
	if len(sourceRange) == 0 || len(targetRange) == 0 {
		pair.Fallback = true
		pair.Reason = "empty-chapter-range"
		return pair
	}
	localStart := sourceRange[0].Start
	localEnd := sourceRange[len(sourceRange)-1].End()
	span := math.Max(localEnd-localStart, 1)
	fraction := (source.Start - localStart) / span

	targetStart := targetRange[0].Start
	targetEnd := targetRange[len(targetRange)-1].End()
	pair.TargetOffset = math.Round((targetStart+fraction*(targetEnd-targetStart))*100) / 100

	best := targetRange[0]
	bestDistance := math.MaxFloat64
	for _, target := range targetRange {
		distance := math.Abs(target.Start - pair.TargetOffset)
		if distance < bestDistance {
			bestDistance = distance
			best = target
		}
	}
	pair.TargetID = best.BlockID
	if source.Kind != best.Kind {
		pair.Fallback = true
		pair.Reason = "kind-mismatch-interpolated"
	}
	return pair
}

// paragraphPairs pairs leaf blocks (paragraphs and footnotes) by ordinal inside
// matching chapters; unmatched leaves fall back to the nearest common node.
func paragraphPairs(left, right []model.Anchor) []model.Pair {
	pairs := make([]model.Pair, 0, len(left))
	for _, source := range left {
		pair := model.Pair{SourceID: source.BlockID, SourceChapter: source.Chapter,
			SourceOffset: source.Start, SourceRatio: ratio(source.Start, totalHeight(left))}
		if source.Kind == model.KindChapter {
			pair = pairChapterHeadings(pair, source, right)
		} else {
			pair = pairLeaf(pair, source, left, right)
		}
		pair.TargetRatio = ratio(pair.TargetOffset, totalHeight(right))
		pairs = append(pairs, pair)
	}
	return pairs
}

func pairChapterHeadings(pair model.Pair, source model.Anchor, right []model.Anchor) model.Pair {
	for _, target := range chapterAnchors(right) {
		if target.Index == source.Index {
			pair.TargetID = target.BlockID
			pair.TargetChapter = target.BlockID
			pair.TargetOffset = target.Start
			return pair
		}
	}
	target := nearestChapter(source.Index, chapterAnchors(right))
	pair.TargetID = target.BlockID
	pair.TargetChapter = target.BlockID
	pair.TargetOffset = target.Start
	pair.Fallback = true
	pair.Reason = "no-counterpart-chapter"
	return pair
}

func pairLeaf(pair model.Pair, source model.Anchor, left, right []model.Anchor) model.Pair {
	sourceChapter := chapterIndex(left, source.Chapter)
	rightChapter := nearestChapter(sourceChapter, chapterAnchors(right))
	sourceLeaves := leafAnchors(anchorsInChapter(left, source.Chapter))
	targetLeaves := leafAnchors(anchorsInChapter(right, rightChapter.BlockID))

	ordinal := leafOrdinal(sourceLeaves, source.BlockID)
	if ordinal >= 0 && ordinal < len(targetLeaves) {
		target := targetLeaves[ordinal]
		pair.TargetID = target.BlockID
		pair.TargetChapter = rightChapter.BlockID
		pair.TargetOffset = target.Start
		if target.Kind != source.Kind {
			pair.Fallback = true
			pair.Reason = "leaf-kind-mismatch"
		}
		return pair
	}

	common := NearestCommonNode(source, left, right)
	pair.TargetID = common.BlockID
	pair.TargetChapter = common.Chapter
	pair.TargetOffset = common.Start
	pair.Fallback = true
	pair.Reason = "no-counterpart-leaf-nearest-common"
	return pair
}

func leafAnchors(anchors []model.Anchor) []model.Anchor {
	var out []model.Anchor
	for _, anchor := range anchors {
		if anchor.Kind != model.KindChapter {
			out = append(out, anchor)
		}
	}
	return out
}

func leafOrdinal(leaves []model.Anchor, id string) int {
	for i, leaf := range leaves {
		if leaf.BlockID == id {
			return i
		}
	}
	return -1
}

// offsetPairs maps purely by content-height ratio; the nearest target anchor
// is attached so jumps still resolve to a real node.
func offsetPairs(left, right []model.Anchor, leftHeight, rightHeight float64) []model.Pair {
	pairs := make([]model.Pair, 0, len(left))
	for _, source := range left {
		fraction := ratio(source.Start, leftHeight)
		targetOffset := fraction * rightHeight
		target := nearestAnchor(right, targetOffset)
		pairs = append(pairs, model.Pair{
			SourceID:      source.BlockID,
			TargetID:      target.BlockID,
			SourceChapter: source.Chapter,
			TargetChapter: target.Chapter,
			SourceOffset:  source.Start,
			TargetOffset:  target.Start,
			SourceRatio:   fraction,
			TargetRatio:   ratio(target.Start, rightHeight),
		})
	}
	return pairs
}

func nearestAnchor(anchors []model.Anchor, offset float64) model.Anchor {
	best := anchors[0]
	bestDistance := math.MaxFloat64
	for _, anchor := range anchors {
		distance := math.Abs(anchor.Start - offset)
		if distance < bestDistance {
			bestDistance = distance
			best = anchor
		}
	}
	return best
}

func totalHeight(anchors []model.Anchor) float64 {
	if len(anchors) == 0 {
		return 0
	}
	return anchors[len(anchors)-1].End()
}

// NearestCommonNode returns the closest visible anchor on the target side that
// still shares a structural relationship (same chapter index when possible,
// otherwise the closest chapter heading) with the source anchor.
func NearestCommonNode(source model.Anchor, sourceAnchors, targetAnchors []model.Anchor) model.Anchor {
	sourceChapter := chapterIndex(sourceAnchors, source.Chapter)
	targetChapters := chapterAnchors(targetAnchors)
	if len(targetChapters) == 0 {
		return nearestAnchor(targetAnchors, source.Start)
	}
	chapter := nearestChapter(sourceChapter, targetChapters)
	inChapter := anchorsInChapter(targetAnchors, chapter.BlockID)
	if len(inChapter) == 0 {
		return chapter
	}
	return nearestAnchor(inChapter, chapter.Start)
}
