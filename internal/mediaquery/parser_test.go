package mediaquery

import (
	"strings"
	"testing"
)

func TestParseValid(t *testing.T) {
	cases := []string{
		"(orientation: landscape)",
		"screen and (min-width: 600px) and (pointer: fine)",
		"(prefers-reduced-motion: reduce), (max-width: 480px)",
		"(width >= 600px)",
	}
	for _, in := range cases {
		g, err := Parse(in)
		if err != nil {
			t.Fatalf("Parse(%q) unexpected error: %v", in, err)
		}
		if g.String() == "" {
			t.Fatalf("Parse(%q) rendered empty", in)
		}
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"":                             "empty",
		"(orientation: sideways)":      "does not accept",
		"(prefers-unknown: reduce)":    "unsupported media feature",
		"(min-width: wide)":            "length",
		"(orientation: landscape) and": "dangling 'and'",
		"(orientation: landscape))":    "parentheses",
		"(orientation: landscape), ":   "trailing comma",
		"(pointer: fine) != (hover)":   "not supported",
	}
	for in, want := range cases {
		if _, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) expected error, got nil", in)
		} else if want != "" && !contains(err.Error(), want) {
			t.Errorf("Parse(%q) error = %q, want substring %q", in, err.Error(), want)
		}
	}
}

func TestDuplicateConditionRejected(t *testing.T) {
	_, err := Parse("(pointer: fine) and (pointer: fine)")
	if err == nil || !contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate error, got %v", err)
	}
}

func TestConflicts(t *testing.T) {
	g, err := Parse("(orientation: landscape) and (orientation: portrait) and (min-width: 800px) and (max-width: 400px)")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	cf := g.Conflicts()
	if len(cf) != 2 {
		t.Fatalf("expected 2 conflicts, got %d: %+v", len(cf), cf)
	}
}

func TestNormalizeDedupes(t *testing.T) {
	g := &Group{Queries: []Query{
		{Features: []Feature{
			{Name: "pointer", Op: ":", Value: "fine", Raw: "pointer: fine"},
			{Name: "pointer", Op: ":", Value: "fine", Raw: "pointer: fine"},
		}},
	}}
	n := g.Normalize()
	if len(n.Queries) != 1 || len(n.Queries[0].Features) != 1 {
		t.Fatalf("normalize failed: %+v", n)
	}
}

func contains(haystack, needle string) bool {
	return strings.Contains(haystack, needle)
}
