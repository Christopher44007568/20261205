package store

import (
	"path/filepath"
	"testing"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return st
}

func TestSoftDeleteRetainsMeasurements(t *testing.T) {
	st := testStore(t)
	res, err := st.CreateResource(FontResource{ID: "f1", Family: "Test Sans", URL: "/api/fonts/f1/raw", Format: "truetype"})
	if err != nil {
		t.Fatalf("create resource: %v", err)
	}

	m, err := st.UpsertMeasurement(Measurement{
		ResourceID: res.ID, Strategy: "swap", RegionID: "r1",
		Diagnostic: DiagnosticOK, Confirmed: false,
		Layout:      LayoutStats{MaxShift: 3.5},
		Readability: ReadabilityStats{SampledChars: 10, MissingChars: 1},
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}

	if _, err := st.SoftDeleteResource("f1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	resources := st.ListResources(false)
	if len(resources) != 0 {
		t.Fatalf("deleted font must be hidden from active listing, got %d", len(resources))
	}
	all := st.ListResources(true)
	if len(all) != 1 || all[0].Active || all[0].DeletedAt == "" {
		t.Fatalf("deleted font must remain stored with tombstone, got %+v", all)
	}
	kept := st.ListMeasurements("f1")
	if len(kept) != 1 || kept[0].ID != m.ID {
		t.Fatalf("measurement must survive font deletion, got %+v", kept)
	}
}

func TestUpsertDoesNotStackTimings(t *testing.T) {
	st := testStore(t)
	first := Measurement{ResourceID: "f1", Strategy: "block", RegionID: "r1",
		Diagnostic: DiagnosticOK, Layout: LayoutStats{MaxShift: 1}}
	second := Measurement{ResourceID: "f1", Strategy: "block", RegionID: "r1",
		Diagnostic: DiagnosticOK, Layout: LayoutStats{MaxShift: 9}}
	if _, err := st.UpsertMeasurement(first); err != nil {
		t.Fatal(err)
	}
	saved, err := st.UpsertMeasurement(second)
	if err != nil {
		t.Fatal(err)
	}
	all := st.ListMeasurements("")
	if len(all) != 1 {
		t.Fatalf("repeated detection must overwrite, not stack: %d records", len(all))
	}
	if all[0].Layout.MaxShift != 9 || saved.ID != all[0].ID {
		t.Fatalf("latest measurement must replace previous one, got %+v", all[0])
	}
}

func TestStrategySwitchOnlyRecomputesUnconfirmed(t *testing.T) {
	st := testStore(t)
	_, _ = st.UpsertMeasurement(Measurement{ResourceID: "f1", Strategy: "swap", RegionID: "r1", Confirmed: true})
	_, _ = st.UpsertMeasurement(Measurement{ResourceID: "f1", Strategy: "swap", RegionID: "r2", Confirmed: false})
	_, _ = st.UpsertMeasurement(Measurement{ResourceID: "f2", Strategy: "optional", RegionID: "r1", Confirmed: false})

	pending := st.UnconfirmedKeys("", "")
	if len(pending) != 2 {
		t.Fatalf("expected 2 unconfirmed triples, got %d", len(pending))
	}
	if _, ok := pending["f1|swap|r1"]; ok {
		t.Fatal("confirmed triple must not be recomputed")
	}

	swapOnly := st.UnconfirmedKeys("swap", "")
	if len(swapOnly) != 1 {
		t.Fatalf("strategy filter should leave 1 triple, got %d", len(swapOnly))
	}
}

func TestStepTraceIdempotentAndTracksOutcomes(t *testing.T) {
	st := testStore(t)
	rec := StepRecord{RunID: "run-1", ResourceID: "f1", StepKey: "load", Status: StepFailure,
		Attempt: 1, ErrorCode: DiagnosticTimeout, DurationMs: 1500}
	saved, dup, err := st.AppendStep(rec)
	if err != nil || dup {
		t.Fatalf("first append failed: err=%v dup=%v", err, dup)
	}

	// Retry must not execute/record the same step twice.
	again, dup, err := st.AppendStep(rec)
	if err != nil || !dup {
		t.Fatalf("retry append must be deduplicated, got dup=%v err=%v", dup, err)
	}
	if again.DurationMs != saved.DurationMs {
		t.Fatal("deduplicated step should return the original record")
	}

	retryStep := StepRecord{RunID: "run-1", ResourceID: "f1", StepKey: "retry-load",
		Status: StepSuccess, Attempt: 2, DurationMs: 80}
	if _, _, err := st.AppendStep(retryStep); err != nil {
		t.Fatal(err)
	}
	steps := st.ListSteps("run-1")
	if len(steps) != 2 {
		t.Fatalf("expected one failure + one success trace, got %d", len(steps))
	}
	var sawFailure, sawSuccess bool
	for _, s := range steps {
		sawFailure = sawFailure || s.Status == StepFailure
		sawSuccess = sawSuccess || s.Status == StepSuccess
	}
	if !sawFailure || !sawSuccess {
		t.Fatal("both failure and success must remain trackable in the run trace")
	}
	if !st.StepExists("run-1", "load") {
		t.Fatal("StepExists should find the recorded step")
	}
	if st.StepExists("run-1", "missing") {
		t.Fatal("StepExists must be false for unknown steps")
	}
}
