package form

// defaultEnumLimit bounds exhaustive enumeration so an unusually large form
// cannot turn analysis into an unbounded search. Past the limit the checker
// reports unknown instead of guessing.
const defaultEnumLimit = 100_000

// SatResult is the three-valued outcome of bounded enumeration.
type SatResult string

const (
	SatYes     SatResult = "sat"
	SatNo      SatResult = "unsat"
	SatUnknown SatResult = "unknown"
)

// Solver performs bounded exhaustive evaluation over finite field domains.
type Solver struct {
	def   *FormDef
	limit int
}

// NewSolver builds a solver whose domains are derived from field types,
// option lists and numeric bounds.
func NewSolver(d *FormDef) *Solver {
	return &Solver{def: d, limit: defaultEnumLimit}
}

// Satisfiable reports whether any assignment makes the expression true.
func (s *Solver) Satisfiable(e *Expr) SatResult {
	if e == nil {
		return SatYes
	}
	found, complete := s.enumerate(Refs(e), func(vals map[string]any) bool {
		ok, err := Eval(e, vals)
		return err == nil && ok
	})
	if found {
		return SatYes
	}
	if !complete {
		return SatUnknown
	}
	return SatNo
}

// Unsat is shorthand for "no satisfying assignment exists".
func (s *Solver) Unsat(e *Expr) bool {
	return s.Satisfiable(e) == SatNo
}

// Contradicts reports whether the two expressions are mutually exclusive,
// i.e. their conjunction has no satisfying assignment.
func (s *Solver) Contradicts(a, b *Expr) bool {
	// A truncated search cannot prove absence of a model, so unknown and sat
	// both mean "not proven contradictory".
	return s.Satisfiable(And(a, b)) == SatNo
}

// enumerate walks the cartesian product of the fields' domains. The callback
// returning true stops the search with a hit. The second result is false when
// the enumeration limit was reached before the space was exhausted.
func (s *Solver) enumerate(fields []string, hit func(map[string]any) bool) (bool, bool) {
	domains := make([][]any, len(fields))
	total := 1
	for i, id := range fields {
		domains[i] = s.domain(id)
		total *= len(domains[i])
		if total > s.limit {
			total = s.limit + 1
		}
	}

	values := map[string]any{}
	count := 0
	var rec func(int) bool
	rec = func(idx int) bool {
		if idx == len(fields) {
			count++
			return hit(values)
		}
		for _, v := range domains[idx] {
			values[fields[idx]] = v
			if rec(idx + 1) {
				return true
			}
			if count >= s.limit {
				return false
			}
		}
		return false
	}
	found := rec(0)
	return found, count < s.limit || total <= s.limit
}

// domain returns the representative finite domain of one field. The values are
// chosen to cover boundaries (numeric min/max, every select option) plus the
// empty/zero case, which is enough for the comparison language in use.
func (s *Solver) domain(fieldID string) []any {
	f := s.def.Field(fieldID)
	if f == nil {
		return []any{nil}
	}
	switch f.Type {
	case FieldBool:
		return []any{false, true}
	case FieldSelect:
		out := make([]any, 0, len(f.Options)+1)
		out = append(out, "")
		for _, o := range f.Options {
			out = append(out, o)
		}
		return out
	case FieldNumber:
		vals := map[float64]bool{0: true}
		if f.Min != nil {
			vals[*f.Min] = true
			vals[*f.Min+1] = true
		}
		if f.Max != nil {
			vals[*f.Max] = true
			vals[*f.Max-1] = true
		}
		if f.Min == nil && f.Max == nil {
			vals[1] = true
		}
		out := make([]any, 0, len(vals))
		for v := range vals {
			out = append(out, v)
		}
		return out
	default:
		return []any{"", "x"}
	}
}
