package number

import "testing"

func TestParseValid(t *testing.T) {
	cases := []struct {
		name      string
		raw       string
		locale    string
		canonical string
		formatted string
		negative  bool
		percent   bool
		empty     bool
	}{
		{"us grouped", "1,234,567.89", "en-US", "1234567.89", "1,234,567.89", false, false, false},
		{"us negative unicode minus", "\u22121,234.5", "en-US", "-1234.5", "-1,234.5", true, false, false},
		{"us percent", "12.5%", "en-US", "0.125", "0.125", false, true, false},
		{"us explicit plus", "+42", "en-US", "42", "42", false, false, false},
		{"german decimal comma", "1.234.567,89", "de-DE", "1234567.89", "1.234.567,89", false, false, false},
		{"german negative percent", "-50%", "de-DE", "-0.5", "-0,5", true, true, false},
		{"french narrow space", "1\u202f234\u202f567,89", "fr-FR", "1234567.89", "1\u202f234\u202f567,89", false, false, false},
		{"french ascii space alias", "1 234 567,89", "fr-FR", "1234567.89", "1\u202f234\u202f567,89", false, false, false},
		{"indian 3-2-2", "12,34,567.89", "en-IN", "1234567.89", "12,34,567.89", false, false, false},
		{"swiss apostrophe", "1'234'567.89", "de-CH", "1234567.89", "1'234'567.89", false, false, false},
		{"integer only", "1000", "en-US", "1000", "1,000", false, false, false},
		{"fraction only zero int", "0.5", "en-US", "0.5", "0.5", false, false, false},
		{"real zero", "0", "en-US", "0", "0", false, false, false},
		{"zero with fraction", "0.00", "en-US", "0", "0", false, false, false},
		{"negative zero normalizes", "-0", "en-US", "0", "0", false, false, false},
		{"whitespace padded", "  1.234,56  ", "de-DE", "1234.56", "1.234,56", false, false, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := Parse(tc.raw, tc.locale)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := result.Value.String(); got != tc.canonical {
				t.Errorf("canonical value = %q, want %q", got, tc.canonical)
			}
			if result.Formatted != tc.formatted {
				t.Errorf("formatted = %q, want %q", result.Formatted, tc.formatted)
			}
			if result.Negative != tc.negative {
				t.Errorf("negative = %v, want %v", result.Negative, tc.negative)
			}
			if result.IsPercent != tc.percent {
				t.Errorf("percent = %v, want %v", result.IsPercent, tc.percent)
			}
			if result.Empty != tc.empty {
				t.Errorf("empty = %v, want %v", result.Empty, tc.empty)
			}
			if len(result.Tokens) == 0 {
				t.Error("expected evidence tokens, got none")
			}
			if len(result.Steps) == 0 {
				t.Error("expected explanation steps, got none")
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name   string
		raw    string
		locale string
		code   ErrorCode
	}{
		{"empty", "", "en-US", ErrEmpty},
		{"whitespace only", "   ", "en-US", ErrEmpty},
		{"double decimal us", "1.234.56", "en-US", ErrMultipleDecimal},
		{"double decimal de", "1,2,3", "de-DE", ErrMultipleDecimal},
		{"mixed separators fr", "1 234\u202f567,89", "fr-FR", ErrMixedGrouping},
		{"wrong group size", "123,45.6", "en-US", ErrBadGrouping},
		{"leading separator", ",123", "en-US", ErrBadGrouping},
		{"trailing separator", "123,", "en-US", ErrBadGrouping},
		{"adjacent separators", "1,,234", "en-US", ErrBadGrouping},
		{"group in fraction", "1.23,4", "en-US", ErrBadGrouping},
		{"indian wrong pattern", "123,456.7", "en-IN", ErrBadGrouping},
		{"invalid char", "12a34", "en-US", ErrInvalidChar},
		{"sign in middle", "12-34", "en-US", ErrSignPosition},
		{"two signs", "--12", "en-US", ErrDuplicateSign},
		{"two percents", "12%%", "en-US", ErrMultiplePercent},
		{"percent not trailing", "1%2", "en-US", ErrPercentPosition},
		{"no digits", "-", "en-US", ErrMissingDigits},
		{"decimal no right digit", "12.", "en-US", ErrMissingDigits},
		{"two decimals with group", "1,234.56.78", "en-US", ErrMultipleDecimal},
		{"cross locale punctuation", "1.234,56", "en-US", ErrBadGrouping},
		{"unknown locale", "1", "xx-XX", ErrUnknownLocale},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := Parse(tc.raw, tc.locale)
			if err == nil {
				t.Fatalf("expected error %s, got ok result %+v", tc.code, result)
			}
			pe, ok := err.(*ParseError)
			if !ok {
				t.Fatalf("error is not *ParseError: %T", err)
			}
			if pe.Code != tc.code {
				t.Errorf("code = %s, want %s (%s)", pe.Code, tc.code, pe.Detail)
			}
			if result == nil || result.Error == nil {
				t.Fatal("expected result to carry the structured error")
			}
		})
	}
}
