package icu

import (
	"strings"
	"testing"
)

func kinds(diags []Diagnostic) []Kind {
	out := make([]Kind, len(diags))
	for i, d := range diags {
		out[i] = d.Kind
	}
	return out
}

func hasKind(diags []Diagnostic, k Kind) bool {
	for _, d := range diags {
		if d.Kind == k {
			return true
		}
	}
	return false
}

func TestSyntaxErrors(t *testing.T) {
	bad := []string{
		"hello {name",
		"hello }",
		"{count, plural, one {# item} other {# items}",
		"{x, bogus, {a}}",
		"{count, plural, bogus {x} other {y}}",
		"it's {name",
	}
	for _, src := range bad {
		if _, err := Parse(src); err == nil {
			t.Errorf("expected syntax error for %q", src)
		}
	}
}

func TestQuotedBraces(t *testing.T) {
	nodes, err := Parse("a '{b}' c")
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 || nodes[0].Kind != KindLiteral || nodes[0].Text != "a {b} c" {
		t.Fatalf("got %#v", nodes)
	}
}

func TestMissingAndExtraVars(t *testing.T) {
	src := "Hello {first} {last}, you have {count} message(s)."
	res := Validate(src, "en", []string{"first", "unused"})
	if !hasKind(res.Diagnostics, KindMissingVar) || !hasKind(res.Diagnostics, KindExtraVar) {
		t.Fatalf("want missing+extra, got %#v", res.Diagnostics)
	}
	res = Validate(src, "en", []string{"first", "last", "count"})
	if !res.Valid {
		t.Fatalf("expected valid: %#v", res.Diagnostics)
	}
}

func TestMissingPluralBranchesEN(t *testing.T) {
	src := "{count, plural, one {# item} other {# items}}"
	res := Validate(src, "en", []string{"count"})
	if !res.Valid {
		t.Fatalf("en one+other should be valid: %#v", res.Diagnostics)
	}
	src = "{count, plural, other {# items}}"
	res = Validate(src, "en", []string{"count"})
	if !hasKind(res.Diagnostics, KindMissingPlural) {
		t.Fatalf("want missing plural branch: %#v", res.Diagnostics)
	}
}

func TestRussianRequiresMoreBranches(t *testing.T) {
	src := "{n, plural, one {#} few {#} many {#} other {#}}"
	if !Validate(src, "ru", []string{"n"}).Valid {
		t.Fatal("ru should require one/few/many/other")
	}
	res := Validate("{n, plural, one {#} other {#}}", "ru", []string{"n"})
	if !hasKind(res.Diagnostics, KindMissingPlural) {
		t.Fatalf("ru one+other must flag missing branches: %#v", res.Diagnostics)
	}
}

func TestNestedValidation(t *testing.T) {
	// plural branch contains a select and a nested variable.
	src := "{count, plural, one {{gender, select, male {his {toy}} other {their {toy}}}} other {{gender, select, male {his {toy}} other {their {toy}}}}}"
	res := Validate(src, "en", []string{"count"})
	if !hasKind(res.Diagnostics, KindMissingVar) {
		t.Fatalf("nested missing vars must be detected: %#v", res.Diagnostics)
	}
	res = Validate(src, "en", []string{"count", "gender", "toy"})
	if !res.Valid {
		t.Fatalf("nested message should validate: %#v", res.Diagnostics)
	}
}

func TestSelectRequiresOther(t *testing.T) {
	src := "{g, select, male {he} female {she}}"
	if !hasKind(Validate(src, "en", []string{"g"}).Diagnostics, KindMissingSelect) {
		t.Fatal("select without other must be flagged")
	}
}

func TestRenderPluralAndPound(t *testing.T) {
	src := "{count, plural, =0 {no items} one {# item} other {# items}}"
	cases := map[int]string{
		0: "no items",
		1: "1 item",
		3: "3 items",
	}
	for n, want := range cases {
		got := Format(src, "en", Params{"count": n})
		if got.Text != want {
			t.Errorf("n=%d got %q want %q", n, got.Text, want)
		}
	}
}

func TestRenderPluralOffset(t *testing.T) {
	src := "{n, plural, offset:1 =0 {nobody} =1 {you} one {you and one other} other {you and # others}}"
	got := Format(src, "en", Params{"n": 3})
	if got.Text != "you and 2 others" {
		t.Fatalf("offset render got %q", got.Text)
	}
}

func TestRenderNestedAndSelect(t *testing.T) {
	src := "{n, plural, one {{g, select, male {he says} other {they say}} one} other {many}}"
	got := Format(src, "en", Params{"n": 1, "g": "male"})
	if strings.TrimSpace(got.Text) != "he says one" {
		t.Fatalf("nested render got %q", got.Text)
	}
}

func TestRenderMissingVarKeepsPlaceholder(t *testing.T) {
	got := Format("hi {name}", "en", Params{})
	if got.Text != "hi {name}" || len(got.Issues) == 0 {
		t.Fatalf("missing var render: %#v", got)
	}
}

func TestChineseSingleCategory(t *testing.T) {
	if len(RequiredPluralCategories("zh-CN")) != 1 {
		t.Fatal("zh should only require other")
	}
}

func TestDiagnosticKindsStable(t *testing.T) {
	src := "{a} {b, plural, other {x {c}}}"
	res := Validate(src, "en", []string{"a", "extra"})
	if len(kinds(res.Diagnostics)) < 3 {
		t.Fatalf("expected syntax-free run with multiple kind groups: %#v", res.Diagnostics)
	}
}
