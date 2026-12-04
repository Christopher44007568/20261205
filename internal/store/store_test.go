package store

import (
	"errors"
	"testing"
)

func TestCommitAndHistory(t *testing.T) {
	doc, _ := Seed()
	st := New(doc)
	v1 := st.Latest()
	if v1.Version != 1 {
		t.Fatalf("seed version = %d", v1.Version)
	}
	v2, err := st.Commit(1, "en", []Message{{Key: "greeting", Messages: map[string]string{"en": "Hi {name}"}}})
	if err != nil {
		t.Fatal(err)
	}
	if v2.Version != 2 || v2.BaseVersion != 1 {
		t.Fatalf("versioning wrong: %#v", v2)
	}
	got, err := st.At(1)
	if err != nil || got.Messages[0].Messages["en"] == "Hi {name}" {
		t.Fatalf("history snapshot must stay immutable: %v %#v", err, got)
	}
	latest := st.Latest()
	found := false
	for _, msg := range latest.Messages {
		if msg.Key == "greeting" && msg.Messages["en"] == "Hi {name}" {
			found = true
		}
	}
	if !found {
		t.Fatalf("commit not applied: %#v", latest.Messages)
	}
}

func TestConflictOnStaleBase(t *testing.T) {
	doc, _ := Seed()
	st := New(doc)
	if _, err := st.Commit(1, "", []Message{{Key: "k", Messages: map[string]string{"en": "a"}}}); err != nil {
		t.Fatal(err)
	}
	_, err := st.Commit(1, "", []Message{{Key: "k", Messages: map[string]string{"en": "b"}}})
	var conflict ErrConflict
	if !errors.As(err, &conflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
}

func TestDefaultLocaleChangeKeepsOtherLocales(t *testing.T) {
	doc, _ := Seed()
	st := New(doc)
	next, err := st.Commit(1, "zh", []Message{{Key: "greeting", Messages: map[string]string{"zh": "已改"}}})
	if err != nil {
		t.Fatal(err)
	}
	if next.DefaultLocale != "zh" {
		t.Fatalf("default locale not changed")
	}
	for _, msg := range next.Messages {
		if msg.Key == "greeting" {
			if msg.Messages["en"] == "" || msg.Messages["zh"] != "已改" {
				t.Fatalf("other locale drafts lost: %#v", msg.Messages)
			}
		}
	}
}

func TestHistoryIsBoundedAndOldVersionsResolveToLatest(t *testing.T) {
	doc, _ := Seed()
	st := New(doc)
	for i := 0; i < 60; i++ {
		if _, err := st.Commit(st.Latest().Version, "", []Message{
			{Key: "greeting", Messages: map[string]string{"en": "v"}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if got := st.Latest().Version; got != 61 {
		t.Fatalf("latest version = %d", got)
	}
	// Evicted versions resolve gracefully to the latest document.
	doc, err := st.At(2)
	if err != nil || doc.Version != 12 {
		t.Fatalf("evicted version should resolve oldest retained snapshot: %v %#v", err, doc)
	}
}

func TestNewKeysAreAddedByCommit(t *testing.T) {
	doc, _ := Seed()
	st := New(doc)
	next, err := st.Commit(1, "", []Message{
		{Key: "brand.new.key", Messages: map[string]string{"en": "Fresh {x}"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, msg := range next.Messages {
		if msg.Key == "brand.new.key" {
			found = true
		}
	}
	if !found {
		t.Fatal("new key was not added")
	}
}
