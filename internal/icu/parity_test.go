package icu

import (
	"encoding/json"
	"os"
	"sort"
	"testing"
)

type fixtureFile struct {
	SyntaxErrors []string `json:"syntaxErrors"`
	ValidSyntax  []string `json:"validSyntax"`
	Validation   []struct {
		Name      string   `json:"name"`
		Source    string   `json:"source"`
		Locale    string   `json:"locale"`
		Params    []string `json:"params"`
		WantKinds []string `json:"wantKinds"`
		Valid     bool     `json:"valid"`
	} `json:"validation"`
	Render []struct {
		Name   string `json:"name"`
		Source string `json:"source"`
		Locale string `json:"locale"`
		Cases  []struct {
			Params     map[string]any `json:"params"`
			Want       string         `json:"want"`
			WantIssues int            `json:"wantIssues"`
		} `json:"cases"`
	} `json:"render"`
}

func loadFixtures(t *testing.T) fixtureFile {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var fx fixtureFile
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatal(err)
	}
	return fx
}

func TestFixtureParity(t *testing.T) {
	fx := loadFixtures(t)
	for _, src := range fx.SyntaxErrors {
		if _, err := Parse(src); err == nil {
			t.Errorf("expected syntax error: %q", src)
		}
	}
	for _, src := range fx.ValidSyntax {
		if _, err := Parse(src); err != nil {
			t.Errorf("expected valid parse for %q: %v", src, err)
		}
	}
	for _, tc := range fx.Validation {
		res := Validate(tc.Source, tc.Locale, tc.Params)
		seen := map[string]bool{}
		for _, d := range res.Diagnostics {
			seen[string(d.Kind)] = true
		}
		got := make([]string, 0, len(seen))
		for k := range seen {
			got = append(got, k)
		}
		sort.Strings(got)
		want := append([]string(nil), tc.WantKinds...)
		sort.Strings(want)
		if len(got) != len(want) {
			t.Fatalf("%s: got %v want %v", tc.Name, got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("%s: got %v want %v", tc.Name, got, want)
			}
		}
		if res.Valid != tc.Valid {
			t.Fatalf("%s: valid=%v want %v", tc.Name, res.Valid, tc.Valid)
		}
	}
	for _, group := range fx.Render {
		for _, tc := range group.Cases {
			res := Format(group.Source, group.Locale, tc.Params)
			if res.Text != tc.Want {
				t.Fatalf("%s: got %q want %q", group.Name, res.Text, tc.Want)
			}
			if tc.WantIssues != 0 && len(res.Issues) != tc.WantIssues {
				t.Fatalf("%s: issues=%d want %d", group.Name, len(res.Issues), tc.WantIssues)
			}
		}
	}
}
