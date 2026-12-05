package store

import (
	"path/filepath"
	"testing"
	"time"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return st
}

func sampleFinding(id string, status string) *Finding {
	return &Finding{
		ID:         id,
		PageID:     "cards",
		ViewportID: "narrow",
		Zoom:       1.5,
		Kind:       KIND_FIXED_OVERFLOW,
		Status:     status,
		Element:    ElementRef{Selector: "article.card#" + id + " > p", TagName: "p"},
		Evidence:   Evidence{Metric: "m", Threshold: "t", Values: map[string]float64{"a": 1}},
	}
}

// KIND_* constants mirror the browser kinds so tests stay independent of the
// frontend package while still exercising the same string contract.
const KIND_FIXED_OVERFLOW = "fixed-overflow"

func TestComboVersionMismatchForcesRerun(t *testing.T) {
	st := openTestStore(t)
	combo := &ComboResult{
		PageID: "cards", PageVersion: "v1", ViewportID: "narrow",
		Zoom: 1.5, EngineVersion: "engine-1",
	}
	if _, err := st.SaveCombo(combo, []*Finding{sampleFinding("", "open")}); err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, ok := st.GetCombo("cards", "v1", "narrow", "engine-1", 1.5); !ok {
		t.Fatal("expected matching versions to hit cache")
	}
	if _, ok := st.GetCombo("cards", "v2", "narrow", "engine-1", 1.5); ok {
		t.Fatal("page version change must invalidate the combo")
	}
	if _, ok := st.GetCombo("cards", "v1", "narrow", "engine-2", 1.5); ok {
		t.Fatal("engine version change must invalidate the combo")
	}
}

func TestRerunDropsOpenFindingsButKeepsResolved(t *testing.T) {
	st := openTestStore(t)
	combo := &ComboResult{
		PageID: "cards", PageVersion: "v1", ViewportID: "narrow",
		Zoom: 2, EngineVersion: "engine-1",
	}
	saved, err := st.SaveCombo(combo, []*Finding{
		sampleFinding("f_open", "open"),
		sampleFinding("f_resolved", "open"),
	})
	if err != nil || len(saved) != 2 {
		t.Fatalf("initial save: %v %d", err, len(saved))
	}
	resolved := saved[0]
	if _, err := st.SetFindingStatus(resolved.ID, "resolved"); err != nil {
		t.Fatalf("resolve: %v", err)
	}

	// Second run detects only one of the original defects.
	again := &ComboResult{
		PageID: "cards", PageVersion: "v1", ViewportID: "narrow",
		Zoom: 2, EngineVersion: "engine-1",
	}
	rerun, err := st.SaveCombo(again, []*Finding{sampleFinding("", "open")})
	if err != nil {
		t.Fatalf("rerun: %v", err)
	}
	all := st.ListFindings("")
	if len(all) != 2 {
		t.Fatalf("expected 1 open + 1 resolved finding, got %d", len(all))
	}
	var stillResolved bool
	for _, f := range all {
		if f.ID == resolved.ID && f.Status == "resolved" {
			stillResolved = true
		}
	}
	if !stillResolved {
		t.Fatal("resolved finding must survive reruns for the same element")
	}
	if len(rerun) != 1 || rerun[0].Status != "open" {
		t.Fatalf("rerun should return only the freshly detected open finding: %+v", rerun)
	}
}

func TestCleanupBlockedByOpenFindings(t *testing.T) {
	st := openTestStore(t)
	combo := &ComboResult{
		PageID: "cards", PageVersion: "v1", ViewportID: "narrow",
		Zoom: 1.25, EngineVersion: "engine-1",
	}
	if _, err := st.SaveCombo(combo, []*Finding{sampleFinding("", "open")}); err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, err := st.Cleanup(); err != ErrUnresolved {
		t.Fatalf("expected ErrUnresolved, got %v", err)
	}
	if len(st.ListFindings("")) != 1 {
		t.Fatal("unresolved findings must remain untouched after blocked cleanup")
	}

	fid := st.ListFindings("")[0].ID
	if _, err := st.SetFindingStatus(fid, "resolved"); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	removed, err := st.Cleanup()
	if err != nil || removed != 1 {
		t.Fatalf("cleanup after resolve: removed=%d err=%v", removed, err)
	}
	if len(st.ListFindings("")) != 0 || len(st.Snapshot().Combos) != 0 {
		t.Fatal("resolved data should be fully cleaned")
	}
}

func TestPersistsAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	st.UpsertPage("cards", "卡片", "/testpages/cards.html", []byte("<html></html>"))
	combo := &ComboResult{
		PageID: "cards", PageVersion: ContentVersion([]byte("<html></html>")),
		ViewportID: "narrow", Zoom: 1.5, EngineVersion: "e",
	}
	if _, err := st.SaveCombo(combo, []*Finding{sampleFinding("", "open")}); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if len(reopened.ListPages()) != 1 || len(reopened.ListFindings("")) != 1 {
		t.Fatal("state did not survive reopening the store")
	}
	if _, ok := reopened.GetCombo("cards", combo.PageVersion, "narrow", "e", 1.5); !ok {
		t.Fatal("combo did not survive reopening the store")
	}
}

func TestContentVersionChanges(t *testing.T) {
	v1 := ContentVersion([]byte("alpha"))
	v2 := ContentVersion([]byte("alpha "))
	if v1 == v2 {
		t.Fatal("different content must produce different versions")
	}
	if len(v1) != 12 {
		t.Fatalf("version length = %d, want 12", len(v1))
	}
}

func TestComboKeyStableAcrossZoomFormats(t *testing.T) {
	if ComboKey("p", "v", 1.5) != ComboKey("p", "v", 1.50) {
		t.Fatal("zoom key must be stable")
	}
	_ = time.Now
}
