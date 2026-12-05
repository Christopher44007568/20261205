package plural

import "testing"

func TestParseDecimalOperands(t *testing.T) {
	cases := []struct {
		input       string
		n, i, f, tt string
		v, w        int
		neg         bool
	}{
		{"0", "0", "0", "0", "0", 0, 0, false},
		{"-0.50", "0.50", "0", "50", "5", 2, 1, true},
		{"1.50", "1.50", "1", "50", "5", 2, 1, false},
		{"100000000000000000001", "100000000000000000001", "100000000000000000001", "0", "0", 0, 0, false},
	}
	for _, tc := range cases {
		op, err := ParseDecimal(tc.input)
		if err != nil {
			t.Fatalf("%s: %v", tc.input, err)
		}
		if got := op.N.FloatString(op.V); got != tc.n {
			t.Errorf("%s: n = %s want %s", tc.input, got, tc.n)
		}
		if op.I.String() != tc.i || op.F.String() != tc.f || op.T.String() != tc.tt {
			t.Errorf("%s: i/f/t = %s/%s/%s want %s/%s/%s",
				tc.input, op.I.String(), op.F.String(), op.T.String(), tc.i, tc.f, tc.tt)
		}
		if op.V != tc.v || op.W != tc.w || op.Neg != tc.neg {
			t.Errorf("%s: v/w/neg = %d/%d/%v want %d/%d/%v",
				tc.input, op.V, op.W, op.Neg, tc.v, tc.w, tc.neg)
		}
	}
}

func TestRuleEvaluation(t *testing.T) {
	rule, err := ParseRule("v = 0 and i % 10 = 1 and i % 100 != 11")
	if err != nil {
		t.Fatal(err)
	}
	matched := []string{"1", "21", "101", "1001"}
	unmatched := []string{"11", "111", "1.0", "2"}
	for _, in := range matched {
		op, _ := ParseDecimal(in)
		if !EvaluateRule(rule, op).Matched {
			t.Errorf("%s should match one-rule", in)
		}
	}
	for _, in := range unmatched {
		op, _ := ParseDecimal(in)
		if EvaluateRule(rule, op).Matched {
			t.Errorf("%s should not match one-rule", in)
		}
	}
}

func TestWithinAndNotWithin(t *testing.T) {
	within, err := ParseRule("i % 3..5")
	if err != nil {
		t.Fatal(err)
	}
	notWithin, err := ParseRule("i !% 12..14")
	if err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]bool{"4": true, "6": false, "3": true} {
		op, _ := ParseDecimal(in)
		if got := EvaluateRule(within, op).Matched; got != want {
			t.Errorf("within %s = %v want %v", in, got, want)
		}
	}
	for in, want := range map[string]bool{"12": false, "15": true, "11": true} {
		op, _ := ParseDecimal(in)
		if got := EvaluateRule(notWithin, op).Matched; got != want {
			t.Errorf("not-within %s = %v want %v", in, got, want)
		}
	}
}

func TestPolishBranches(t *testing.T) {
	lang, _ := LookupLanguage("pl")
	want := map[string]string{
		"1": "one", "2": "few", "5": "many", "12": "many",
		"22": "few", "23": "few", "100": "many",
	}
	for in, cat := range want {
		op, _ := ParseDecimal(in)
		if got := evaluateLang(lang, op); got != cat {
			t.Errorf("pl %s = %s want %s", in, got, cat)
		}
	}
}

func TestRussianCardinals(t *testing.T) {
	lang, _ := LookupLanguage("ru")
	want := map[string]string{
		"1":   "one",
		"21":  "one",
		"2":   "few",
		"22":  "few",
		"5":   "many",
		"11":  "many",
		"211": "many",
		"1.0": "other",
	}
	for in, cat := range want {
		op, _ := ParseDecimal(in)
		got := evaluateLang(lang, op)
		if got != cat {
			t.Errorf("%s = %s want %s", in, got, cat)
		}
	}
}

func evaluateLang(lang *Language, op *Operands) string {
	for _, cr := range lang.Rules {
		if cr.rule == nil {
			continue
		}
		if EvaluateRule(cr.rule, op).Matched {
			return cr.Category
		}
	}
	return "other"
}

func TestWelshHasAllCategories(t *testing.T) {
	lang, ok := LookupLanguage("cy")
	if !ok {
		t.Fatal("welsh missing")
	}
	matrix := BuildMatrix(lang)
	if len(matrix.Missing) != 0 {
		t.Errorf("welsh should define all categories, missing %v", matrix.Missing)
	}
	want := map[string]string{"0": "zero", "1": "one", "2": "two", "3": "few", "6": "many", "4": "other"}
	for in, cat := range want {
		op, _ := ParseDecimal(in)
		if got := evaluateLang(lang, op); got != cat {
			t.Errorf("cy %s = %s want %s", in, got, cat)
		}
	}
}

func TestJapaneseMissingCategoryDiagnostic(t *testing.T) {
	lang, _ := LookupLanguage("ja")
	matrix := BuildMatrix(lang)
	if len(matrix.Missing) != 5 {
		t.Fatalf("missing = %v", matrix.Missing)
	}
	missing := matrix.DiagnosticsByType(DiagMissingCategory)
	if len(missing) != 5 {
		t.Fatalf("missing diagnostics = %d", len(missing))
	}
	dups := matrix.DiagnosticsByType(DiagDuplicateRule)
	if len(dups) != 0 {
		t.Fatalf("japanese must have no duplicate hits, got %d", len(dups))
	}
}

func TestDuplicateRulePriority(t *testing.T) {
	lang, err := CustomLanguage("x1", "overlap", map[string]string{
		"one":   "n = 1",
		"few":   "i = 1 and v = 0",
		"other": "",
	})
	if err != nil {
		t.Fatal(err)
	}
	matrix := BuildMatrix(lang)
	var found bool
	for _, d := range matrix.Diagnostics {
		if d.Type == DiagDuplicateRule && d.Input == "1" {
			found = true
			if d.Evidence[0].Category != "one" || d.Evidence[0].Priority != 1 {
				t.Errorf("priority: %+v", d.Evidence)
			}
			if d.Evidence[1].Category != "few" || d.Evidence[1].Priority != 2 {
				t.Errorf("priority: %+v", d.Evidence)
			}
		}
	}
	if !found {
		t.Fatal("expected duplicate diagnostic for input 1")
	}
}

func TestZerosAreNotMerged(t *testing.T) {
	lang, _ := LookupLanguage("en")
	cands := BuildCandidates(lang)
	seen := map[string]bool{}
	var zeros int
	for _, c := range cands {
		if c.Group != GroupZero {
			continue
		}
		zeros++
		if seen[c.Input] {
			t.Fatalf("duplicate candidate input %s", c.Input)
		}
		seen[c.Input] = true
	}
	if zeros != 5 {
		t.Fatalf("expected 5 distinct zero candidates, got %d", zeros)
	}
}

func TestLargeValueExact(t *testing.T) {
	lang, _ := LookupLanguage("ru")
	matrix := BuildMatrix(lang)
	for _, row := range matrix.Rows {
		if row.Candidate.Input == "100000000000000000001" {
			if row.Effective != "one" {
				t.Errorf("10^20+1 = %s want one", row.Effective)
			}
			return
		}
	}
	t.Fatal("large candidate missing")
}
