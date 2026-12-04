package formats

import (
	"testing"

	"i18nconv/internal/model"
)

const samplePO = `msgid ""
msgstr ""
"Content-Type: text/plain; charset=UTF-8\n"

# Greeting shown on home page
#. Extracted from template
#: src/home.go:12
#, fuzzy
msgctxt "home"
msgid "hello"
msgstr "你好"

msgid "item"
msgid_plural "items"
msgstr[0] "%d 个条目"
msgstr[1] "%d 个条目（复）"

msgid "multi"
msgstr "第一行\n"
"第二行\n"
`

func TestPOParse(t *testing.T) {
	res, err := parsePO([]byte(samplePO))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(res.Entries))
	}
	e := res.Entries[0]
	if e.Context != "home" || e.ID != "hello" || e.Singular != "你好" {
		t.Fatalf("unexpected entry: %+v", e)
	}
	if len(e.Comments) != 1 || len(e.Extracted) != 1 || len(e.References) != 1 || len(e.Flags) != 1 {
		t.Fatalf("comments not preserved: %+v", e)
	}
	p := res.Entries[1]
	if p.PluralID != "items" || p.Plurals[0] == "" || p.Plurals[1] == "" {
		t.Fatalf("plural not preserved: %+v", p)
	}
	m := res.Entries[2]
	if m.Singular != "第一行\n第二行\n" {
		t.Fatalf("multiline not joined: %q", m.Singular)
	}
}

func TestPORoundTrip(t *testing.T) {
	res, err := parsePO([]byte(samplePO))
	if err != nil {
		t.Fatal(err)
	}
	out, err := serializePO(res)
	if err != nil {
		t.Fatal(err)
	}
	back, err := parsePO(out)
	if err != nil {
		t.Fatalf("re-parse failed: %v\n%s", err, out)
	}
	if len(back.Entries) != len(res.Entries) {
		t.Fatalf("entry count changed: %d -> %d", len(res.Entries), len(back.Entries))
	}
	for i := range res.Entries {
		a, b := res.Entries[i], back.Entries[i]
		if a.ID != b.ID || a.Context != b.Context || a.Singular != b.Singular ||
			a.PluralID != b.PluralID || len(a.Plurals) != len(b.Plurals) ||
			len(a.Comments) != len(b.Comments) || len(a.Flags) != len(b.Flags) {
			t.Fatalf("entry %d changed:\n%+v\n%+v", i, a, b)
		}
	}
}

func TestJSONRoundTrip(t *testing.T) {
	res := &model.Resource{Format: JSON, Entries: []model.Entry{
		{ID: "hello_world", Singular: "你好"}, // underscore in id, no context
		{ID: "hello", Context: "home", Singular: "你好"},
		{ID: "item", PluralID: "items", Singular: "个", Plurals: map[int]string{1: "个复", 2: "个复二"}},
		{ID: "list_plural_note", Context: "nav", Singular: "列表"}, // "_plural" inside id
	}}
	out, err := serializeJSON(res)
	if err != nil {
		t.Fatal(err)
	}
	back, err := parseJSON(out)
	if err != nil {
		t.Fatalf("re-parse failed: %v\n%s", err, out)
	}
	if len(back.Entries) != len(res.Entries) {
		t.Fatalf("entry count changed: %d -> %d\n%s", len(res.Entries), len(back.Entries), out)
	}
	idx := back.Index()
	for _, want := range res.Entries {
		got, ok := idx[want.Key()]
		if !ok {
			t.Fatalf("entry %q lost\n%s", want.Key(), out)
		}
		if got.Singular != want.Singular || got.PluralID != want.PluralID || len(got.Plurals) != len(want.Plurals) {
			t.Fatalf("entry %q changed: %+v -> %+v", want.Key(), want, got)
		}
	}
}

func TestCSVRoundTrip(t *testing.T) {
	res := &model.Resource{Format: CSV, Entries: []model.Entry{
		{ID: "hello", Context: "home", Singular: "你好", Comments: []string{"note one", "note two"}},
		{ID: "item", PluralID: "items", Singular: "个", Plurals: map[int]string{1: "复一", 2: "复二"}},
	}}
	out, err := serializeCSV(res)
	if err != nil {
		t.Fatal(err)
	}
	back, err := parseCSV(out)
	if err != nil {
		t.Fatalf("re-parse failed: %v\n%s", err, out)
	}
	if len(back.Entries) != 2 {
		t.Fatalf("entry count changed: %d", len(back.Entries))
	}
	e := back.Entries[0]
	if e.Context != "home" || len(e.Comments) != 2 {
		t.Fatalf("csv entry changed: %+v", e)
	}
	p := back.Entries[1]
	if p.Plurals[1] != "复一" || p.Plurals[2] != "复二" || p.PluralID != "items" {
		t.Fatalf("csv plural changed: %+v", p)
	}
}
