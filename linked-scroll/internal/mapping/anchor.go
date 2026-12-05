// Package mapping builds scroll-position mapping tables between two documents.
package mapping

import "linkedscroll/internal/model"

// base weights approximate rendered heights in pixels for the demo documents.
const (
	weightChapter  = 52
	weightPara     = 84
	weightFootnote = 40
)

type flatBlock struct {
	block    *model.Block
	parentID string
	depth    int
}

func flatten(doc *model.Document) []flatBlock {
	var out []flatBlock
	var walk func(blocks []*model.Block, parent string, depth int)
	walk = func(blocks []*model.Block, parent string, depth int) {
		for _, block := range blocks {
			out = append(out, flatBlock{block: block, parentID: parent, depth: depth})
			if len(block.Children) > 0 {
				walk(block.Children, block.ID, depth+1)
			}
		}
	}
	walk(doc.Blocks, "", 0)
	return out
}

func blockWeight(block *model.Block) float64 {
	switch block.Kind {
	case model.KindChapter:
		return weightChapter
	case model.KindFootnote:
		return weightFootnote
	default:
		return weightPara
	}
}

// BuildAnchors lays out the visible blocks of a document top to bottom. A
// collapsed chapter keeps its heading but hides every descendant; a collapsed
// leaf block hides only itself.
func BuildAnchors(doc *model.Document, collapsed map[string]bool) ([]model.Anchor, float64) {
	flat := flatten(doc)
	hidden := make(map[string]bool)
	for _, item := range flat {
		if item.block.Kind == model.KindChapter && collapsed[item.block.ID] {
			for _, descendant := range flat {
				if descendant.parentID != "" && isDescendant(flat, descendant.block.ID, item.block.ID) {
					hidden[descendant.block.ID] = true
				}
			}
			continue
		}
		if collapsed[item.block.ID] {
			hidden[item.block.ID] = true
		}
	}

	anchors := make([]model.Anchor, 0, len(flat))
	var cursor float64
	for _, item := range flat {
		if hidden[item.block.ID] {
			continue
		}
		weight := blockWeight(item.block)
		anchors = append(anchors, model.Anchor{
			BlockID:   item.block.ID,
			Kind:      item.block.Kind,
			Chapter:   item.block.Chapter,
			Index:     item.block.Index,
			Start:     cursor,
			Height:    weight,
			Weight:    weight,
			Collapsed: collapsed[item.block.ID],
		})
		cursor += weight
	}
	return anchors, cursor
}

func isDescendant(flat []flatBlock, nodeID, ancestorID string) bool {
	parentByID := make(map[string]string, len(flat))
	for _, item := range flat {
		parentByID[item.block.ID] = item.parentID
	}
	parent := parentByID[nodeID]
	for parent != "" {
		if parent == ancestorID {
			return true
		}
		parent = parentByID[parent]
	}
	return false
}

func anchorByID(anchors []model.Anchor, id string) (model.Anchor, bool) {
	for _, anchor := range anchors {
		if anchor.BlockID == id {
			return anchor, true
		}
	}
	var zero model.Anchor
	return zero, false
}

func chapterAnchors(anchors []model.Anchor) []model.Anchor {
	var out []model.Anchor
	for _, anchor := range anchors {
		if anchor.Kind == model.KindChapter {
			out = append(out, anchor)
		}
	}
	return out
}

func anchorsInChapter(anchors []model.Anchor, chapterID string) []model.Anchor {
	var out []model.Anchor
	for _, anchor := range anchors {
		if anchor.Chapter == chapterID || anchor.BlockID == chapterID {
			out = append(out, anchor)
		}
	}
	return out
}

func sortedCollapsed(collapsed map[string]bool) []string {
	out := make([]string, 0, len(collapsed))
	for id := range collapsed {
		if collapsed[id] {
			out = append(out, id)
		}
	}
	return out
}
