package pseudo

import (
	"fmt"
	"math"
	"strings"
)

// Engine metadata.
const (
	EngineVersion    = "pseudo-engine-go/1.0.0"
	AlgorithmVersion = "pseudoloc-v1"
	DefaultRatio     = 1.5
	MaxRatio         = 16.0
	fnvOffset32      = uint32(2166136261)
	fnvPrime32       = uint32(16777619)
	mulberryInc      = uint32(0x6D2B79F5)
	rngDenominator   = float64(4294967296)
)

// FillerPool is the common render-safe CJK filler set, identical to the JS
// engine's FILLER_POOL.
const FillerPool = "的一是不了人我在有他这中大来上国个到说们为子和你地出道也时年得就那要下以生会自着去之过家学对可她里后背小么心多天而能好都然没日于起还发成只事作当想看文无开手十用主行方又如前所本见经头面公同三已老从动两长知民样现分将外但身些与高意进法此度"

// Ratios are the offered expansion presets (multiplier of rune count).
var Ratios = []float64{1, 1.25, 1.5, 2, 3, 4, 8}

// Result is the rendered pseudo-localization for one source string.
type Result struct {
	Source        string   `json:"source"`
	Ratio         float64  `json:"ratio"`
	Text          string   `json:"text"`
	Fingerprint   string   `json:"fingerprint"`
	EngineVersion string   `json:"engineVersion"`
	OriginalRunes int      `json:"originalRunes"`
	PseudoRunes   int      `json:"pseudoRunes"`
	Tokens        []Token  `json:"tokens"`
	Protected     []string `json:"protectedValues"`
}

// FNV1a32 computes FNV-1a 32-bit over UTF-8 bytes, matching the JS engine.
func FNV1a32(text string) uint32 {
	h := fnvOffset32
	for i := 0; i < len(text); i++ {
		h ^= uint32(text[i])
		h *= fnvPrime32
	}
	return h
}

// Fingerprint returns the stable 8-hex-char source fingerprint.
func Fingerprint(source string) string {
	return fmt.Sprintf("%08x", FNV1a32(AlgorithmVersion+":"+source))
}

// mulberry32 returns a deterministic float64 generator with bit semantics
// identical to the JS mulberry32 port.
func mulberry32(seed uint32) func() float64 {
	a := seed
	return func() float64 {
		a += mulberryInc
		t1 := a ^ (a >> 15)
		t1 *= a | 1
		m2 := t1 ^ (t1 >> 7)
		m2 *= uint32(61) | t1
		t := (t1 + m2) ^ t1
		out := t ^ (t >> 14)
		return float64(out) / rngDenominator
	}
}

// ClampRatio normalizes a requested ratio into [1, MaxRatio].
func ClampRatio(ratio float64) float64 {
	if math.IsNaN(ratio) || ratio < 1 {
		return 1
	}
	if ratio > MaxRatio {
		return MaxRatio
	}
	return ratio
}

func runeCount(text string) int {
	return len([]rune(text))
}

// expandTextSegment preserves every original rune and inserts deterministic
// filler runes so the segment reaches ceil(runeCount*ratio) runes.
func expandTextSegment(text string, ratio float64, rng func() float64) string {
	runes := []rune(text)
	n := len(runes)
	if n == 0 {
		return ""
	}
	target := int(math.Ceil(float64(n) * ratio))
	add := target - n
	if add <= 0 {
		return text
	}
	base := add / n
	rem := add % n
	pool := []rune(FillerPool)
	poolLen := len(pool)
	var b strings.Builder
	b.Grow(n + add)
	for i := 0; i < n; i++ {
		b.WriteRune(runes[i])
		count := base
		if i < rem {
			count++
		}
		for k := 0; k < count; k++ {
			idx := int(math.Floor(rng() * float64(poolLen)))
			b.WriteRune(pool[idx])
		}
	}
	return b.String()
}

// Render produces the deterministic pseudo-translation of source at ratio.
func Render(source string, ratio float64) Result {
	r := ClampRatio(ratio)
	tokens := Tokenize(source)
	rng := mulberry32(FNV1a32(AlgorithmVersion + ":" + source))
	var b strings.Builder
	for _, tok := range tokens {
		if tok.Type == TokenText {
			b.WriteString(expandTextSegment(tok.Value, r, rng))
		} else {
			b.WriteString(tok.Value)
		}
	}
	text := b.String()
	return Result{
		Source:        source,
		Ratio:         r,
		Text:          text,
		Fingerprint:   Fingerprint(source),
		EngineVersion: EngineVersion,
		OriginalRunes: runeCount(source),
		PseudoRunes:   runeCount(text),
		Tokens:        tokens,
		Protected:     ProtectedValues(tokens),
	}
}

// ProtectedPreserved reports whether every protected value appears in the
// output in its original order.
func ProtectedPreserved(result Result) bool {
	from := 0
	for _, value := range result.Protected {
		idx := strings.Index(result.Text[from:], value)
		if idx < 0 {
			return false
		}
		from += idx + len(value)
	}
	return true
}

// CountOccurrences counts non-overlapping occurrences of needle in haystack.
func CountOccurrences(haystack, needle string) int {
	if needle == "" {
		return 0
	}
	count := 0
	for {
		idx := strings.Index(haystack, needle)
		if idx < 0 {
			return count
		}
		count++
		haystack = haystack[idx+len(needle):]
	}
}
