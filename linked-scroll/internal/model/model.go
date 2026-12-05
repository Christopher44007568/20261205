// Package model defines the document, anchor and mapping table structures used
// by the partition linked-scroll controller.
package model

// Block kinds.
const (
	KindChapter  = "chapter"
	KindPara     = "paragraph"
	KindFootnote = "footnote"
)

// Block is a single addressable node inside a document. Chapters nest other
// blocks; paragraphs and footnotes are leaf nodes.
type Block struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Chapter  string   `json:"chapter"`
	Index    int      `json:"index"`
	Title    string   `json:"title,omitempty"`
	Text     string   `json:"text,omitempty"`
	Footnote string   `json:"footnote,omitempty"`
	Refs     []string `json:"refs,omitempty"`
	Children []*Block `json:"children,omitempty"`
}

// Document is one side of the split view.
type Document struct {
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Blocks []*Block `json:"blocks"`
}

// Strategy selects how positions on one side are translated to the other.
type Strategy string

const (
	StrategyChapter   Strategy = "chapter"
	StrategyParagraph Strategy = "paragraph"
	StrategyOffset    Strategy = "offset"
)

// Valid reports whether s is a supported sync strategy.
func (s Strategy) Valid() bool {
	switch s {
	case StrategyChapter, StrategyParagraph, StrategyOffset:
		return true
	default:
		return false
	}
}

// Side identifies one pane of the split view.
type Side string

const (
	Left  Side = "left"
	Right Side = "right"
)

// Valid reports whether s is a legal pane identifier.
func (s Side) Valid() bool {
	return s == Left || s == Right
}

// Other returns the opposite pane.
func (s Side) Other() Side {
	if s == Left {
		return Right
	}
	return Left
}

// Anchor is a positionable node after collapsed blocks have been removed.
type Anchor struct {
	BlockID   string  `json:"blockId"`
	Kind      string  `json:"kind"`
	Chapter   string  `json:"chapter"`
	Index     int     `json:"index"`
	Start     float64 `json:"start"`
	Height    float64 `json:"height"`
	Weight    float64 `json:"weight"`
	Collapsed bool    `json:"collapsed"`
}

// End is the bottom edge of the anchor inside its document content.
func (a Anchor) End() float64 { return a.Start + a.Height }

// Pair links an anchor on the source side to an anchor on the target side.
// When TargetID is empty the source anchor has no direct counterpart and the
// controller must fall back to the nearest common node.
type Pair struct {
	SourceID      string  `json:"sourceId"`
	TargetID      string  `json:"targetId,omitempty"`
	SourceChapter string  `json:"sourceChapter"`
	TargetChapter string  `json:"targetChapter,omitempty"`
	SourceOffset  float64 `json:"sourceOffset"`
	TargetOffset  float64 `json:"targetOffset"`
	SourceRatio   float64 `json:"sourceRatio"`
	TargetRatio   float64 `json:"targetRatio"`
	Fallback      bool    `json:"fallback"`
	Reason        string  `json:"reason,omitempty"`
}

// Table is the full mapping between the two panes for one strategy.
type Table struct {
	Strategy       Strategy `json:"strategy"`
	LeftAnchors    []Anchor `json:"leftAnchors"`
	RightAnchors   []Anchor `json:"rightAnchors"`
	Pairs          []Pair   `json:"pairs"`
	LeftHeight     float64  `json:"leftHeight"`
	RightHeight    float64  `json:"rightHeight"`
	CollapsedLeft  []string `json:"collapsedLeft"`
	CollapsedRight []string `json:"collapsedRight"`
}

// FindPair returns the pair whose source anchor contains the given offset.
func (t *Table) FindPair(source Side, offset float64) Pair {
	anchors := t.LeftAnchors
	if source == Right {
		anchors = t.RightAnchors
	}
	idx := anchorAt(anchors, offset)
	if idx < 0 {
		return t.edgePair(source, offset)
	}
	for _, pair := range t.Pairs {
		if pair.SourceID == anchors[idx].BlockID {
			return pair
		}
	}
	return t.edgePair(source, offset)
}

func anchorAt(anchors []Anchor, offset float64) int {
	for i, anchor := range anchors {
		if offset >= anchor.Start && offset < anchor.End() {
			return i
		}
	}
	return -1
}

func (t *Table) edgePair(source Side, offset float64) Pair {
	anchors := t.LeftAnchors
	targetHeight := t.RightHeight
	if source == Right {
		anchors = t.RightAnchors
		targetHeight = t.LeftHeight
	}
	if len(anchors) == 0 {
		return Pair{SourceOffset: offset, TargetOffset: 0, Fallback: true, Reason: "empty-document"}
	}
	if offset <= 0 {
		return Pair{SourceID: anchors[0].BlockID, SourceOffset: 0, TargetOffset: 0,
			SourceRatio: 0, TargetRatio: 0, Fallback: true, Reason: "clamp-to-top"}
	}
	last := anchors[len(anchors)-1]
	return Pair{SourceID: last.BlockID, SourceOffset: offset, TargetOffset: targetHeight,
		SourceRatio: 1, TargetRatio: 1, Fallback: true, Reason: "clamp-to-bottom"}
}
