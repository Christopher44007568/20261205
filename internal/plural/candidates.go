package plural

import (
	"math/big"
	"sort"
)

// Candidate groups required by the boundary matrix.
const (
	GroupZero     = "zero"
	GroupNegative = "negative"
	GroupDecimal  = "decimal"
	GroupLarge    = "large"
	GroupInRange  = "in_range"
)

// Candidate is one input value with its exact written representation. The raw
// string is the identity: 0, -0, 0.0 and 0.00 are distinct candidates because
// the real zero and the number-format difference must not be merged.
type Candidate struct {
	ID         string      `json:"id"`
	Group      string      `json:"group"`
	Input      string      `json:"input"`
	FormatNote string      `json:"formatNote,omitempty"`
	Operands   OperandView `json:"operands"`
}

// OperandView is a JSON-friendly projection of the parsed CLDR operands.
type OperandView struct {
	N   string `json:"n"`
	I   string `json:"i"`
	F   string `json:"f"`
	T   string `json:"t"`
	V   int    `json:"v"`
	W   int    `json:"w"`
	Neg bool   `json:"negative"`
}

func viewOf(op *Operands) OperandView {
	return OperandView{
		N:   op.N.FloatString(op.V),
		I:   op.I.String(),
		F:   op.F.String(),
		T:   op.T.String(),
		V:   op.V,
		W:   op.W,
		Neg: op.Neg,
	}
}

type seed struct {
	group string
	input string
	note  string
}

// BuildCandidates generates the five boundary groups for a language. The
// in_range group is derived from the constants actually present in the
// language rules, so each language gets its own boundary neighbours in
// addition to the shared zero/negative/decimal/large groups.
func BuildCandidates(lang *Language) []Candidate {
	seeds := []seed{
		// Real zeros and formatted zeros stay separate on purpose.
		{GroupZero, "0", "integer zero"},
		{GroupZero, "-0", "negative-signed integer zero"},
		{GroupZero, "0.0", "zero with one visible fraction digit"},
		{GroupZero, "0.00", "zero with two visible fraction digits"},
		{GroupZero, "-0.0", "negative-signed formatted zero"},

		{GroupNegative, "-1", "negative unit"},
		{GroupNegative, "-2", "negative two"},
		{GroupNegative, "-5", "negative five"},
		{GroupNegative, "-21", "negative mod boundary (21)"},
		{GroupNegative, "-1.50", "negative decimal with trailing zero"},

		{GroupDecimal, "1.0", "integer value with fraction formatting"},
		{GroupDecimal, "1.5", "one and a half"},
		{GroupDecimal, "1.50", "same value, different fraction formatting"},
		{GroupDecimal, "0.5", "positive half below one"},
		{GroupDecimal, "-0.50", "negative half below zero"},

		// Values beyond float64-exact integer range, parsed with math/big.
		{GroupLarge, "100000000000000000000", "10^20 positive"},
		{GroupLarge, "100000000000000000001", "10^20 + 1"},
		{GroupLarge, "-100000000000000000000", "10^20 negative"},
		{GroupLarge, "99999999999999999999.99", "large decimal below 10^20"},
		{GroupLarge, "123456789012345678901234567890", "30-digit integer"},
	}

	for _, input := range inRangeInputs(lang) {
		seeds = append(seeds, seed{GroupInRange, input, "derived from rule boundaries"})
	}

	out := make([]Candidate, 0, len(seeds))
	seen := map[string]bool{}
	for index, s := range seeds {
		if seen[s.input] {
			continue
		}
		seen[s.input] = true
		op, err := ParseDecimal(s.input)
		if err != nil {
			continue
		}
		out = append(out, Candidate{
			ID:         candidateID(index, s.input),
			Group:      s.group,
			Input:      s.input,
			FormatNote: s.note,
			Operands:   viewOf(op),
		})
	}
	return out
}

func candidateID(index int, input string) string {
	return "c" + itoa(index) + "_" + sanitize(input)
}

func sanitize(input string) string {
	out := make([]byte, 0, len(input))
	for i := 0; i < len(input); i++ {
		c := input[i]
		switch {
		case c >= '0' && c <= '9':
			out = append(out, c)
		case c == '-':
			out = append(out, 'n')
		case c == '.':
			out = append(out, 'd')
		default:
			out = append(out, '_')
		}
	}
	return string(out)
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	pos := len(buf)
	for v > 0 {
		pos--
		buf[pos] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[pos:])
}

// inRangeInputs collects every integer literal used in i/n relations plus a
// small 0..25 boundary scan that exercises mod-10/mod-100 rule branches.
func inRangeInputs(lang *Language) []string {
	literals := map[string]bool{}
	for _, cr := range lang.Rules {
		if cr.rule == nil {
			continue
		}
		for _, and := range cr.rule.Or {
			for _, rel := range and.Relations {
				if rel.Operand != 'i' && rel.Operand != 'n' {
					continue
				}
				for _, r := range rel.Ranges {
					literals[r.Lo.String()] = true
					literals[r.Hi.String()] = true
				}
			}
		}
	}

	values := make([]*big.Int, 0, len(literals)+26)
	for lit := range literals {
		v, ok := new(big.Int).SetString(lit, 10)
		if ok && v.Sign() >= 0 {
			values = append(values, v)
		}
	}
	for i := int64(0); i <= 25; i++ {
		values = append(values, big.NewInt(i))
	}

	sort.Slice(values, func(a, b int) bool {
		return values[a].Cmp(values[b]) < 0
	})

	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, v := range values {
		s := v.String()
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
