package plural

import (
	"fmt"
	"math/big"
	"strings"
)

// RelationTrace records the evaluation of one relation inside a rule so the
// exported matrix can explain exactly why a candidate matched.
type RelationTrace struct {
	Source string `json:"source"`
	Actual string `json:"actualValue"`
	Passed bool   `json:"passed"`
}

// Match describes the evaluation of one rule against one candidate.
type Match struct {
	RuleSource string          `json:"ruleSource"`
	Matched    bool            `json:"matched"`
	Traces     []RelationTrace `json:"traces"`
}

func operandValue(op *Operands, name byte) (*big.Int, string, error) {
	switch name {
	case 'n', 'i':
		return new(big.Int).Set(&op.I), op.N.FloatString(op.V), nil
	case 'f':
		return new(big.Int).Set(&op.F), op.F.String(), nil
	case 't':
		return new(big.Int).Set(&op.T), op.T.String(), nil
	case 'v':
		return big.NewInt(int64(op.V)), fmt.Sprintf("%d", op.V), nil
	case 'w':
		return big.NewInt(int64(op.W)), fmt.Sprintf("%d", op.W), nil
	default:
		return nil, "", fmt.Errorf("plural: unknown operand %q", name)
	}
}

func relationSource(rel Relation) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%c", rel.Operand)
	if rel.Mod != 0 {
		fmt.Fprintf(&b, " mod %d", rel.Mod)
	}
	b.WriteByte(' ')
	switch rel.Op {
	case "=":
		b.WriteString("=")
	case "!=":
		b.WriteString("!=")
	case "%":
		b.WriteString("%")
	case "!%":
		b.WriteString("!%")
	}
	b.WriteByte(' ')
	parts := make([]string, 0, len(rel.Ranges))
	for _, r := range rel.Ranges {
		if r.Lo.Cmp(r.Hi) == 0 {
			parts = append(parts, r.Lo.String())
		} else {
			parts = append(parts, r.Lo.String()+".."+r.Hi.String())
		}
	}
	b.WriteString(strings.Join(parts, ","))
	return b.String()
}

// EvaluateRule evaluates the whole rule (OR of AND groups) and returns full
// per-relation traces.
func EvaluateRule(rule *Rule, op *Operands) Match {
	match := Match{RuleSource: rule.Source}
	overall := false
	for _, and := range rule.Or {
		groupMatched := true
		for _, rel := range and.Relations {
			trace := evaluateRelation(rel, op)
			match.Traces = append(match.Traces, trace)
			if !trace.Passed {
				groupMatched = false
			}
		}
		if groupMatched {
			overall = true
		}
	}
	match.Matched = overall
	return match
}

func evaluateRelation(rel Relation, op *Operands) RelationTrace {
	trace := RelationTrace{Source: relationSource(rel)}
	value, display, err := operandValue(op, rel.Operand)
	if err != nil {
		trace.Passed = false
		trace.Actual = "error: " + err.Error()
		return trace
	}
	if rel.Mod != 0 {
		if rel.Operand == 'n' || rel.Operand == 'i' || rel.Operand == 'f' || rel.Operand == 't' {
			value = Modulo(value, rel.Mod)
			display = value.String()
		}
	}

	inRange := false
	for _, r := range rel.Ranges {
		if value.Cmp(r.Lo) >= 0 && value.Cmp(r.Hi) <= 0 {
			inRange = true
			break
		}
	}

	switch rel.Op {
	case "=", "%":
		// For the integral operands used by these rules (i, f, t, v, w and
		// the integer projection of n), "is" and "within" a range coincide.
		trace.Passed = inRange
	case "!=", "!%":
		trace.Passed = !inRange
	}
	trace.Actual = display
	return trace
}
