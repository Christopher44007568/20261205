package store

import (
	"errors"
	"testing"
)

func TestSaveAndReadDraftEnforcesOwner(t *testing.T) {
	s := New()
	saved := s.SaveDraft("u1", Draft{StartDate: "2026-03-10", Timezone: "UTC"})

	if _, err := s.GetDraft("u2", saved.ID); !errors.Is(err, ErrOwnerMismatch) {
		t.Fatalf("expected owner mismatch, got %v", err)
	}
	if _, err := s.GetDraft("u1", "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}

	// Upsert keeps the same id when the same owner saves again.
	updated := s.SaveDraft("u1", Draft{ID: saved.ID, EndDate: "2026-03-11", Timezone: "UTC"})
	if updated.ID != saved.ID || updated.EndDate != "2026-03-11" {
		t.Fatalf("upsert failed: %+v", updated)
	}

	// A different user reusing the id must not overwrite the original.
	foreign := s.SaveDraft("u2", Draft{ID: saved.ID, StartDate: "2030-01-01"})
	if foreign.ID == saved.ID {
		t.Fatal("foreign save must mint a new id instead of overwriting")
	}
	got, err := s.GetDraft("u1", saved.ID)
	if err != nil || got.ID != saved.ID || got.OwnerID != "u1" {
		t.Fatalf("original draft ownership/id changed: %+v %v", got, err)
	}
}

func TestImportLegacyRequiresMatchingOwner(t *testing.T) {
	s := New()
	op := LegacyOperation{OwnerID: "u1", StartDate: "2026-02-25", Timezone: "Asia/Shanghai"}

	if _, err := s.ImportLegacy("", op); !errors.Is(err, ErrOwnerMismatch) {
		t.Fatalf("empty owner import = %v, want mismatch", err)
	}
	if _, err := s.ImportLegacy("u2", op); !errors.Is(err, ErrOwnerMismatch) {
		t.Fatalf("foreign owner import = %v, want mismatch", err)
	}

	draft, err := s.ImportLegacy("u1", op)
	if err != nil {
		t.Fatalf("owner import failed: %v", err)
	}
	if draft.StartDate != "2026-02-25" || draft.OwnerID != "u1" {
		t.Fatalf("restored draft mismatch: %+v", draft)
	}
}
