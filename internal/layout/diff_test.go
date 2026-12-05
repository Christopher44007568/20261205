package layout

import (
	"testing"

	"bidiform/internal/store"
)

func schemaA() store.FormSchema {
	return store.FormSchema{
		BusinessNo: "A",
		Fields: []store.FieldSchema{
			{ID: "name", Type: "text", Label: "name", Required: true},
			{ID: "email", Type: "email", Label: "email", LTRHint: true},
			{ID: "old", Type: "text", Label: "old"},
		},
	}
}

func schemaB() store.FormSchema {
	return store.FormSchema{
		BusinessNo: "B",
		Fields: []store.FieldSchema{
			{ID: "name", Type: "text", Label: "full name", Required: true},
			{ID: "email", Type: "email", Label: "email", LTRHint: true},
			{ID: "phone", Type: "tel", Label: "phone", Required: true, LTRHint: true},
		},
	}
}

func TestDiffSchemas(t *testing.T) {
	entries := DiffSchemas(schemaA(), schemaB())
	kinds := map[ChangeKind]DiffEntry{}
	for _, e := range entries {
		kinds[e.Kind] = e
	}
	if _, ok := kinds[ChangeAdded]; !ok {
		t.Fatal("expected an added entry")
	}
	if kinds[ChangeAdded].Field != "phone" || kinds[ChangeAdded].Source != "B" {
		t.Fatalf("unexpected added entry: %+v", kinds[ChangeAdded])
	}
	if kinds[ChangeRemoved].Field != "old" || kinds[ChangeRemoved].Source != "A" {
		t.Fatalf("unexpected removed entry: %+v", kinds[ChangeRemoved])
	}
	changed := kinds[ChangeChanged]
	if changed.Field != "name" || changed.Coord != "name#1" {
		t.Fatalf("unexpected changed entry: %+v", changed)
	}
	if kinds[ChangeUnchanged].Field != "email" {
		t.Fatalf("unexpected unchanged entry: %+v", kinds[ChangeUnchanged])
	}
}

func TestDiffEntriesCarryCoordAndSource(t *testing.T) {
	entries := DiffSchemas(schemaA(), schemaB())
	for _, e := range entries {
		if e.Source == "" || e.Coord == "" {
			t.Fatalf("entry missing source/coord: %+v", e)
		}
	}
}

func TestTabOrderStableAndPinned(t *testing.T) {
	items := TabOrder(schemaA())
	if len(items) != 3 || items[0].TabIndex != 1 || items[0].Field != "name" {
		t.Fatalf("unexpected tab order: %+v", items)
	}
	if !items[1].LTROnly || items[0].LTROnly {
		t.Fatalf("ltr pinning wrong: %+v", items)
	}
	again := TabOrder(schemaA())
	for i := range items {
		if items[i] != again[i] {
			t.Fatal("tab order not deterministic across calls")
		}
	}
}
