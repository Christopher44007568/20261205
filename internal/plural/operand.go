package plural

import (
	"errors"
	"math/big"
	"strings"
)

// Operands are the CLDR plural operands described in
// https://www.unicode.org/reports/tr35/tr35-numbers.html#Plural_Operand_Meanings
//
// N is kept as a precise rational (Num/Den) so that integer operands such as
// I and the modulus operands never suffer from binary floating point drift.
type Operands struct {
	N   big.Rat // absolute value of the numeric value
	I   big.Int // integer digits of N
	F   big.Int // visible fraction digits, including trailing zeros
	T   big.Int // significant fraction digits (F without trailing zeros)
	V   int     // number of visible fraction digits
	W   int     // number of fraction digits without trailing zeros
	Neg bool    // whether the original value was negative
}

// ParseDecimal parses a signed fixed-point decimal string such as "0",
// "-0.0", "1.50" or "100000000000000000000.000". Scientific notation and
// non-canonical inputs are rejected on purpose: the boundary matrix wants to
// keep the exact written representation (a real zero and a formatted zero are
// different candidates and must never be merged).
func ParseDecimal(s string) (*Operands, error) {
	raw := s
	neg := false
	if strings.HasPrefix(raw, "-") {
		neg = true
		raw = raw[1:]
	} else if strings.HasPrefix(raw, "+") {
		raw = raw[1:]
	}
	if raw == "" {
		return nil, errors.New("plural: empty number")
	}
	intPart := raw
	fracPart := ""
	if dot := strings.IndexByte(raw, '.'); dot >= 0 {
		intPart = raw[:dot]
		fracPart = raw[dot+1:]
		if dot == len(raw)-1 {
			return nil, errors.New("plural: dangling decimal point")
		}
	}
	if intPart == "" {
		intPart = "0"
	}
	if !allDigits(intPart) || (fracPart != "" && !allDigits(fracPart)) {
		return nil, errors.New("plural: invalid decimal: " + s)
	}

	significantFrac := strings.TrimRight(fracPart, "0")

	op := &Operands{
		V:   len(fracPart),
		W:   len(significantFrac),
		Neg: neg,
	}
	if _, ok := op.I.SetString(intPart, 10); !ok {
		return nil, errors.New("plural: invalid integer part: " + s)
	}
	if fracPart != "" {
		if _, ok := op.F.SetString(fracPart, 10); !ok {
			return nil, errors.New("plural: invalid fraction part: " + s)
		}
	}
	if significantFrac != "" {
		if _, ok := op.T.SetString(significantFrac, 10); !ok {
			return nil, errors.New("plural: invalid significant fraction: " + s)
		}
	}

	den := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(op.V)), nil)
	num := new(big.Int).Mul(&op.I, den)
	num.Add(num, &op.F)
	op.N.SetFrac(num, den)
	return op, nil
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// Modulo returns operand mod m as a non-negative big.Int. Operands used with
// the CLDR "mod" relation are always integral (n, i, f, t, v, w).
func Modulo(operand *big.Int, m int64) *big.Int {
	r := new(big.Int).Mod(operand, big.NewInt(m))
	if r.Sign() < 0 {
		r.Add(r, big.NewInt(m))
	}
	return r
}
