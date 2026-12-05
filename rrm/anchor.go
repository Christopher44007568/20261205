package rrm

import (
	"strings"
	"unicode"
)

func runeSlice(s string, start, end int) string {
	runes := []rune(s)
	if start < 0 {
		start = 0
	}
	if end > len(runes) || end < 0 {
		end = len(runes)
	}
	if start > end {
		return ""
	}
	return string(runes[start:end])
}

// clampScroll 把滚动比例约束在 0~1。
func clampScroll(f float64) float64 {
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}

func blockAt(ch *Chapter, blockID string) (int, *Block) {
	for i := range ch.Blocks {
		if ch.Blocks[i].ID == blockID {
			return i, &ch.Blocks[i]
		}
	}
	return -1, nil
}

// nearestHeading 返回不晚于 blockIndex 的最近标题块；没有前置标题时使用章节首块。
func nearestHeading(ch *Chapter, blockIndex int) Block {
	if blockIndex >= len(ch.Blocks) {
		blockIndex = len(ch.Blocks) - 1
	}
	for i := blockIndex; i >= 0; i-- {
		if ch.Blocks[i].Heading {
			return ch.Blocks[i]
		}
	}
	if len(ch.Blocks) > 0 {
		return ch.Blocks[0]
	}
	return Block{ID: "heading:" + ch.ID, Heading: true, Text: ch.Title}
}

func normalizeSpace(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, s)
}

// findQuote 在章节正文中搜索引文，按块顺序返回首个匹配（空白归一化后包含匹配）。
func findQuote(ch *Chapter, quote string) (blockID string, start, end int, ok bool) {
	needle := strings.TrimSpace(normalizeSpace(quote))
	if needle == "" {
		return "", 0, 0, false
	}
	for _, b := range ch.Blocks {
		hay := normalizeSpace(b.Text)
		if runeIdx := indexRunes([]rune(hay), []rune(needle)); runeIdx >= 0 {
			needleLen := len([]rune(needle))
			return b.ID, runeIdx, runeIdx + needleLen, true
		}
	}
	return "", 0, 0, false
}

// remapAnchor 在新版章节上重新定位锚点，返回新锚点、状态与说明。
func remapAnchor(ch *Chapter, old TextAnchor, oldBlockIndex int) (TextAnchor, PointStatus, string) {
	idx, block := blockAt(ch, old.BlockID)

	// 1. 原块仍存在。
	if idx >= 0 {
		switch old.Kind {
		case AnchorSelection:
			quote := old.Quote
			if quote == "" {
				quote = runeSlice(block.Text, old.StartRune, old.EndRune)
			}
			if s, e, ok := selectionInBlock(block, quote, old); ok {
				return TextAnchor{
					Kind: AnchorSelection, BlockID: block.ID, Quote: quote,
					StartRune: s, EndRune: e, ScrollFraction: old.ScrollFraction,
				}, StatusActive, "原段落与选区仍可定位"
			}
			if bid, s, e, ok := findQuote(ch, quote); ok {
				return TextAnchor{
					Kind: AnchorSelection, BlockID: bid, Quote: quote,
					StartRune: s, EndRune: e, ScrollFraction: old.ScrollFraction,
				}, StatusRemapped, "原段落内选区失效，引文已移动到其他段落"
			}
			return headingFallback(ch, idx, "选区原文在新版内容中已删除"), StatusFallback, "选区原文在新版内容中已删除"
		default:
			return TextAnchor{
				Kind: AnchorParagraph, BlockID: block.ID,
				ScrollFraction: old.ScrollFraction,
			}, StatusActive, "原段落仍可定位"
		}
	}

	// 2. 原块删除：优先在全章用引文重定位。
	if old.Kind == AnchorSelection && old.Quote != "" {
		if bid, s, e, ok := findQuote(ch, old.Quote); ok {
			return TextAnchor{
				Kind: AnchorSelection, BlockID: bid, Quote: old.Quote,
				StartRune: s, EndRune: e, ScrollFraction: old.ScrollFraction,
			}, StatusRemapped, "原段落已删除，选区引文在其他段落重新定位"
		}
	}

	// 3. 无法定位：落到最近章节标题。
	fallbackIndex := oldBlockIndex
	if fallbackIndex < 0 {
		fallbackIndex = 0
	}
	return headingFallback(ch, fallbackIndex, "目标位置在新版内容中无法定位"), StatusFallback,
		"目标位置在新版内容中无法定位，回退到最近章节标题"
}

func selectionInBlock(block *Block, quote string, old TextAnchor) (int, int, bool) {
	if quote == "" {
		return 0, 0, false
	}
	hay := normalizeSpace(block.Text)
	runeIdx := indexRunes([]rune(hay), []rune(normalizeSpace(quote)))
	if runeIdx < 0 {
		return 0, 0, false
	}
	return runeIdx, runeIdx + len([]rune(quote)), true
}

// indexRunes 返回 needle 在 hay 中的首个 rune 偏移，未命中返回 -1。
func indexRunes(hay, needle []rune) int {
	if len(needle) == 0 {
		return 0
	}
	for i := 0; i+len(needle) <= len(hay); i++ {
		match := true
		for j := range needle {
			if hay[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

func headingFallback(ch *Chapter, blockIndex int, reason string) TextAnchor {
	h := nearestHeading(ch, blockIndex)
	return TextAnchor{
		Kind: AnchorHeading, BlockID: h.ID, Quote: h.Text,
		ScrollFraction: 0,
	}
}
