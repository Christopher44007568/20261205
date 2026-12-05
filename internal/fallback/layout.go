package fallback

import (
	"fmt"
	"math"
	"strings"
)

type measuredRune struct {
	r         rune
	width     float64
	fontID    string
	estimated bool
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func (a *Analyzer) measureRune(r rune, chainIDs []string, fontSize float64) measuredRune {
	for _, id := range chainIDs {
		font, _, err := a.Font(id)
		if err != nil || font == nil {
			continue
		}
		evidence := font.CheckRune(r)
		if evidence.Found {
			if advance, ok := font.AdvanceEm(evidence.GlyphID); ok {
				return measuredRune{r: r, width: advance * fontSize, fontID: id}
			}
		}
		if advance, ok := font.AdvanceEm(0); ok {
			return measuredRune{r: r, width: advance * fontSize, fontID: id}
		}
	}
	return measuredRune{r: r, width: 0.5 * fontSize, estimated: true}
}

func (a *Analyzer) naturalLineHeightEm(chainIDs []string) float64 {
	for _, id := range chainIDs {
		font, _, err := a.Font(id)
		if err == nil && font != nil {
			return font.NaturalLineHeightEm()
		}
	}
	return 1.2
}

func BuildLayoutReport(a *Analyzer, text string, chainIDs []string, opts Options) LayoutReport {
	runes := []rune(text)
	items := make([]measuredRune, 0, len(runes))
	totalWidth := 0.0
	estimated := 0
	for _, r := range runes {
		item := a.measureRune(r, chainIDs, opts.FontSizePx)
		if item.estimated {
			estimated++
		}
		items = append(items, item)
		totalWidth += item.width
	}
	lines := wrapMeasuredLines(items, opts.ContainerWidthPx)
	lineHeightPx := opts.FontSizePx * opts.LineHeight
	height := float64(len(lines)) * lineHeightPx
	basis := "sfnt-hmtx-advance"
	if estimated > 0 {
		basis = "sfnt-hmtx-advance-with-estimated-default-advance"
	}
	return LayoutReport{
		Basis:                 basis,
		FontSizePx:            opts.FontSizePx,
		ContainerWidthPx:      opts.ContainerWidthPx,
		LineHeight:            opts.LineHeight,
		LineHeightPx:          round2(lineHeightPx),
		AdvanceWidthPx:        round2(totalWidth),
		EstimatedLines:        len(lines),
		EstimatedHeightPx:     round2(height),
		NaturalLineHeightEm:   round2(a.naturalLineHeightEm(chainIDs)*1000) / 1000,
		Lines:                 lines,
		EstimatedAdvanceRunes: estimated,
	}
}

func wrapMeasuredLines(items []measuredRune, containerWidth float64) []LayoutLine {
	if containerWidth <= 0 {
		containerWidth = math.MaxFloat64
	}
	lines := []LayoutLine{}
	current := []measuredRune{}
	currentWidth := 0.0
	flush := func() {
		if len(current) == 0 {
			return
		}
		var builder strings.Builder
		width := 0.0
		for _, item := range current {
			builder.WriteRune(item.r)
			width += item.width
		}
		lines = append(lines, LayoutLine{Index: len(lines), Text: builder.String(), WidthPx: round2(width)})
		current = nil
		currentWidth = 0
	}

	for _, item := range items {
		if len(current) > 0 && currentWidth+item.width > containerWidth {
			breakAt := -1
			for i := len(current) - 1; i >= 0; i-- {
				if current[i].r == ' ' || current[i].r == '\t' || isCJKRune(current[i].r) {
					breakAt = i
					break
				}
			}
			if breakAt >= 0 {
				lineItems := append([]measuredRune{}, current[:breakAt+1]...)
				rest := append([]measuredRune{}, current[breakAt+1:]...)
				current = lineItems
				currentWidth = 0
				for _, existing := range current {
					currentWidth += existing.width
				}
				flush()
				current = rest
				currentWidth = 0
				for _, existing := range current {
					currentWidth += existing.width
				}
			} else {
				flush()
			}
		}
		current = append(current, item)
		currentWidth += item.width
	}
	flush()
	if len(lines) == 0 {
		lines = append(lines, LayoutLine{Index: 0, Text: "", WidthPx: 0})
	}
	return lines
}

func BuildLayoutDiff(baseline, current LayoutReport) LayoutDiff {
	widthDelta := current.AdvanceWidthPx - baseline.AdvanceWidthPx
	percent := 0.0
	if baseline.AdvanceWidthPx != 0 {
		percent = widthDelta / baseline.AdvanceWidthPx * 100
	}
	linesDelta := current.EstimatedLines - baseline.EstimatedLines
	heightDelta := current.EstimatedHeightPx - baseline.EstimatedHeightPx
	diff := LayoutDiff{
		WidthDeltaPx:      round2(widthDelta),
		WidthDeltaPercent: round2(percent),
		LinesDelta:        linesDelta,
		HeightDeltaPx:     round2(heightDelta),
		WidthChanged:      math.Abs(widthDelta) >= 0.5,
		LinesChanged:      linesDelta != 0,
	}
	switch {
	case diff.LinesChanged && diff.WidthChanged:
		diff.Summary = fmtLayoutDelta("宽度", diff.WidthDeltaPx, diff.WidthDeltaPercent) +
			fmt.Sprintf("；预估行数 %+d 行，高度变化 %+.1f px", linesDelta, heightDelta)
	case diff.LinesChanged:
		diff.Summary = fmt.Sprintf("预估行数 %+d 行，高度变化 %+.1f px", linesDelta, heightDelta)
	case diff.WidthChanged:
		diff.Summary = fmtLayoutDelta("单行 advance 宽度", diff.WidthDeltaPx, diff.WidthDeltaPercent)
	default:
		diff.Summary = "字体度量投影显示宽度与行数基本一致"
	}
	return diff
}

func fmtLayoutDelta(label string, delta, percent float64) string {
	sign := "+"
	if delta < 0 {
		sign = ""
	}
	return fmt.Sprintf("%s变化 %s%.1f px（%s%.1f%%）", label, sign, delta, sign, percent)
}

func isCJKRune(r rune) bool {
	return (r >= 0x2E80 && r <= 0x2FFF) ||
		(r >= 0x3000 && r <= 0x303F) ||
		(r >= 0x3400 && r <= 0x4DBF) ||
		(r >= 0x4E00 && r <= 0x9FFF) ||
		(r >= 0xF900 && r <= 0xFAFF) ||
		(r >= 0x20000 && r <= 0x2A6DF)
}
