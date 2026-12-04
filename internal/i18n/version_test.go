package i18n_test

import (
	"testing"

	"formerr/internal/i18n"
)

func TestParseVersionAndCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0},
		{"1.0.0", "1.1.0", -1},
		{"1.9.0", "1.10.0", -1}, // numeric component order, not lexical
		{"2.0.0", "1.99.99", 1},
		{"v1.2.3", "1.2.3", 0},
		{"1.0.0-rc.1", "1.0.0", -1}, // prerelease precedes release
		{"1.0.0-rc.2", "1.0.0-rc.1", 1},
		{"1.0.0-alpha", "1.0.0-alpha.1", -1},
	}
	for _, tc := range cases {
		a, err := i18n.ParseVersion(tc.a)
		if err != nil {
			t.Fatalf("ParseVersion(%q): %v", tc.a, err)
		}
		b, err := i18n.ParseVersion(tc.b)
		if err != nil {
			t.Fatalf("ParseVersion(%q): %v", tc.b, err)
		}
		if got := a.Compare(b); got != tc.want {
			t.Errorf("Compare(%s, %s) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
		if tc.want == 0 && a.Compare(b) == 0 && a.String() != b.String() && tc.a != "v1.2.3" {
			t.Errorf("String round-trip mismatch: %s vs %s", a.String(), b.String())
		}
	}
}

func TestParseVersionInvalid(t *testing.T) {
	for _, raw := range []string{"", "1.2", "abc", "1.2.3.4", "-1.0.0"} {
		if _, err := i18n.ParseVersion(raw); err == nil {
			t.Errorf("ParseVersion(%q) expected error", raw)
		}
	}
}

func TestCompatible(t *testing.T) {
	required := i18n.Version{Major: 1, Minor: 1, Patch: 0}
	compatible := []string{"1.1.0", "1.2.0", "1.10.0", "1.9.9"}
	incompatible := []string{"1.0.9", "2.0.0", "0.9.0"}
	for _, raw := range compatible {
		v, err := i18n.ParseVersion(raw)
		if err != nil {
			t.Fatal(err)
		}
		if !v.Compatible(required) {
			t.Errorf("%s should be compatible with %s", raw, required)
		}
	}
	for _, raw := range incompatible {
		v, err := i18n.ParseVersion(raw)
		if err != nil {
			t.Fatal(err)
		}
		if v.Compatible(required) {
			t.Errorf("%s should be incompatible with %s", raw, required)
		}
	}
}
