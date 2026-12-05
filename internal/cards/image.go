package cards

import (
	"fmt"
	"html"
	"strings"
)

// RenderCardSVG produces a deterministic fixed-ratio SVG placeholder for a
// card. The geometry always matches the requested width/height (default
// 640x360, i.e. 16:9), so the page's reserved media slot never changes size
// when the image is late or regenerated.
func RenderCardSVG(card Card, width, height int) []byte {
	if width <= 0 {
		width = 640
	}
	if height <= 0 {
		height = 360
	}
	order := card.Order
	if order < 1 {
		order = 1
	}
	hueStart := (55 + (order-1)*31) % 360
	hueEnd := (hueStart + 42) % 360
	glyph := firstRune(card.Title)

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="img" aria-label="%s 的固定比例示意图">`,
		width, height, width, height, html.EscapeString(card.Title))
	b.WriteString("\n  <defs><linearGradient id=\"g\" x1=\"0\" y1=\"0\" x2=\"1\" y2=\"1\">\n")
	fmt.Fprintf(&b, `    <stop offset="0%%" stop-color="hsl(%d 72%% 58%%)"/><stop offset="100%%" stop-color="hsl(%d 68%% 34%%)"/>`, hueStart, hueEnd)
	b.WriteString("\n  </linearGradient></defs>\n")
	b.WriteString(`  <rect width="100%" height="100%" fill="url(#g)"/>` + "\n")
	b.WriteString(`  <circle cx="568" cy="72" r="42" fill="rgba(255,255,255,0.16)"/>` + "\n")
	b.WriteString(`  <circle cx="490" cy="306" r="26" fill="rgba(255,255,255,0.10)"/>` + "\n")
	fmt.Fprintf(&b, `  <text x="32" y="188" font-family="system-ui, sans-serif" font-size="64" font-weight="700" fill="white">%s</text>`+"\n", html.EscapeString(glyph))
	fmt.Fprintf(&b, `  <text x="32" y="232" font-family="system-ui, sans-serif" font-size="20" fill="rgba(255,255,255,0.86)">%s</text>`+"\n", html.EscapeString(card.ID))
	b.WriteString("</svg>\n")
	return []byte(b.String())
}

func firstRune(value string) string {
	for _, r := range value {
		return string(r)
	}
	return "卡"
}
