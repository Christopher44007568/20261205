package store

import (
	"errors"
	"testing"
)

func TestCommitVersioningAndConflict(t *testing.T) {
	s := New(SeedCatalog())
	if got := s.DataVersion(); got != 0 {
		t.Fatalf("initial data version = %d, want 0", got)
	}

	recs := []Record{{ID: "a", Source: "x {n}", Origin: "import", Stage: StageStaging, Committed: false}}
	c1, err := s.Commit(0, "first", 1.5, true, recs)
	if err != nil {
		t.Fatal(err)
	}
	if c1.Version != 1 || c1.RecordCount != 1 {
		t.Fatalf("unexpected commit: %+v", c1)
	}
	if c1.Records[0].Stage != "committed" || !c1.Records[0].Committed {
		t.Fatalf("commit must normalize records to final: %+v", c1.Records[0])
	}

	// The caller's staging slice must not be mutated into committed state by
	// the store (the UI keeps its own staging until it marks it committed).
	if recs[0].Committed {
		t.Fatal("store mutated caller record")
	}

	_, err = s.Commit(0, "stale", 2, true, recs)
	var conflict *ConflictError
	if !errors.As(err, &conflict) || conflict.CurrentDataVersion != 1 {
		t.Fatalf("expected conflict with current 1, got %v", err)
	}

	c2, err := s.Commit(1, "second", 2, false, recs)
	if err != nil {
		t.Fatal(err)
	}
	if c2.Version != 2 || c2.PseudoEnabled {
		t.Fatalf("second commit wrong: %+v", c2)
	}

	summaries := s.CommitSummaries()
	if len(summaries) != 2 || summaries[0].Version != 2 || summaries[1].Version != 1 {
		t.Fatalf("summaries order wrong: %+v", summaries)
	}
	if _, ok := s.CommitAt(1); !ok {
		t.Fatal("commit 1 not retrievable")
	}
	if _, ok := s.CommitAt(7); ok {
		t.Fatal("commit 7 should not exist")
	}

	catalog := s.Catalog()
	if len(catalog) != len(SeedCatalog()) {
		t.Fatalf("catalog length %d", len(catalog))
	}
	catalog[0].Source = "mutated"
	if s.Catalog()[0].Source == "mutated" {
		t.Fatal("Catalog() must return a defensive copy")
	}
}
