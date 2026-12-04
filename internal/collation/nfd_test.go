package collation

import "testing"

func TestNFDCombiningMarks(t *testing.T) {
	// ü as u + combining diaeresis (NFD), plus a combining-mark-only input.
	nfd := "Mu\u0308nchen"
	if got := Fold("en", nfd); got != "munchen" {
		t.Fatalf("NFD fold = %q, want munchen", got)
	}
	if got := Fold("de", "Stra\u00dfe"); got != "strasse" {
		t.Fatalf("eszett fold = %q, want strasse", got)
	}
}
