package locale

import (
	"reflect"
	"testing"
)

func TestScanVariablesBasicAndNested(t *testing.T) {
	msg := "Hello {name}, you have {count, plural, one {# item} other {# items for {user}}}"
	got := ScanVariables(msg)
	want := []string{"count", "name", "user"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestScanVariablesIgnoresPluralTagsAndQuotes(t *testing.T) {
	msg := "{count, plural, one {one {x}} other {a '{' brace '' quote}} {=0}"
	got := ScanVariables(msg)
	// =0 不是合法标识符起始；one/other 是 plural 标签位置而非变量。
	want := []string{"count", "x"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestScanPluralsExtractsTags(t *testing.T) {
	msg := "{n, plural, =0 {none} one {# one} other {# other}}"
	refs := ScanPlurals(msg)
	if len(refs) != 1 || refs[0].Arg != "n" {
		t.Fatalf("unexpected refs: %+v", refs)
	}
	want := []string{"=0", "one", "other"}
	if !reflect.DeepEqual(refs[0].Tags, want) {
		t.Fatalf("got %v, want %v", refs[0].Tags, want)
	}
}

func TestScanPluralsNestedBraces(t *testing.T) {
	msg := "{n, selectordinal, one {#st {x}} two {#nd} few {#rd} other {#th}}"
	refs := ScanPlurals(msg)
	if len(refs) != 1 {
		t.Fatalf("want single ref, got %+v", refs)
	}
	want := []string{"one", "two", "few", "other"}
	if !reflect.DeepEqual(refs[0].Tags, want) {
		t.Fatalf("got %v, want %v", refs[0].Tags, want)
	}
}
