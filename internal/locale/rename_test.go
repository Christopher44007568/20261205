package locale

import "testing"

func TestRenameRequiresUniqueOneToOneValueMatch(t *testing.T) {
	base := PackageInput{
		Name: "en.json",
		Content: `{
			"a": "same value",
			"b": "same value",
			"c": "unique value"
		}`,
	}
	pkg := PackageInput{
		Name: "x.json",
		Content: `{
			"a2": "same value",
			"b2": "same value",
			"c2": "unique value"
		}`,
	}
	report := Compare(CompareRequest{BaseName: "en", Base: base, Packages: []PackageInput{pkg}})
	pr := report.Packages[0]

	// 唯一值 c -> c2 可以确定为重命名。
	if len(pr.Renames) != 1 || pr.Renames[0].OldKey != "c" || pr.Renames[0].NewKey != "c2" {
		t.Fatalf("want single unambiguous rename, got %+v", pr.Renames)
	}
	// 同值多候选不猜测，保留为缺失/多余，避免错误改名结论。
	wantMissing := []string{"a", "b"}
	wantExtra := []string{"a2", "b2"}
	if !reflectDeepEqual(pr.MissingKeys, wantMissing) {
		t.Fatalf("ambiguous pairs must stay missing: %v", pr.MissingKeys)
	}
	if !reflectDeepEqual(pr.ExtraKeys, wantExtra) {
		t.Fatalf("ambiguous pairs must stay extra: %v", pr.ExtraKeys)
	}
}

func reflectDeepEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
