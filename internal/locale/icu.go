package locale

import (
	"sort"
	"unicode"
)

// PluralRef 描述消息中一个 plural/selectordinal 结构。
type PluralRef struct {
	Arg  string
	Tags []string // 按出现顺序收集，比较时去重排序
}

type icuScanner struct {
	text   string
	pos    int
	vars   map[string]struct{}
	plural []PluralRef
}

// ScanMessage 一次扫描同时提取消息变量与复数结构。
// 递归下降处理嵌套 {}，正确处理 ICU 转义 ” 与 '{'。
func ScanMessage(text string) (vars []string, plurals []PluralRef) {
	s := &icuScanner{text: text, vars: map[string]struct{}{}}
	s.scanMessage()
	return sortedKeys(s.vars), s.plural
}

// ScanVariables 提取 ICU MessageFormat 消息变量名（含嵌套子消息变量）。
// plural 标签（one、other、=0 等）在选项位置解析，不会被当成变量。
func ScanVariables(text string) []string {
	vars, _ := ScanMessage(text)
	return vars
}

// ScanPlurals 提取 plural 与 selectordinal 结构及其分类标签，
// 标签含具名分类（zero/one/two/few/many/other）与精确匹配（=0、=1）。
func ScanPlurals(text string) []PluralRef {
	_, refs := ScanMessage(text)
	return refs
}

// scanMessage 扫描一层消息文本，遇到匹配本层的 '}' 时返回给调用方。
func (s *icuScanner) scanMessage() {
	n := len(s.text)
	for s.pos < n {
		ch := s.text[s.pos]
		switch {
		case ch == '\'':
			s.skipQuoted()
		case ch == '{':
			s.scanArgument()
		case ch == '}':
			s.pos++
			return
		default:
			s.pos++
		}
	}
}

// scanArgument 在 s.pos 指向 '{' 时被调用，消费到匹配本参数的 '}' 之后。
func (s *icuScanner) scanArgument() {
	s.pos++ // 消费 '{'
	s.skipSpaces()
	if s.pos >= len(s.text) || !isIdentStart(rune(s.text[s.pos])) {
		s.skipBalanced(1)
		return
	}
	name, _ := s.readIdent()
	s.vars[name] = struct{}{}
	s.skipSpaces()

	if s.pos >= len(s.text) || s.text[s.pos] != ',' {
		s.skipBalanced(1) // 简单变量 {name}
		return
	}
	s.pos++ // 消费 ','
	s.skipSpaces()
	kind, _ := s.readIdent()
	s.skipSpaces()

	if kind == "plural" || kind == "selectordinal" {
		s.scanPluralBody(name)
		return
	}
	s.skipBalanced(1) // date/number/select 等其他格式
}

// scanPluralBody 解析 plural 选项直到匹配的 '}'，
// 每个选项子消息递归调用 scanMessage，因此内部变量仍会被收集。
func (s *icuScanner) scanPluralBody(arg string) {
	var tags []string
	n := len(s.text)
	for s.pos < n {
		s.skipSpaces()
		if s.pos >= n {
			break
		}
		if s.text[s.pos] == '}' {
			s.pos++
			s.plural = append(s.plural, PluralRef{Arg: arg, Tags: tags})
			return
		}
		tag := s.readPluralTag()
		if tag == "" {
			s.pos++
			continue
		}
		tags = append(tags, tag)
		s.skipSpaces()
		if s.pos < n && s.text[s.pos] == '{' {
			s.pos++
			s.scanMessage() // 消费选项子消息，停在其子消息 '}' 之后
		}
	}
	s.plural = append(s.plural, PluralRef{Arg: arg, Tags: tags})
}

// skipBalanced 在 depth 个未闭合 '{' 的前提下前进到全部匹配的 '}' 之后，
// 途中遇到嵌套参数仍递归扫描，保证其中变量不丢失。
func (s *icuScanner) skipBalanced(depth int) {
	n := len(s.text)
	for s.pos < n && depth > 0 {
		switch s.text[s.pos] {
		case '\'':
			s.skipQuoted()
		case '{':
			s.scanArgument()
		case '}':
			depth--
			s.pos++
		default:
			s.pos++
		}
	}
}

func (s *icuScanner) readPluralTag() string {
	n := len(s.text)
	start := s.pos
	if s.text[s.pos] == '=' {
		s.pos++
		digits := s.pos
		for s.pos < n && s.text[s.pos] >= '0' && s.text[s.pos] <= '9' {
			s.pos++
		}
		if s.pos == digits {
			return ""
		}
		return s.text[start:s.pos]
	}
	if isIdentStart(rune(s.text[s.pos])) {
		tag, _ := s.readIdent()
		return tag
	}
	return ""
}

func (s *icuScanner) skipQuoted() {
	n := len(s.text)
	if s.pos+1 < n && s.text[s.pos] == '\'' && s.text[s.pos+1] == '\'' {
		s.pos += 2
		return
	}
	s.pos++
	for s.pos < n {
		if s.text[s.pos] == '\'' {
			s.pos++
			return
		}
		s.pos++
	}
}

func (s *icuScanner) readIdent() (string, int) {
	start := s.pos
	n := len(s.text)
	for s.pos < n && isIdentPart(rune(s.text[s.pos])) {
		s.pos++
	}
	return s.text[start:s.pos], s.pos
}

func (s *icuScanner) skipSpaces() {
	for s.pos < len(s.text) && unicode.IsSpace(rune(s.text[s.pos])) {
		s.pos++
	}
}

func isIdentStart(r rune) bool {
	return r == '_' || r == '$' || unicode.IsLetter(r)
}

func isIdentPart(r rune) bool {
	return isIdentStart(r) || unicode.IsDigit(r) || r == '-'
}

func sortedKeys(set map[string]struct{}) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func uniqueSorted(in []string) []string {
	set := make(map[string]struct{}, len(in))
	for _, v := range in {
		set[v] = struct{}{}
	}
	return sortedKeys(set)
}
