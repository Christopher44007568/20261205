package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveRunAtomicallyAndReadBack(t *testing.T) {
	dir := t.TempDir()
	store, err := New(filepath.Join(dir, "runs"), "var/font-fallback-runs")
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	runID := NewRunID()
	proof, record, err := store.Save(runID, "client-1", "font-fallback-request/1",
		map[string]string{"languageId": "en"},
		map[string]any{"ok": true, "value": 42})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if !proof.Persisted || !proof.ReadBack || proof.RunID != runID || proof.SHA256 == "" || proof.Bytes <= 0 {
		t.Fatalf("invalid proof: %+v", proof)
	}
	if proof.Artifact != "var/font-fallback-runs/"+runID+".json" {
		t.Fatalf("unexpected artifact: %s", proof.Artifact)
	}
	path := filepath.Join(dir, "runs", runID+".json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("artifact not on disk: %v", err)
	}
	if info.Size() <= 0 {
		t.Fatal("artifact is empty")
	}
	raw, err := store.ReadRun(runID)
	if err != nil {
		t.Fatalf("read run: %v", err)
	}
	if len(raw) == 0 || string(raw) == "" {
		t.Fatal("empty run record")
	}
	if record.RunID != runID || record.Proof.SHA256 != proof.SHA256 {
		t.Fatalf("record mismatch: %+v", record)
	}
}

func TestReadRunRejectsUnsafeID(t *testing.T) {
	store, err := New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReadRun("../etc/passwd"); err == nil {
		t.Fatal("expected unsafe run id rejection")
	}
	if _, _, err := store.Save("../bad", "", "", nil, map[string]any{}); err == nil {
		t.Fatal("expected unsafe save id rejection")
	}
}
