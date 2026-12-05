package negotiate

import "testing"

func TestLegacyExactMatch(t *testing.T) {
	e := NewEngine()
	res := e.Negotiate(Request{
		PreferencesText: "fr-FR;q=0.9,en;q=0.8",
		Available:       []string{"en", "fr-FR"},
	})
	if res.Selected != "fr-FR" || res.Source != "auto" {
		t.Fatalf("want fr-FR auto, got %q source=%q", res.Selected, res.Source)
	}
}

func TestLegacyRegionFallbackToPrimary(t *testing.T) {
	e := NewEngine()
	res := e.Negotiate(Request{
		PreferencesText: "zh-TW;q=0.9,en;q=0.8",
		Available:       []string{"zh", "en"},
	})
	if res.Selected != "zh" {
		t.Fatalf("want zh after region strip, got %q trace=%+v", res.Selected, res.Trace)
	}
}

func TestLegacyWeightOrdering(t *testing.T) {
	e := NewEngine()
	res := e.Negotiate(Request{
		PreferencesText: "en;q=0.5,fr;q=0.9",
		Available:       []string{"en", "fr"},
	})
	if res.Selected != "fr" {
		t.Fatalf("want fr with higher q, got %q", res.Selected)
	}
}

func TestLegacyDuplicateFirstWins(t *testing.T) {
	prefs := ParseLegacy("zh;q=0.1,zh;q=0.9")
	if len(prefs) != 1 {
		t.Fatalf("baseline dedupe keeps first entry only, got %d", len(prefs))
	}
	if prefs[0].Weight != 0.1 {
		t.Fatalf("baseline keeps first weight 0.1, got %v", prefs[0].Weight)
	}
}

func TestOverridePrecedence(t *testing.T) {
	e := NewEngine()
	res := e.Negotiate(Request{
		PreferencesText: "zh-CN;q=0.9,en;q=0.8",
		Available:       []string{"zh-CN", "en-US", "fr-FR"},
		Override:        "fr-FR",
	})
	if res.Source != "manual_override" || res.Selected != "fr-FR" {
		t.Fatalf("override must win, got source=%q selected=%q", res.Source, res.Selected)
	}
	if res.AutoSelected != "zh-CN" {
		t.Fatalf("auto reference should be zh-CN, got %q", res.AutoSelected)
	}
}

func TestInvalidOverrideIgnored(t *testing.T) {
	e := NewEngine()
	res := e.Negotiate(Request{
		PreferencesText: "en",
		Available:       []string{"en"},
		Override:        "de-DE",
	})
	if res.Source != "auto" || res.Selected != "en" {
		t.Fatalf("invalid override must be rejected, got %q/%q", res.Source, res.Selected)
	}
}

func TestEmptyAvailableWarning(t *testing.T) {
	e := NewEngine()
	res := e.Negotiate(Request{PreferencesText: "en", Available: nil})
	if res.Selected != "" || len(res.Warnings) == 0 {
		t.Fatalf("empty set should warn and select nothing, got %+v", res)
	}
}
