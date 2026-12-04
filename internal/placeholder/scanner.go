package placeholder

import (
	"regexp"
	"sort"
)

var (
	reTagSelf  = regexp.MustCompile(`^<([a-zA-Z][a-zA-Z0-9-]*)[^<>]*?/>`)
	reTagClose = regexp.MustCompile(`^</([a-zA-Z][a-zA-Z0-9-]*)\s*>`)
	reTagOpen  = regexp.MustCompile(`^<([a-zA-Z][a-zA-Z0-9-]*)((?:\s+[^<>]*)?)>`)

	reVarDollarBrace = regexp.MustCompile(`^\$\{([A-Za-z_][A-Za-z0-9_.]*)\}`)
	reVarDoubleBrace = regexp.MustCompile(`^\{\{\s*([A-Za-z0-9_.]+)\s*\}\}`)
	reVarBrace       = regexp.MustCompile(`^\{\s*([A-Za-z0-9_.]+)\s*\}`)
	reVarPrintf      = regexp.MustCompile(`^%([0-9]+\$)?[sdv]`)
	reVarDollar      = regexp.MustCompile(`^\$([A-Za-z_][A-Za-z0-9_]*)`)
	reVarAt          = regexp.MustCompile(`^@([A-Za-z_][A-Za-z0-9_]*)`)

	rePunctEllipsis = regexp.MustCompile(`^(?:…|\.\.\.)`)
	rePunctEmDash   = regexp.MustCompile(`^—`)
	rePunctEnDash   = regexp.MustCompile(`^–`)
	rePunctEntity   = regexp.MustCompile(`^&(hellip|mdash|ndash|ldquo|rdquo|lsquo|rsquo|nbsp|amp|quot|#\d+);`)
)

// void 标签天然自闭合，不参与嵌套栈。
var voidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true,
	"hr": true, "img": true, "input": true, "link": true, "meta": true,
	"param": true, "source": true, "track": true, "wbr": true,
}

type runeInfo struct {
	line   int
	column int
}

func buildRunePositions(text string) []runeInfo {
	positions := make([]runeInfo, len(text)+1)
	line, column := 1, 1
	for offset, r := range text {
		positions[offset] = runeInfo{line, column}
		if r == '\n' {
			line++
			column = 1
		} else {
			column++
		}
	}
	positions[len(text)] = runeInfo{line, column}
	return positions
}

func punctName(raw string) string {
	switch {
	case raw == "…" || raw == "...":
		return "ellipsis"
	case raw == "—":
		return "em_dash"
	case raw == "–":
		return "en_dash"
	default:
		return raw
	}
}

// Scan 按出现顺序提取文本中的全部占位符。
func Scan(text string) []Token {
	positions := buildRunePositions(text)
	tokens := make([]Token, 0)
	counters := map[Kind]int{}

	nextID := func(kind Kind) string {
		var prefix string
		switch {
		case kind == KindVariable:
			prefix = "v"
		case kind == KindPunct:
			prefix = "p"
		default:
			prefix = "t"
		}
		counters[kind]++
		return prefix + itoa(counters[kind])
	}

	add := func(kind Kind, name, raw string, start, end int) {
		pos := positions[start]
		tokens = append(tokens, Token{
			ID: nextID(kind), Kind: kind, Name: name, Raw: raw,
			Start: start, End: end, Line: pos.line, Column: pos.column,
		})
	}

	for i := 0; i < len(text); {
		rest := text[i:]

		if m := reTagSelf.FindStringSubmatch(rest); m != nil {
			add(KindTagSelf, m[1], m[0], i, i+len(m[0]))
			i += len(m[0])
			continue
		}
		if m := reTagClose.FindStringSubmatch(rest); m != nil {
			add(KindTagClose, m[1], m[0], i, i+len(m[0]))
			i += len(m[0])
			continue
		}
		if m := reTagOpen.FindStringSubmatch(rest); m != nil {
			kind := KindTagOpen
			if voidElements[m[1]] {
				kind = KindTagSelf
			}
			add(kind, m[1], m[0], i, i+len(m[0]))
			i += len(m[0])
			continue
		}

		matched := false
		for _, rule := range []struct {
			re   *regexp.Regexp
			kind Kind
		}{
			{reVarDollarBrace, KindVariable},
			{reVarDoubleBrace, KindVariable},
			{reVarBrace, KindVariable},
			{reVarPrintf, KindVariable},
			{reVarDollar, KindVariable},
			{reVarAt, KindVariable},
			{rePunctEllipsis, KindPunct},
			{rePunctEmDash, KindPunct},
			{rePunctEnDash, KindPunct},
			{rePunctEntity, KindPunct},
		} {
			if m := rule.re.FindStringSubmatch(rest); m != nil {
				name := m[0]
				if rule.kind == KindPunct {
					name = punctName(m[0])
				} else if len(m) > 1 && m[1] != "" {
					name = m[1]
				}
				add(rule.kind, name, m[0], i, i+len(m[0]))
				i += len(m[0])
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		i++
	}

	sort.SliceStable(tokens, func(a, b int) bool { return tokens[a].Start < tokens[b].Start })
	return tokens
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	pos := len(buf)
	for n > 0 {
		pos--
		buf[pos] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[pos:])
}
