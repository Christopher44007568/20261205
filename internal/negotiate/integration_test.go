package negotiate

import "testing"

// regionScenario is the canonical divergence case: the preference asks for
// zh-Hant-TW while only the script tag and the primary tag are available.
const regionScenarioText = "zh-Hant-TW;q=0.9, fr-CA;q=0.8, en;q=0.7"

var regionScenarioAvailable = []string{"zh-Hant", "zh", "fr", "en"}

func selectedFor(t *testing.T, version string, override string) Result {
	t.Helper()
	e := NewEngine()
	return e.Negotiate(Request{
		PreferencesText: regionScenarioText,
		Available:       regionScenarioAvailable,
		Version:         version,
		Override:        override,
	})
}

func TestV1KeepsBaselineJumpToPrimary(t *testing.T) {
	res := selectedFor(t, VersionV1, "")
	if res.Version != "v1" || res.Profile != "legacy" {
		t.Fatalf("unexpected version/profile %s/%s", res.Version, res.Profile)
	}
	if res.Selected != "zh" {
		t.Fatalf("v1 simple chain jumps to primary zh, got %q trace=%+v", res.Selected, res.Trace)
	}
	if res.Report != nil {
		t.Fatalf("v1 legacy profile must not emit a normalization report")
	}
}

func TestV2RegionLandsOnScriptLevel(t *testing.T) {
	res := selectedFor(t, VersionV2Region, "")
	if res.Selected != "zh-Hant" {
		t.Fatalf("v2-region leveled chain should land on zh-Hant, got %q", res.Selected)
	}
	var winning *TraceStep
	for i := range res.Trace {
		if res.Trace[i].Selected {
			winning = &res.Trace[i]
		}
	}
	if winning == nil || winning.Candidate != "zh-Hant" || winning.Level != "region" {
		t.Fatalf("winning step wrong: %+v", winning)
	}
}

func TestV2NormalizeKeepsSimpleChain(t *testing.T) {
	res := selectedFor(t, VersionV2Normalize, "")
	if res.Report == nil {
		t.Fatalf("v2-normalize must carry a normalization report")
	}
	if res.Selected != "zh" {
		t.Fatalf("normalize profile keeps simple chain and lands on zh, got %q", res.Selected)
	}
}

func TestV2CombinesNormalizeAndLeveledChain(t *testing.T) {
	res := selectedFor(t, VersionV2, "")
	if res.Profile != "combined" || res.Report == nil {
		t.Fatalf("v2 must be combined profile with report, got %s report=%v", res.Profile, res.Report != nil)
	}
	if res.Selected != "zh-Hant" {
		t.Fatalf("v2 combined should use leveled chain and land on zh-Hant, got %q", res.Selected)
	}
}

func TestNegotiateAllExposesConflictVersions(t *testing.T) {
	results := NewEngine().NegotiateAll(Request{
		PreferencesText: regionScenarioText,
		Available:       regionScenarioAvailable,
	})
	if len(results) != 4 {
		t.Fatalf("want 4 version results, got %d", len(results))
	}
	got := []string{results[0].Selected, results[1].Selected, results[2].Selected, results[3].Selected}
	want := []string{"zh", "zh-Hant", "zh", "zh-Hant"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("version %s selected %q, want %q (all=%v)", results[i].Version, got[i], want[i], got)
		}
	}
}

func TestNormalizationHandlesInvalidWeightsAndDuplicates(t *testing.T) {
	res := NewEngine().Negotiate(Request{
		PreferencesText: "zh-CN;q=0.9, zh;q=0.1, zh;q=0.9, en;q=bad, fr;q=2.4, en;q=0.8",
		Available:       []string{"zh-CN", "zh", "en-US", "en"},
		Version:         VersionV2,
	})
	if res.Report == nil {
		t.Fatal("expected normalization report")
	}
	if res.Report.InputEntries != 6 {
		t.Fatalf("input entries = %d, want 6", res.Report.InputEntries)
	}
	if res.Report.EffectiveEntries != 4 {
		t.Fatalf("effective entries = %d, want 4 (zh dup merged, en dup merged)", res.Report.EffectiveEntries)
	}
	actions := map[string]bool{}
	for _, fix := range res.Report.WeightFixes {
		actions[fix.Action] = true
	}
	if !actions["defaulted"] || !actions["clamped"] {
		t.Fatalf("expected defaulted+clamped fixes, got %+v", res.Report.WeightFixes)
	}
	var zhMerge *DuplicateMerge
	for i := range res.Report.Duplicates {
		if res.Report.Duplicates[i].Tag == "zh" {
			zhMerge = &res.Report.Duplicates[i]
		}
	}
	if zhMerge == nil || zhMerge.Count != 2 || zhMerge.KeptQ != 0.9 || zhMerge.Strategy != "max_q" {
		t.Fatalf("zh duplicate merge wrong: %+v", zhMerge)
	}
	if res.Selected != "en" {
		t.Fatalf("merged en with invalid-then-0.8 keeps q=1 and exact en available, want en got %q", res.Selected)
	}
}

func TestManualOverrideWinsAndRevokeRestoresAuto(t *testing.T) {
	req := Request{
		PreferencesText: "zh-CN;q=0.9,en;q=0.8",
		Available:       []string{"zh-CN", "en-US", "fr-FR"},
		Version:         VersionV2,
	}
	withOverride := NewEngine().Negotiate(Request{
		PreferencesText: req.PreferencesText, Available: req.Available,
		Version: req.Version, Override: "fr-FR",
	})
	if withOverride.Source != "manual_override" || withOverride.Selected != "fr-FR" {
		t.Fatalf("override must win: source=%s selected=%s", withOverride.Source, withOverride.Selected)
	}
	if withOverride.AutoSelected != "zh-CN" {
		t.Fatalf("auto reference must remain zh-CN, got %q", withOverride.AutoSelected)
	}
	revoked := NewEngine().Negotiate(Request{
		PreferencesText: req.PreferencesText, Available: req.Available, Version: req.Version,
	})
	if revoked.Source != "auto" || revoked.Selected != "zh-CN" {
		t.Fatalf("revoking override must restore auto zh-CN, got %s/%s", revoked.Source, revoked.Selected)
	}
}

func TestSwitchingAvailableSetRecomputes(t *testing.T) {
	e := NewEngine()
	req := Request{PreferencesText: "zh-TW;q=0.9,en;q=0.8", Version: VersionV2Region}
	req.Available = []string{"zh", "en"}
	if res := e.Negotiate(req); res.Selected != "zh" {
		t.Fatalf("set with primary zh wants zh, got %q", res.Selected)
	}
	req.Available = []string{"zh-TW", "en"}
	if res := e.Negotiate(req); res.Selected != "zh-TW" {
		t.Fatalf("set with exact zh-TW wants zh-TW, got %q", res.Selected)
	}
}
