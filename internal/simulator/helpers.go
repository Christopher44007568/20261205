package simulator

import (
	"hash/fnv"
	"sort"
	"strconv"

	"uid5-0030/internal/model"
)

// dataPool holds the local source records available to the simulator.
// A field missing from the pool intentionally yields an empty value rather
// than a fabricated default.
type dataPool map[string][]string

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// synthesizePostal builds a value matching the supported subset of the
// regional regex: literals, \d, and fixed quantifiers.
func synthesizePostal(regionCode, seed string, rule model.PostalRule) string {
	pattern := rule.Pattern
	out := make([]byte, 0, rule.MaxLength)
	rng := newRng(regionCode + "|postal|" + seed)
	// Group tracking: when an optional group is skipped, its closing tokens
	// must be skipped too. Stack entries are group lengths to skip.
	skipGroup := 0
	for i := 0; i < len(pattern); {
		if skipGroup > 0 {
			switch pattern[i] {
			case '(':
				skipGroup++
			case ')':
				skipGroup--
				if i+1 < len(pattern) && pattern[i+1] == '?' {
					i++
				}
			}
			i++
			continue
		}
		switch pattern[i] {
		case '^', '$':
			i++
			continue
		case '\\':
			if i+1 < len(pattern) && pattern[i+1] == 'd' {
				count, advanced := readQuantifier(pattern, i+2)
				for j := 0; j < count; j++ {
					out = append(out, byte('0'+rng.next()%10))
				}
				i += 2 + advanced
			} else {
				i += 2
			}
		case '(':
			// Only optional, digit-only groups are supported by this generator.
			if matchingOptionalGroup(pattern, i) {
				skipGroup = 1
				i++
			} else {
				i++
			}
		default:
			out = append(out, pattern[i])
			i++
		}
	}
	return string(out)
}

// matchingOptionalGroup reports whether the group at pos is closed by ")?"
// with no nested groups, in which case it is safe to omit.
func matchingOptionalGroup(pattern string, pos int) bool {
	depth := 0
	for i := pos; i < len(pattern); i++ {
		switch pattern[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i+1 < len(pattern) && pattern[i+1] == '?'
			}
		}
	}
	return false
}

// readQuantifier reads {n} or {n,m} and returns (count, extra chars consumed).
func readQuantifier(pattern string, pos int) (int, int) {
	if pos >= len(pattern) || pattern[pos] != '{' {
		return 1, 0
	}
	end := pos
	for end < len(pattern) && pattern[end] != '}' {
		end++
	}
	if end >= len(pattern) {
		return 1, 0
	}
	body := pattern[pos+1 : end]
	limit := body
	for k := 0; k < len(body); k++ {
		if body[k] == ',' {
			limit = body[:k]
			break
		}
	}
	n, err := strconv.Atoi(limit)
	if err != nil {
		return 1, 0
	}
	return n, end - pos + 1
}

// rng is a tiny deterministic integer stream derived from a seed string.
type rng struct {
	state uint64
}

func newRng(seed string) *rng {
	h := fnv.New64a()
	_, _ = h.Write([]byte(seed))
	return &rng{state: h.Sum64()}
}

func (r *rng) next() uint64 {
	// xorshift64: deterministic and dependency-free.
	r.state ^= r.state << 13
	r.state ^= r.state >> 7
	r.state ^= r.state << 17
	if r.state == 0 {
		r.state = 0x9e3779b97f4a7c15
	}
	return r.state
}
