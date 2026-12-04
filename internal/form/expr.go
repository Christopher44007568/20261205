package form

import (
	"fmt"
	"strconv"
)

// Refs returns every distinct field referenced by the expression, in first-use
// order. The same extraction powers the shared dependency graph, the
// satisfiability checker and incremental recomputation.
func Refs(e *Expr) []string {
	seen := map[string]bool{}
	var out []string
	var walk func(*Expr)
	walk = func(x *Expr) {
		if x == nil {
			return
		}
		switch x.Kind {
		case ExprRef:
			if !seen[x.Field] {
				seen[x.Field] = true
				out = append(out, x.Field)
			}
		case ExprNot:
			walk(x.Operand)
		case ExprAnd, ExprOr:
			for _, c := range x.Operands {
				walk(c)
			}
		case ExprCmp:
			walk(x.Left)
			walk(x.Right)
		}
	}
	walk(e)
	return out
}

// Eval evaluates the boolean expression against concrete field values.
// Missing fields evaluate as their zero value rather than erroring, so a form
// can be simulated before every field is filled.
func Eval(e *Expr, values map[string]any) (bool, error) {
	if e == nil {
		return true, nil
	}
	switch e.Kind {
	case ExprLit:
		b, ok := e.Value.(bool)
		if !ok {
			return false, fmt.Errorf("boolean position got literal %v", e.Value)
		}
		return b, nil
	case ExprRef:
		return truthy(values[e.Field]), nil
	case ExprNot:
		b, err := Eval(e.Operand, values)
		return !b, err
	case ExprAnd:
		for _, c := range e.Operands {
			b, err := Eval(c, values)
			if err != nil || !b {
				return false, err
			}
		}
		return true, nil
	case ExprOr:
		for _, c := range e.Operands {
			b, err := Eval(c, values)
			if err != nil {
				return false, err
			}
			if b {
				return true, nil
			}
		}
		return false, nil
	case ExprCmp:
		return evalCmp(e, values)
	default:
		return false, fmt.Errorf("unknown expression kind %q", e.Kind)
	}
}

func evalCmp(e *Expr, values map[string]any) (bool, error) {
	lv, err := evalScalar(e.Left, values)
	if err != nil {
		return false, err
	}
	rv, err := evalScalar(e.Right, values)
	if err != nil {
		return false, err
	}
	cmp, err := compare(lv, rv)
	if err != nil {
		return false, err
	}
	switch e.Op {
	case "eq":
		return cmp == 0, nil
	case "ne":
		return cmp != 0, nil
	case "gt":
		return cmp > 0, nil
	case "ge":
		return cmp >= 0, nil
	case "lt":
		return cmp < 0, nil
	case "le":
		return cmp <= 0, nil
	default:
		return false, fmt.Errorf("unknown comparator %q", e.Op)
	}
}

func evalScalar(e *Expr, values map[string]any) (any, error) {
	if e == nil {
		return nil, fmt.Errorf("empty scalar expression")
	}
	switch e.Kind {
	case ExprLit:
		return e.Value, nil
	case ExprRef:
		return values[e.Field], nil
	default:
		return nil, fmt.Errorf("scalar position got %q expression", e.Kind)
	}
}

// compare returns -1/0/1 for ordered scalars. Numbers compare numerically,
// strings and booleans support equality only.
func compare(a, b any) (int, error) {
	an, aok := toFloat(a)
	bn, bok := toFloat(b)
	if aok && bok {
		switch {
		case an < bn:
			return -1, nil
		case an > bn:
			return 1, nil
		default:
			return 0, nil
		}
	}
	if as, ok := a.(string); ok {
		if bs, ok := b.(string); ok {
			switch {
			case as < bs:
				return -1, nil
			case as > bs:
				return 1, nil
			default:
				return 0, nil
			}
		}
	}
	if ab, ok := a.(bool); ok {
		if bb, ok := b.(bool); ok {
			if ab == bb {
				return 0, nil
			}
			if !ab {
				return -1, nil
			}
			return 1, nil
		}
	}
	return 0, fmt.Errorf("cannot compare %v and %v", a, b)
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case jsonNumber:
		f, err := strconv.ParseFloat(string(n), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

// jsonNumber lets the checker treat json.Number-like payloads without importing
// encoding/json into the expression core.
type jsonNumber string

func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case float64:
		return t != 0
	default:
		return true
	}
}
