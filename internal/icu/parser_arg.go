package icu

import (
	"strconv"
	"strings"
)

// readArgument assumes the opening '{' has not been consumed.
func (p *parser) readArgument() (Node, error) {
	start := p.pos
	p.pos++ // consume '{'
	name := strings.TrimSpace(p.readToken())
	if name == "" {
		return Node{}, Error{Message: "missing variable name", Pos: start}
	}
	p.skipSpaces()
	if p.pos >= len(p.src) {
		return Node{}, Error{Message: "unclosed '{'", Pos: start}
	}
	if p.src[p.pos] == '}' {
		p.pos++
		return Node{Kind: KindVar, Name: name, Pos: start}, nil
	}
	if p.src[p.pos] != ',' {
		return Node{}, Error{Message: "expected ',' after variable name", Pos: p.pos}
	}
	p.pos++
	p.skipSpaces()
	kind := p.readToken()
	p.skipSpaces()
	if p.pos < len(p.src) && p.src[p.pos] == ',' {
		p.pos++
	}
	switch kind {
	case "plural", "select":
		return p.readBranch(name, kind, start)
	default:
		return Node{}, Error{Message: "unsupported argument type '" + kind + "'", Pos: p.pos}
	}
}

func (p *parser) readBranch(name, kind string, start int) (Node, error) {
	node := Node{Name: name, Pos: start}
	if kind == "plural" {
		node.Kind = KindPlural
	} else {
		node.Kind = KindSelect
	}
	p.skipSpaces()
	// plural accepts an optional offset: n token before branches.
	if kind == "plural" {
		for p.matchWord("offset:") {
			p.skipSpaces()
			tok := p.readToken()
			n, err := strconv.Atoi(strings.TrimSpace(tok))
			if err != nil {
				return Node{}, Error{Message: "invalid plural offset", Pos: p.pos}
			}
			node.Offset = n
			p.skipSpaces()
		}
	}
	for {
		p.skipSpaces()
		if p.pos >= len(p.src) {
			return Node{}, Error{Message: "unclosed plural/select argument", Pos: start}
		}
		if p.src[p.pos] == '}' {
			p.pos++
			if len(node.Options) == 0 {
				return Node{}, Error{Message: kind + " argument has no branches", Pos: start}
			}
			return node, nil
		}
		if p.src[p.pos] == ',' {
			p.pos++
			p.skipSpaces()
		}
		selStart := p.pos
		selector := strings.TrimSpace(p.readToken())
		if selector == "" {
			return Node{}, Error{Message: "missing branch selector", Pos: selStart}
		}
		if kind == "plural" && !validPluralSelector(selector) {
			return Node{}, Error{Message: "invalid plural selector '" + selector + "'", Pos: selStart}
		}
		p.skipSpaces()
		if p.pos >= len(p.src) || p.src[p.pos] != '{' {
			return Node{}, Error{Message: "branch '" + selector + "' must start with '{'", Pos: p.pos}
		}
		p.pos++ // consume branch '{'
		prevPound := p.pound
		p.pound = kind == "plural"
		branch, err := p.readMessage(false)
		p.pound = prevPound
		if err != nil {
			return Node{}, err
		}
		if p.pos >= len(p.src) || p.src[p.pos] != '}' {
			return Node{}, Error{Message: "missing '}' closing branch '" + selector + "'", Pos: p.pos}
		}
		p.pos++ // consume branch '}'
		node.Options = append(node.Options, Option{Selector: selector, Nodes: branch, Pos: selStart})
	}
}

func validPluralSelector(s string) bool {
	switch s {
	case "zero", "one", "two", "few", "many", "other":
		return true
	}
	if len(s) > 1 && s[0] == '=' {
		if _, err := strconv.Atoi(s[1:]); err == nil {
			return true
		}
	}
	return false
}

// readToken reads up to the next structural character or whitespace.
func (p *parser) readToken() string {
	start := p.pos
	for p.pos < len(p.src) {
		switch p.src[p.pos] {
		case '{', '}', ',', ' ', '\t', '\n', '\r':
			return string(p.src[start:p.pos])
		}
		p.pos++
	}
	return string(p.src[start:p.pos])
}

func (p *parser) skipSpaces() {
	for p.pos < len(p.src) {
		switch p.src[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
		default:
			return
		}
	}
}

func (p *parser) matchWord(w string) bool {
	r := []rune(w)
	if p.pos+len(r) > len(p.src) {
		return false
	}
	for i, ch := range r {
		if p.src[p.pos+i] != ch {
			return false
		}
	}
	p.pos += len(r)
	return true
}
