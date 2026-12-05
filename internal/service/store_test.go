package service

import (
	"testing"

	"multilang-filename/internal/filename"
)

func newTestStore() *Store {
	return NewStore(DefaultScenarios())
}

func recordFor(store *Store, scenarioID, docID, date string) Record {
	doc, ok := store.Document(scenarioID, docID)
	if !ok {
		panic("missing document " + docID)
	}
	seq := store.NextSequence(scenarioID, docID, doc.Version, date)
	result := filename.Build(filename.Input{
		Title:        doc.Title,
		LanguageCode: doc.LanguageCode,
		DocTypeID:    doc.DocTypeID,
		Version:      doc.Version,
		Date:         date,
		Sequence:     seq,
		Platform:     filename.PlatformPortable,
	})
	return Record{
		DocumentID: docID, Title: doc.Title, LanguageCode: doc.LanguageCode,
		DocTypeID: doc.DocTypeID, Version: doc.Version, Date: date,
		Platform: "portable", FileName: result.FileName,
		BaseName: result.BaseName, Ext: result.Ext, Warnings: result.Warnings,
	}
}

func TestStableSequenceAcrossSameDayDownloads(t *testing.T) {
	store := newTestStore()
	scenarioID := "repeated-downloads"
	docID := "doc-rep-1"
	date := "20261205"

	for want := 1; want <= 3; want++ {
		if seq := store.NextSequence(scenarioID, docID, "v2.1", date); seq != want {
			t.Fatalf("preview before download %d = %d", want, seq)
		}
		saved, err := store.AppendRecord(scenarioID, recordFor(store, scenarioID, docID, date))
		if err != nil {
			t.Fatalf("download %d failed: %v", want, err)
		}
		if saved.Sequence != want {
			t.Fatalf("stored sequence = %d want %d", saved.Sequence, want)
		}
	}

	// A different date restarts the counter for that (document, version, date).
	if seq := store.NextSequence(scenarioID, docID, "v2.1", "20261206"); seq != 1 {
		t.Fatalf("new date should restart at 1, got %d", seq)
	}
	// A different version is an independent bucket.
	if seq := store.NextSequence(scenarioID, docID, "v9.9", date); seq != 1 {
		t.Fatalf("new version should restart at 1, got %d", seq)
	}
}

func TestConflictRejectsOverwriteAndOffersCandidates(t *testing.T) {
	store := newTestStore()
	scenarioID := "repeated-downloads"
	docID := "doc-rep-2"
	date := "20261205"

	first := recordFor(store, scenarioID, docID, date)
	saved, err := store.AppendRecord(scenarioID, first)
	if err != nil {
		t.Fatal(err)
	}
	// Reusing the exact file name must fail without mutating state.
	_, err = store.AppendRecord(scenarioID, first)
	conflict, ok := err.(*ConflictError)
	if !ok {
		t.Fatalf("expected ConflictError, got %v", err)
	}
	if conflict.ExistingRecordID != saved.ID {
		t.Fatalf("conflict points at %q want %q", conflict.ExistingRecordID, saved.ID)
	}
	records := store.Records(scenarioID)
	if len(records) != 1 {
		t.Fatalf("failed append must not add a record, have %d", len(records))
	}

	// A generated alternative name is accepted.
	doc, _ := store.Document(scenarioID, docID)
	in := filename.Input{
		Title: doc.Title, LanguageCode: doc.LanguageCode, DocTypeID: doc.DocTypeID,
		Version: doc.Version, Date: date, Sequence: 2, Platform: filename.PlatformPortable,
	}
	alt := filename.Candidate(in, 1)
	second := first
	second.FileName = alt.FileName
	if _, err := store.AppendRecord(scenarioID, second); err != nil {
		t.Fatalf("alternative candidate rejected: %v", err)
	}
}

func TestRecordsAreImmutable(t *testing.T) {
	store := newTestStore()
	scenarioID := "repeated-downloads"
	docID := "doc-rep-1"
	saved, err := store.AppendRecord(scenarioID, recordFor(store, scenarioID, docID, "20261205"))
	if err != nil {
		t.Fatal(err)
	}

	// "Changing language/type" only affects the next preview, never the record.
	before := saved.FileName
	doc, _ := store.Document(scenarioID, docID)
	doc.LanguageCode = "ar"
	doc.DocTypeID = "invoice"
	records := store.Records(scenarioID)
	if records[0].FileName != before {
		t.Fatalf("stored record was rewritten: %q -> %q", before, records[0].FileName)
	}
	if records[0].LanguageCode != "zh-CN" {
		t.Fatalf("stored language changed retroactively: %+v", records[0])
	}
}

func TestPendingDraftsNeverCountAsSynced(t *testing.T) {
	store := newTestStore()
	scenarioID := "draft-sync-review"
	docs := store.Documents(scenarioID)

	stats := SyncStats{Total: len(docs)}
	for _, doc := range docs {
		if doc.Status == StatusPendingDraft {
			stats.PendingDraft++
			if doc.CanSync() {
				t.Fatalf("draft %s must not be syncable", doc.ID)
			}
			if doc.Synced {
				stats.DraftsIncludedInSynced++
			}
		}
		if doc.Synced && doc.CanSync() {
			stats.Synced++
		}
	}
	if stats.PendingDraft != 1 {
		t.Fatalf("expected 1 pending draft, got %d", stats.PendingDraft)
	}
	if stats.DraftsIncludedInSynced != 0 {
		t.Fatal("pending draft counted as synced")
	}
	if stats.Synced != 1 {
		t.Fatalf("expected 1 synced published doc, got %d", stats.Synced)
	}
}

func TestFilteringOnlyNarrowsDisplay(t *testing.T) {
	store := newTestStore()
	scenarioID := "draft-sync-review"
	all := store.Documents(scenarioID)
	drafts := filterDocuments(all, string(StatusPendingDraft), "")
	if len(drafts) != 1 || drafts[0].ID != "doc-sync-2" {
		t.Fatalf("draft filter wrong: %+v", drafts)
	}
	unsynced := filterDocuments(all, "", "false")
	if len(unsynced) != 3 {
		t.Fatalf("expected 3 unsynced docs, got %d", len(unsynced))
	}
	// Underlying store state must be unchanged.
	if len(store.Documents(scenarioID)) != len(all) {
		t.Fatal("filtering mutated stored documents")
	}
}
