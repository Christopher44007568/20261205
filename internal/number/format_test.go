package number

import "testing"

func TestRoundTripStable(t *testing.T) {
	cases := []struct {
		raw    string
		locale string
	}{
		{"1,234,567.89", "en-US"},
		{"-0.0001", "en-US"},
		{"12.5%", "en-US"},
		{"1.234.567,89", "de-DE"},
		{"1\u202f234\u202f567,89", "fr-FR"},
		{"12,34,567.89", "en-IN"},
		{"0", "en-US"},
		{"999999999999999999999.9999", "en-US"},
	}
	for _, tc := range cases {
		t.Run(tc.locale+"/"+tc.raw, func(t *testing.T) {
			result, reParsed, stable, err := RoundTrip(tc.raw, tc.locale)
			if err != nil {
				t.Fatalf("round trip error: %v", err)
			}
			if !stable {
				t.Fatalf("value changed after round trip: %s -> %s -> %s",
					tc.raw, result.Formatted, reParsed.String())
			}
			if !result.Value.Equal(reParsed) {
				t.Fatalf("internal values differ: %s vs %s", result.Value, reParsed)
			}
		})
	}
}

func TestEmptyIsDistinctFromZero(t *testing.T) {
	empty, err := Parse("", "en-US")
	if err == nil || !empty.Empty || empty.OK {
		t.Fatalf("empty input must be flagged, got %+v err=%v", empty, err)
	}
	if pe, ok := err.(*ParseError); !ok || pe.Code != ErrEmpty {
		t.Fatalf("expected ErrEmpty, got %v", err)
	}

	zero, err := Parse("0", "en-US")
	if err != nil || !zero.OK || zero.Empty || !zero.Value.IsZero() {
		t.Fatalf("zero must be a valid, non-empty value, got %+v err=%v", zero, err)
	}
	if zero.Value.String() != "0" {
		t.Fatalf("zero canonical = %q", zero.Value.String())
	}
}

func TestEvaluateKeepsRawInputAndShowsCandidates(t *testing.T) {
	raw := "1.234,56"
	active, candidates, err := Evaluate(raw, "de-DE", "de-DE", "en-US", "fr-FR")
	if err != nil {
		t.Fatalf("evaluate error: %v", err)
	}
	if active.RawInput != raw {
		t.Fatalf("raw input mutated: %q", active.RawInput)
	}
	if !active.OK || active.Value.String() != "1234.56" {
		t.Fatalf("active de-DE parse wrong: %+v", active)
	}

	byLocale := map[string]Candidate{}
	for _, candidate := range candidates {
		byLocale[candidate.LocaleID] = candidate
	}
	if !byLocale["de-DE"].OK {
		t.Error("de-DE candidate should parse")
	}
	if byLocale["en-US"].OK {
		t.Errorf("en-US candidate should be invalid for %q, got value %s", raw, byLocale["en-US"].Value)
	}
	if byLocale["en-US"].Error == nil {
		t.Error("en-US candidate should carry a structured error")
	}
	if byLocale["fr-FR"].OK {
		t.Error("fr-FR candidate should be invalid for this punctuation mix")
	}
}

func TestSwitchLocalePreservesInput(t *testing.T) {
	raw := "1,234.56"
	us, _, err := Evaluate(raw, "en-US", "en-US", "de-DE")
	if err != nil {
		t.Fatal(err)
	}
	if !us.OK || us.Value.String() != "1234.56" {
		t.Fatalf("en-US parse failed: %+v", us)
	}

	// Re-evaluate the identical raw string under de-DE: input is retained,
	// but the same punctuation yields a different interpretation.
	de, _, err := Evaluate(raw, "de-DE", "en-US", "de-DE")
	if err != nil {
		t.Fatal(err)
	}
	if de.RawInput != raw {
		t.Fatal("switching locale must not alter the raw input")
	}
	if de.OK {
		t.Fatalf("de-DE must reject comma inside the fraction part, got value %s", de.Value)
	}
	if de.Error == nil || de.Error.Code != ErrBadGrouping {
		t.Fatalf("de-DE expected INVALID_GROUPING, got %v", de.Error)
	}

	// A clean de-DE input shows the different interpretation under the same rules.
	deClean, _, err := Evaluate("1.234,56", "de-DE", "en-US", "de-DE")
	if err != nil || !deClean.OK || deClean.Value.String() != "1234.56" {
		t.Fatalf("de-DE clean parse failed: %+v err=%v", deClean, err)
	}
}

func TestDecimalExactness(t *testing.T) {
	// Float arithmetic would lose precision; the big-int decimal must not.
	result, err := Parse("999999999999999999999.9999", "en-US")
	if err != nil {
		t.Fatal(err)
	}
	if result.Value.String() != "999999999999999999999.9999" {
		t.Fatalf("precision lost: %s", result.Value.String())
	}

	percent, err := Parse("0.1%", "en-US")
	if err != nil {
		t.Fatal(err)
	}
	if percent.Value.String() != "0.001" {
		t.Fatalf("percent conversion = %s", percent.Value.String())
	}

	half, err := Parse("12.50%", "en-US")
	if err != nil {
		t.Fatal(err)
	}
	if half.Value.String() != "0.125" {
		t.Fatalf("normalized percent = %s", half.Value.String())
	}
}
