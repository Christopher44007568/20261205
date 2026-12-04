package number

import (
	"encoding/json"
	"errors"
	"math/big"
	"strings"
)

// Decimal is an exact signed base-10 value.
//
// The represented value is: sign(coeff) * coeff * 10^(-scale). coeff is always
// stored without a sign; a zero value always has neg == false.
type Decimal struct {
	coeff *big.Int
	neg   bool
	scale int
}

// zeroDecimal returns the canonical zero (scale 0, non-negative).
func zeroDecimal() Decimal {
	return Decimal{coeff: new(big.Int), neg: false, scale: 0}
}

// newDecimal builds a value from an unsigned digit string and a fraction scale.
// The result is normalized so trailing fractional zeros are removed.
func newDecimal(negative bool, integerPart, fractionPart string) (Decimal, error) {
	digits := integerPart + fractionPart
	coeff, ok := new(big.Int).SetString(digits, 10)
	if !ok || digits == "" {
		return Decimal{}, errors.New("number: invalid decimal digits")
	}
	d := Decimal{coeff: coeff, neg: negative, scale: len(fractionPart)}
	d.normalize()
	if d.IsZero() {
		d.neg = false
	}
	return d, nil
}

// parseCanonical parses a canonical string produced by Decimal.String.
func parseCanonical(s string) (Decimal, error) {
	neg := false
	switch {
	case strings.HasPrefix(s, "-"):
		neg = true
		s = s[1:]
	case strings.HasPrefix(s, "+"):
		s = s[1:]
	}
	parts := strings.Split(s, ".")
	if len(parts) > 2 || parts[0] == "" {
		return Decimal{}, errors.New("number: invalid canonical decimal")
	}
	intPart := parts[0]
	frac := ""
	if len(parts) == 2 {
		frac = parts[1]
	}
	return newDecimal(neg, intPart, frac)
}

// normalize removes trailing zeros from the fractional part.
func (d *Decimal) normalize() {
	ten := big.NewInt(10)
	mod := new(big.Int)
	for d.scale > 0 {
		mod.Mod(d.coeff, ten)
		if mod.Sign() != 0 {
			break
		}
		d.coeff.Quo(d.coeff, ten)
		d.scale--
	}
	if d.coeff.Sign() == 0 {
		d.scale = 0
		d.neg = false
	}
}

// IsZero reports whether the value equals zero.
func (d Decimal) IsZero() bool {
	return d.coeff == nil || d.coeff.Sign() == 0
}

// Sign returns -1, 0 or 1.
func (d Decimal) Sign() int {
	if d.IsZero() {
		return 0
	}
	if d.neg {
		return -1
	}
	return 1
}

// Scale returns the number of fractional digits after normalization.
func (d Decimal) Scale() int {
	return d.scale
}

// Equal reports exact numeric equality.
func (d Decimal) Equal(other Decimal) bool {
	return d.Cmp(other) == 0
}

// Cmp compares two exact values and returns -1, 0 or 1.
func (d Decimal) Cmp(other Decimal) int {
	if d.Sign() != other.Sign() {
		switch {
		case d.Sign() < other.Sign():
			return -1
		default:
			return 1
		}
	}
	if d.Sign() == 0 {
		return 0
	}
	// Align fractional scales, then compare magnitudes.
	maxScale := d.scale
	if other.scale > maxScale {
		maxScale = other.scale
	}
	left := new(big.Int).Set(d.coeff)
	right := new(big.Int).Set(other.coeff)
	pow := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(maxScale-d.scale)), nil)
	left.Mul(left, pow)
	pow.Exp(big.NewInt(10), big.NewInt(int64(maxScale-other.scale)), nil)
	right.Mul(right, pow)
	cmp := left.Cmp(right)
	if d.neg {
		cmp = -cmp
	}
	return cmp
}

// divideBy100 returns d / 100, used when a percent sign is present.
func (d Decimal) divideBy100() Decimal {
	out := d.clone()
	out.scale += 2
	out.normalize()
	return out
}

func (d Decimal) clone() Decimal {
	return Decimal{coeff: new(big.Int).Set(d.coeff), neg: d.neg, scale: d.scale}
}

// String renders the canonical, locale-independent representation.
func (d Decimal) String() string {
	if d.IsZero() {
		return "0"
	}
	digits := d.coeff.String()
	var body string
	switch {
	case d.scale == 0:
		body = digits
	case d.scale >= len(digits):
		body = "0." + strings.Repeat("0", d.scale-len(digits)) + digits
	default:
		body = digits[:len(digits)-d.scale] + "." + digits[len(digits)-d.scale:]
	}
	if d.neg {
		return "-" + body
	}
	return body
}

// MarshalJSON emits the canonical string so the internal value is portable.
func (d Decimal) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.String())
}

// UnmarshalJSON accepts the canonical string form.
func (d *Decimal) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	parsed, err := parseCanonical(s)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}
