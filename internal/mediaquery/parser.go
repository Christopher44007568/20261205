// Package mediaquery parses and validates CSS media feature query strings
// used by the visual media feature query builder.
package mediaquery

import (
	"fmt"
	"regexp"
	"strings"
)

// Feature describes one media feature condition, e.g. (orientation: landscape).
type Feature struct {
	Name  string `json:"name"`
	Op    string `json:"op"`    // ":", "<=", ">=", "<", ">", "="
	Value string `json:"value"` // canonical lower-case value, unit preserved
	Raw   string `json:"raw"`   // canonical text form, e.g. "min-width: 600px"
}

// Query is a single media query: an optional media type and AND-combined features.
type Query struct {
	MediaType string    `json:"mediaType,omitempty"` // screen / print / all
	Features  []Feature `json:"features"`
}

// Group is a full media query list: queries joined by commas (OR).
type Group struct {
	Queries []Query `json:"queries"`
}

type tokenKind int

const (
	tkIdent tokenKind = iota
	tkNumber
	tkLParen
	tkRParen
	tkComma
	tkColon
	tkCompare
)

type token struct {
	kind tokenKind
	text string
}

var tokenRe = regexp.MustCompile(`\s+|([()])|(,)|(:)|(<=|>=|<>|!=|[=<>])|(-?\d+(?:\.\d+)?[a-z%]*)|([A-Za-z-][A-Za-z0-9-]*)`)

func tokenize(input string) ([]token, error) {
	pos := 0
	var out []token
	for pos < len(input) {
		loc := tokenRe.FindStringSubmatchIndex(input[pos:])
		if loc == nil {
			return nil, fmt.Errorf("unexpected character at %d: %q", pos, input[pos:])
		}
		start := pos + loc[0]
		if start != pos {
			return nil, fmt.Errorf("unexpected character at %d: %q", pos, input[pos:start])
		}
		match := input[pos+loc[0] : pos+loc[1]]
		pos += loc[1]
		switch {
		case strings.TrimSpace(match) == "":
			continue
		case match == "(":
			out = append(out, token{tkLParen, match})
		case match == ")":
			out = append(out, token{tkRParen, match})
		case match == ",":
			out = append(out, token{tkComma, match})
		case match == ":":
			out = append(out, token{tkColon, match})
		case strings.ContainsAny(match, "<>=!"):
			if match == "!=" || match == "<>" {
				return nil, fmt.Errorf("operator %q is not supported in media features", match)
			}
			out = append(out, token{tkCompare, match})
		case regexp.MustCompile(`^-?\d`).MatchString(match):
			out = append(out, token{tkNumber, match})
		default:
			out = append(out, token{tkIdent, strings.ToLower(match)})
		}
	}
	return out, nil
}
