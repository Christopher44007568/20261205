package plural

import (
	"fmt"
	"math/big"
	"strings"
)

// Relation operators following UTS #35:
//
//	"="   is
//	"!="  is not
//	"%"   within
//	"!%"  not within
type Relation struct {
	Operand byte   // n, i, f, t, v, w
	Mod     int64  // 0 means no "mod" expression
	Op      string // "=", "!=", "%", "!%"
	Ranges  []IntRange
}

// IntRange is a closed integer interval. Single values have Lo == Hi.
type IntRange struct {
	Lo *big.Int
	Hi *big.Int
}

type AndCondition struct {
	Relations []Relation
}

// Rule is one parsed plural condition ("or" of "and" groups).
type Rule struct {
	Source string
	Or     []AndCondition
}

// ParseRule parses a single CLDR plural condition without a category label,
// for example "v = 0 and i % 10 = 1 and i % 100 != 11".
func ParseRule(src string) (*Rule, error) {
	tokens, err := tokenize(src)
	if err != nil {
		return nil, err
	}
	p := &parser{tokens: tokens}
	rule, err := p.parseRule()
	if err != nil {
		return nil, err
	}
	if p.pos != len(p.tokens) {
		return nil, fmt.Errorf("plural: unexpected token %q", p.tokens[p.pos].text)
	}
	rule.Source = strings.TrimSpace(src)
	return rule, nil
}

type tokenKind int

const (
	tkWord tokenKind = iota
	tkNumber
	tkOp
	tkComma
	tkDotDot
)

type token struct {
	kind tokenKind
	text string
}

func tokenize(src string) ([]token, error) {
	var out []token
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == ',':
			out = append(out, token{tkComma, ","})
			i++
		case c == '=':
			out = append(out, token{tkOp, "="})
			i++
		case c == '!':
			if i+1 < len(src) && src[i+1] == '=' {
				out = append(out, token{tkOp, "!="})
				i += 2
			} else if i+1 < len(src) && src[i+1] == '%' {
				out = append(out, token{tkOp, "!%"})
				i += 2
			} else {
				return nil, fmt.Errorf("plural: dangling '!' at %d", i)
			}
		case c == '%':
			out = append(out, token{tkOp, "%"})
			i++
		case c == '.':
			if i+1 < len(src) && src[i+1] == '.' {
				out = append(out, token{tkDotDot, ".."})
				i += 2
			} else {
				return nil, fmt.Errorf("plural: unexpected '.' at %d", i)
			}
		case c >= '0' && c <= '9':
			j := i
			for j < len(src) && src[j] >= '0' && src[j] <= '9' {
				j++
			}
			if j < len(src) && src[j] == '.' && j+1 < len(src) &&
				src[j+1] >= '0' && src[j+1] <= '9' {
				j++
				for j < len(src) && src[j] >= '0' && src[j] <= '9' {
					j++
				}
			}
			out = append(out, token{tkNumber, src[i:j]})
			i = j
		case isLetter(c):
			j := i
			for j < len(src) && isLetter(src[j]) {
				j++
			}
			out = append(out, token{tkWord, src[i:j]})
			i = j
		default:
			return nil, fmt.Errorf("plural: unexpected character %q at %d", c, i)
		}
	}
	return out, nil
}

func isLetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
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

func (p *parser) next() token {
	t := p.tokens[p.pos]
	p.pos++
	return t
}

func (p *parser) parseRule() (*Rule, error) {
	rule := &Rule{}
	for {
		and, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		rule.Or = append(rule.Or, and)
		t := p.peek()
		if t != nil && t.kind == tkWord && t.text == "or" {
			p.next()
			continue
		}
		return rule, nil
	}
}

func (p *parser) parseAnd() (AndCondition, error) {
	var cond AndCondition
	for {
		rel, err := p.parseRelation()
		if err != nil {
			return cond, err
		}
		cond.Relations = append(cond.Relations, rel)
		t := p.peek()
		if t != nil && t.kind == tkWord && t.text == "and" {
			p.next()
			continue
		}
		return cond, nil
	}
}

func (p *parser) parseRelation() (Relation, error) {
	rel := Relation{}
	t := p.peek()
	if t == nil || t.kind != tkWord || len(t.text) != 1 {
		return rel, fmt.Errorf("plural: expected operand, got %v", t)
	}
	operand := t.text[0]
	if !strings.ContainsRune("niftvw", rune(operand)) {
		return rel, fmt.Errorf("plural: unknown operand %q", t.text)
	}
	rel.Operand = operand
	p.next()

	// Two distinct CLDR constructs share '%':
	//   "i % 100 = 1"  -> mod prefix followed by a divisor and a comparison
	//   "i % 12..14"   -> within operator directly followed by a range list.
	if w := p.peek(); w != nil && w.kind == tkOp && (w.text == "%" || w.text == "!%") {
		p.next()
		next := p.peek()
		if w.text == "!%" {
			// "i !% 12..14" is a not-within relation directly before ranges.
			rel.Op = "!%"
		} else if next != nil && next.kind == tkNumber &&
			p.pos+1 < len(p.tokens) && p.tokens[p.pos+1].kind == tkOp {
			// "i % 10 = 1": a comparison after the divisor means mod.
			num, err := p.expectNumber()
			if err != nil {
				return rel, err
			}
			rel.Mod = num
			op := p.peek()
			if op == nil || op.kind != tkOp {
				return rel, fmt.Errorf("plural: expected comparison after mod")
			}
			rel.Op = op.text
			p.next()
		} else {
			// "i % 3..5": within relation, the number belongs to the range.
			rel.Op = "%"
		}
	} else {
		op := p.peek()
		if op == nil || op.kind != tkOp {
			return rel, fmt.Errorf("plural: expected relation operator after operand")
		}
		rel.Op = op.text
		p.next()
	}

	ranges, err := p.parseRangeList()
	if err != nil {
		return rel, err
	}
	rel.Ranges = ranges
	return rel, nil
}

func (p *parser) expectNumber() (int64, error) {
	t := p.peek()
	if t == nil || t.kind != tkNumber {
		return 0, fmt.Errorf("plural: expected number, got %v", t)
	}
	p.next()
	v := new(big.Int)
	if _, ok := v.SetString(t.text, 10); !ok {
		return 0, fmt.Errorf("plural: mod divisor must be integral, got %q", t.text)
	}
	if !v.IsInt64() {
		return 0, fmt.Errorf("plural: mod divisor out of range: %q", t.text)
	}
	return v.Int64(), nil
}

func (p *parser) parseRangeList() ([]IntRange, error) {
	var ranges []IntRange
	for {
		first := p.peek()
		if first == nil || first.kind != tkNumber {
			return nil, fmt.Errorf("plural: expected value in range list, got %v", first)
		}
		lo, ok := new(big.Int).SetString(first.text, 10)
		if !ok {
			return nil, fmt.Errorf("plural: invalid integer %q", first.text)
		}
		p.next()
		hi := lo
		if d := p.peek(); d != nil && d.kind == tkDotDot {
			p.next()
			second := p.peek()
			if second == nil || second.kind != tkNumber {
				return nil, fmt.Errorf("plural: expected upper bound after '..'")
			}
			hi, ok = new(big.Int).SetString(second.text, 10)
			if !ok {
				return nil, fmt.Errorf("plural: invalid integer %q", second.text)
			}
			p.next()
		}
		if hi.Cmp(lo) < 0 {
			return nil, fmt.Errorf("plural: inverted range %s..%s", lo, hi)
		}
		ranges = append(ranges, IntRange{Lo: lo, Hi: hi})
		if c := p.peek(); c != nil && c.kind == tkComma {
			p.next()
			continue
		}
		return ranges, nil
	}
}
