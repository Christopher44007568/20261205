package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestConvertKeepsSelectionAndSortsByKey(t *testing.T) {
	cards, err := convert(ConvertRequest{
		SortKey:  "updated",
		SortDir:  "desc",
		Selected: []string{"r-003", "r-010"},
	})
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	if len(cards) != len(dataset()) {
		t.Fatalf("got %d cards, want %d", len(cards), len(dataset()))
	}
	// Descending by updated: r-010 (2026-12-05) must lead.
	if cards[0].ID != "r-010" {
		t.Fatalf("first card = %s, want r-010", cards[0].ID)
	}
	sel := map[string]bool{}
	for _, c := range cards {
		sel[c.ID] = c.Selected
	}
	if !sel["r-003"] || !sel["r-010"] || sel["r-001"] {
		t.Fatalf("selection mapping wrong: %v", sel)
	}
	// Fields follow column priority: status(2) before role(3) before
	// updated(4) before email(5); name became the title.
	f := cards[0].Fields
	want := []string{"status", "role", "updated", "email"}
	if len(f) != len(want) {
		t.Fatalf("fields = %d, want %d", len(f), len(want))
	}
	for i, k := range want {
		if f[i].Key != k {
			t.Fatalf("field %d = %s, want %s", i, f[i].Key, k)
		}
	}
	if cards[0].Title == "" {
		t.Fatal("card title empty")
	}
}

func TestConvertSimulatedFailureIsRetriable(t *testing.T) {
	if _, err := convert(ConvertRequest{Simulate: "fail"}); err == nil {
		t.Fatal("expected simulated failure")
	}
	// Same request without the flag must succeed afterwards (retry).
	if _, err := convert(ConvertRequest{}); err != nil {
		t.Fatalf("retry after failure: %v", err)
	}
}

func TestPersistWritesRealFile(t *testing.T) {
	dir := t.TempDir()
	resp := ConvertResponse{Layout: "cards", Cards: []Card{{ID: "r-001", Title: "x"}}}
	name, err := persist(dir, 7, resp)
	if err != nil {
		t.Fatalf("persist: %v", err)
	}
	if filepath.Base(name) != "adapter-000007.json" {
		t.Fatalf("file = %s", name)
	}
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read persisted file: %v", err)
	}
	var back ConvertResponse
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("persisted file is not valid JSON: %v", err)
	}
	if back.Layout != "cards" || len(back.Cards) != 1 {
		t.Fatalf("persisted content wrong: %+v", back)
	}
	// No temp file may be left behind.
	if _, err := os.Stat(name + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("temp file left behind")
	}
}
