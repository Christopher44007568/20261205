package mediaquery

import (
	"fmt"
	"regexp"
	"strings"
)

// supportedFeatures maps feature name -> value kind.
var supportedFeatures = map[string]string{
	"orientation":            "enum:portrait,landscape",
	"prefers-contrast":       "enum:no-preference,more,less,custom",
	"forced-colors":          "enum:none,active",
	"prefers-reduced-motion": "enum:no-preference,reduce",
	"pointer":                "enum:none,coarse,fine",
	"any-pointer":            "enum:none,coarse,fine",
	"hover":                  "enum:none,hover",
	"any-hover":              "enum:none,hover",
	"width":                  "length",
	"min-width":              "length",
	"max-width":              "length",
}

var lengthRe = regexp.MustCompile(`^-?\d+(?:\.\d+)?(?:px|em|rem|%)?$`)

// Parse validates a full media query list and returns its structured form.
func Parse(input string) (*Group, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return nil, fmt.Errorf("empty media query")
	}
	tokens, err := tokenize(trimmed)
	if err != nil {
		return nil, err
	}
	p := &parser{tokens: tokens}
	group := &Group{}
	for {
		q, err := p.parseQuery()
		if err != nil {
			return nil, err
		}
		group.Queries = append(group.Queries, *q)
		if p.peek() == nil {
			break
		}
		if p.peek().kind != tkComma {
			return nil, fmt.Errorf("expected ',' between media queries, got %q", p.peek().text)
		}
		p.next()
		if p.peek() == nil {
			return nil, fmt.Errorf("trailing comma without a following media query")
		}
	}
	if err := group.validate(); err != nil {
		return nil, err
	}
	return group, nil

}

type parser struct {
	tokens []token
	pos    int
}

func (p *parser) peek() *token {
	if p.pos >= len(p.tokens) {
		return nil
	}
	return &p.tokens[p.pos]
}

func (p *parser) next() *token {
	t := p.peek()
	if t != nil {
		p.pos++
	}
	return t
}

func (p *parser) parseQuery() (*Query, error) {
	q := &Query{MediaType: "all"}
	t := p.peek()
	if t != nil && t.kind == tkIdent {
		switch t.text {
		case "screen", "print", "all":
			q.MediaType = t.text
			p.next()
		case "and", "or", "not", "only":
			return nil, fmt.Errorf("media query prefix %q is not supported", t.text)
		}
	}
	if q.MediaType != "all" && p.peek() != nil && p.peek().kind == tkIdent {
		if p.peek().text == "and" {
			p.next()
		}
	}
	for {
		t = p.peek()
		if t == nil || t.kind == tkComma {
			break
		}
		if t.kind == tkIdent && t.text == "and" {
			p.next()
			if next := p.peek(); next == nil || next.kind == tkComma {
				return nil, fmt.Errorf("dangling 'and' without a following feature")
			}
			t = p.peek()
		}
		f, err := p.parseFeature()
		if err != nil {
			return nil, err
		}
		q.Features = append(q.Features, *f)
	}
	if len(q.Features) == 0 && q.MediaType == "all" {
		return nil, fmt.Errorf("media query contains no media feature")
	}
	return q, nil
}

func (p *parser) parseFeature() (*Feature, error) {
	t := p.next()
	if t == nil || t.kind != tkLParen {
		if t == nil {
			return nil, fmt.Errorf("expected '(' before media feature")
		}
		return nil, fmt.Errorf("expected media feature in parentheses, got %q", t.text)
	}
	nameTok := p.next()
	if nameTok == nil || nameTok.kind != tkIdent {
		return nil, fmt.Errorf("expected media feature name after '('")
	}
	name := nameTok.text
	op := ":"
	switch p.peek().kind {
	case tkColon:
		p.next()
	case tkCompare:
		op = p.next().text
	default:
		return nil, fmt.Errorf("feature %q requires ':' or a comparison operator", name)
	}
	valTok := p.next()
	if valTok == nil || (valTok.kind != tkIdent && valTok.kind != tkNumber) {
		return nil, fmt.Errorf("feature %q requires a value", name)
	}
	if close := p.next(); close == nil || close.kind != tkRParen {
		return nil, fmt.Errorf("feature %q is missing closing ')'", name)
	}
	return &Feature{Name: name, Op: op, Value: valTok.text, Raw: canonicalRaw(name, op, valTok.text)}, nil
}

func canonicalRaw(name, op, value string) string {
	if op == ":" {
		return name + ": " + value
	}
	return name + " " + op + " " + value
}

func (g *Group) validate() error {
	for qi := range g.Queries {
		q := &g.Queries[qi]
		seen := map[string]bool{}
		for _, f := range q.Features {
			spec, ok := supportedFeatures[f.Name]
			if !ok {
				return fmt.Errorf("unsupported media feature %q", f.Name)
			}
			if strings.HasPrefix(spec, "enum:") {
				allowed := strings.Split(strings.TrimPrefix(spec, "enum:"), ",")
				okName := false
				for _, a := range allowed {
					if f.Value == a {
						okName = true
					}
				}
				if !okName {
					return fmt.Errorf("feature %q does not accept value %q", f.Name, f.Value)
				}
				if f.Op != ":" {
					return fmt.Errorf("feature %q is discrete and only supports ':'", f.Name)
				}
			} else if !lengthRe.MatchString(f.Value) {
				return fmt.Errorf("feature %q requires a length value, got %q", f.Name, f.Value)
			}
			key := f.Name + " " + f.Op + " " + f.Value
			if seen[key] {
				return fmt.Errorf("duplicate condition (%s)", f.Raw)
			}
			seen[key] = true
		}
	}
	return nil
}
