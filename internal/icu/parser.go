package icu

import (
	"strings"
)

type parser struct {
	src []rune
	pos int
	// pound is true while reading a plural branch where '#' means the number.
	pound bool
}

// Parse parses an ICU message into an ordered list of nodes.
func Parse(src string) ([]Node, error) {
	p := &parser{src: []rune(src)}
	nodes, err := p.readMessage(true)
	if err != nil {
		return nil, err
	}
	if p.pos != len(p.src) {
		return nil, Error{Message: "unexpected '}'", Pos: p.pos}
	}
	return nodes, nil
}

// readMessage reads until the closing '}' of the current argument, or EOF
// when top is true. poundAllowed marks a plural branch where '#' is special.
func (p *parser) readMessage(top bool) ([]Node, error) {
	var nodes []Node
	var literal strings.Builder
	flush := func() {
		if literal.Len() > 0 {
			nodes = append(nodes, Node{Kind: KindLiteral, Text: literal.String()})
			literal.Reset()
		}
	}
	for p.pos < len(p.src) {
		ch := p.src[p.pos]
		switch ch {
		case '}':
			if top {
				return nil, Error{Message: "unexpected '}'", Pos: p.pos}
			}
			flush()
			return nodes, nil
		case '{':
			flush()
			arg, err := p.readArgument()
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, arg)
		case '\'':
			text, err := p.readQuote()
			if err != nil {
				return nil, err
			}
			literal.WriteString(text)
		case '#':
			if p.pound {
				flush()
				nodes = append(nodes, Node{Kind: KindPound, Pos: p.pos})
				p.pos++
			} else {
				literal.WriteRune('#')
				p.pos++
			}
		default:
			literal.WriteRune(ch)
			p.pos++
		}
	}
	if !top {
		return nil, Error{Message: "unclosed '{': missing '}'", Pos: p.pos}
	}
	flush()
	return nodes, nil
}

// readQuote handles ICU escaping: ” -> ', '{” -> literal {,
// and a pair of single quotes wraps literal text.
func (p *parser) readQuote() (string, error) {
	start := p.pos
	p.pos++ // consume opening quote
	var out strings.Builder
	for p.pos < len(p.src) {
		ch := p.src[p.pos]
		if ch == '\'' {
			if p.pos+1 < len(p.src) && p.src[p.pos+1] == '\'' {
				out.WriteRune('\'')
				p.pos += 2
				continue
			}
			p.pos++ // closing quote
			return out.String(), nil
		}
		out.WriteRune(ch)
		p.pos++
	}
	return "", Error{Message: "unterminated quoted literal", Pos: start}
}
