package locale

import "testing"

func TestParsePackageFlattensNestedKeys(t *testing.T) {
	content := `{
		"menu": {"file": {"open": "Open", "save": "Save"}},
		"title": "Demo"
	}`
	flat, perr := ParsePackage(content)
	if perr != nil {
		t.Fatalf("unexpected parse error: %v", perr)
	}
	want := map[string]string{
		"menu.file.open": "Open",
		"menu.file.save": "Save",
		"title":          "Demo",
	}
	if len(flat.Data) != len(want) {
		t.Fatalf("got %d keys, want %d", len(flat.Data), len(want))
	}
	for k, v := range want {
		if flat.Data[k] != v {
			t.Errorf("key %q = %q, want %q", k, flat.Data[k], v)
		}
	}
	if flat.Keys[0] != "menu.file.open" {
		t.Errorf("keys not sorted: %v", flat.Keys)
	}
}

func TestParsePackageSyntaxErrorIsolatedAndLocalized(t *testing.T) {
	content := `{"a": "b", "c": }`
	flat, perr := ParsePackage(content)
	if flat != nil {
		t.Fatalf("expected nil package on syntax error")
	}
	if perr == nil || perr.Message == "" {
		t.Fatalf("expected syntax error with message, got %+v", perr)
	}
	if perr.Offset <= 0 {
		t.Errorf("expected positive byte offset, got %d", perr.Offset)
	}
}

func TestParsePackageRejectsTrailingGarbage(t *testing.T) {
	if _, perr := ParsePackage(`{"a":"b"} {"c":"d"}`); perr == nil {
		t.Fatal("expected error for multiple JSON values")
	}
	if _, perr := ParsePackage(`[1,2,3]`); perr == nil {
		t.Fatal("expected error for non-object root")
	}
}

func TestParsePackageRejectsArrayLeaf(t *testing.T) {
	if _, perr := ParsePackage(`{"a": [1, 2]}`); perr == nil {
		t.Fatal("expected structure error for array leaf")
	}
}
