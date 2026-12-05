package negotiate

import "testing"

func TestNormalizeInvalidWeightDefaults(t *testing.T) {
	n := NormalizePreferences("zh;q=bad,en;q=0.5")
	if len(n.Entries) != 2 {
		t.Fatalf("want 2 entries, got %d", len(n.Entries))
	}
	if n.Entries[0].Tag.Language != "zh" || n.Entries[0].Weight != 1.0 {
		t.Fatalf("invalid q should default to 1, got %+v", n.Entries[0])
	}
	found := false
	for _, fix := range n.Report.WeightFixes {
		if fix.Action == "defaulted" && fix.Original == "bad" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected defaulted weight fix, report=%+v", n.Report.WeightFixes)
	}
}

func TestNormalizeOutOfRangeClamped(t *testing.T) {
	n := NormalizePreferences("zh;q=2,en;q=-0.5")
	byTag := map[string]NormalizedEntry{}
	for _, e := range n.Entries {
		byTag[e.Tag.String()] = e
	}
	if byTag["zh"].Weight != 1.0 {
		t.Fatalf("q=2 should clamp to 1, got %v", byTag["zh"].Weight)
	}
	if byTag["en"].Weight != 0 || !byTag["en"].Excluded {
		t.Fatalf("q=-0.5 should clamp to 0 and be excluded, got q=%v excluded=%v",
			byTag["en"].Weight, byTag["en"].Excluded)
	}
	actions := map[string]bool{}
	for _, fix := range n.Report.WeightFixes {
		actions[fix.Action] = true
	}
	if !actions["clamped"] || !actions["excluded"] {
		t.Fatalf("expected clamped+excluded fixes, got %+v", n.Report.WeightFixes)
	}
}

func TestNormalizeDuplicatesMergeMaxQ(t *testing.T) {
	n := NormalizePreferences("zh;q=0.1,zh;q=0.9,zh;q=0.4")
	if len(n.Entries) != 1 {
		t.Fatalf("duplicates should merge into 1 entry, got %d", len(n.Entries))
	}
	entry := n.Entries[0]
	if entry.Weight != 0.9 {
		t.Fatalf("merged weight should be max 0.9, got %v", entry.Weight)
	}
	if len(entry.MergedFrom) != 3 {
		t.Fatalf("provenance should keep 3 raw entries, got %d", len(entry.MergedFrom))
	}
	if len(n.Report.Duplicates) != 1 || n.Report.Duplicates[0].Count != 3 {
		t.Fatalf("expected one merge record count=3, got %+v", n.Report.Duplicates)
	}
	if n.Report.Duplicates[0].KeptQ != 0.9 || n.Report.Duplicates[0].Strategy != "max_q" {
		t.Fatalf("merge record wrong: %+v", n.Report.Duplicates[0])
	}
}

func TestNormalizeCanonicalCasingAndOrder(t *testing.T) {
	n := NormalizePreferences("ZH-CN;q=0.2, en-us;q=0.9")
	if n.Entries[0].Tag.String() != "en-US" {
		t.Fatalf("highest q should sort first and canonicalize, got %q", n.Entries[0].Tag.String())
	}
	if n.Entries[1].Tag.String() != "zh-CN" {
		t.Fatalf("second entry should canonicalize to zh-CN, got %q", n.Entries[1].Tag.String())
	}
}

func TestNormalizeRoundsOverPreciseWeight(t *testing.T) {
	n := NormalizePreferences("fr;q=0.12345")
	if n.Entries[0].Weight != 0.123 {
		t.Fatalf("q should round to 0.123, got %v", n.Entries[0].Weight)
	}
}

func TestNormalizeCleanListHasNote(t *testing.T) {
	n := NormalizePreferences("zh-CN;q=0.9,en;q=0.8")
	if len(n.Report.WeightFixes) != 0 || len(n.Report.Duplicates) != 0 {
		t.Fatalf("clean list should have no fixes/duplicates, got %+v", n.Report)
	}
}
