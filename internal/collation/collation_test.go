package collation

import (
	"testing"
	"unicode/utf8"
)

func TestFoldIndexMapsBackToOriginal(t *testing.T) {
	cases := []struct {
		locale string
		in     string
		want   string
	}{
		{"en", "Müller", "muller"},
		{"en", "Größe", "grosse"},
		{"en", "Æon", "aeon"},
		{"tr", "Işık", "ısık"},
		{"tr", "İstanbul", "istanbul"},
		{"sv", "Ångström", "ångström"},
		{"sv", "Ängsholmen", "ängsholmen"},
		{"de", "Größe", "grosse"},
	}
	for _, tc := range cases {
		got, byteIdx, runeIdx := FoldIndex(tc.locale, tc.in)
		if got != tc.want {
			t.Fatalf("FoldIndex(%q,%q) folded = %q, want %q", tc.locale, tc.in, got, tc.want)
		}
		if len(runeIdx) != utf8.RuneCountInString(got) || len(byteIdx) != len(runeIdx) {
			t.Fatalf("idx length %d != folded rune length %d for %q",
				len(runeIdx), utf8.RuneCountInString(got), tc.in)
		}
		for _, off := range byteIdx {
			if off < 0 || off >= len(tc.in) {
				t.Fatalf("index %d out of range for %q (len %d)", off, tc.in, len(tc.in))
			}
		}
	}
}

func TestTurkishDottedAndDotlessI(t *testing.T) {
	if Fold("tr", "I") != "ı" || Fold("tr", "İ") != "i" {
		t.Fatal("Turkish I/İ folding wrong")
	}
	if Compare("tr", "ı", "i") >= 0 {
		t.Fatal("Turkish ı must sort before i")
	}
	if Compare("en", "i", "ı") >= 0 {
		t.Fatal("en: i must sort before ı (generic unicode weight)")
	}
}

func TestSwedishVowelsAfterZ(t *testing.T) {
	for _, v := range []string{"å", "ä", "ö"} {
		if Compare("sv", "z", v) >= 0 {
			t.Fatalf("Swedish %s must sort after z", v)
		}
	}
	if Compare("sv", "å", "ä") >= 0 || Compare("sv", "ä", "ö") >= 0 {
		t.Fatal("Swedish order must be å < ä < ö")
	}
}

func TestFallback(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"en", "en"}, {"de", "de"}, {"tr", "tr"}, {"sv", "sv"},
		{"de-AT", "de"}, {"en_US", "en"}, {"ja", "en"}, {"", "en"},
	}
	for _, tc := range cases {
		got, rule := Fallback(tc.in)
		if got != tc.want {
			t.Fatalf("Fallback(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if rule == "" {
			t.Fatalf("Fallback(%q) returned empty rule", tc.in)
		}
	}
}

func TestGroupKeyAndLabel(t *testing.T) {
	if GroupKey("tr", "ısık") != "ı" {
		t.Fatal("tr group key for ısık must be ı")
	}
	if GroupLabel("tr", "ı") != "I" || GroupLabel("tr", "i") != "İ" {
		t.Fatal("tr group labels for ı/i wrong")
	}
	if GroupLabel("sv", "å") != "Å" {
		t.Fatal("sv group label for å wrong")
	}
	if GroupKey("en", "123 x") != "x" {
		t.Fatal("non-letter prefix must be skipped")
	}
}
